package oauth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
)

// UserInfo OAuth 授权后获取的用户信息
type UserInfo struct {
	Username  string
	AvatarURL string
	Email     string
}

// TokenResponse Token 交换响应
type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	Scope        string `json:"scope"`
	RefreshToken string `json:"refresh_token"`
	// ExpiresIn 访问令牌有效秒数；0 表示平台没给（GitHub 等长期令牌）
	ExpiresIn int64 `json:"expires_in"`
}

// Provider OAuth 提供商配置
type Provider struct {
	ID           string
	AuthURL      string
	TokenURL     string
	UserInfoURL  string
	ClientID     string
	ClientSecret string
	Scopes       []string
	// FixedPort 某些平台要求回调地址与注册时完全匹配，
	// 不允许随机端口，此时使用固定端口
	FixedPort int
	// EmailURL 某些平台需要单独调用接口获取邮箱
	EmailURL       string
	EmailParser    func(body []byte) string
	UserInfoParser func(body []byte) UserInfo
	// Bootstrap 授权成功后的初始化钩子
	// 可用于自动创建默认部署目标（仓库、站点、项目等）
	// 返回平台特定的配置字段 map，将通过 oauth:success 事件传递给前端自动填充
	// 失败不阻断授权流程，仅记录日志
	Bootstrap func(client *http.Client, token, username string) (map[string]string, error)
	// CustomBuildAuthURL 某些平台（如 Vercel Integration）的授权 URL 格式与标准 OAuth 不同，
	// 如设置则使用此函数构建授权 URL
	CustomBuildAuthURL func(p *Provider, redirectURI, state string) string
	// PKCE 桌面应用无法保管 client secret，用 PKCE（S256）代替；此时 ClientSecret 留空
	PKCE bool
	// RevokeURL 断开连接时通知平台作废令牌（RFC 7009）；留空表示平台不支持，只删本地凭证
	RevokeURL string
}

// NewPKCEVerifier 生成一次授权用的 code_verifier（43 位 base64url）
func NewPKCEVerifier() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func pkceChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// BuildAuthURL 构建授权 URL。codeVerifier 仅 PKCE 平台使用，其余传空串。
func (p *Provider) BuildAuthURL(redirectURI, state, codeVerifier string) string {
	if p.CustomBuildAuthURL != nil {
		return p.CustomBuildAuthURL(p, redirectURI, state)
	}
	params := url.Values{
		"client_id":     {p.ClientID},
		"redirect_uri":  {redirectURI},
		"state":         {state},
		"response_type": {"code"},
	}
	if len(p.Scopes) > 0 {
		params.Set("scope", strings.Join(p.Scopes, " "))
	}
	if p.PKCE {
		params.Set("code_challenge", pkceChallenge(codeVerifier))
		params.Set("code_challenge_method", "S256")
	}
	return p.AuthURL + "?" + params.Encode()
}

// ExchangeCode 用 code 换取 access_token。codeVerifier 仅 PKCE 平台使用。
func (p *Provider) ExchangeCode(client *http.Client, code, redirectURI, codeVerifier string) (TokenResponse, error) {
	data := url.Values{
		"client_id":    {p.ClientID},
		"code":         {code},
		"redirect_uri": {redirectURI},
		"grant_type":   {"authorization_code"},
	}
	if p.PKCE {
		data.Set("code_verifier", codeVerifier)
	} else {
		data.Set("client_secret", p.ClientSecret)
	}
	return p.postToken(client, data)
}

// Refresh 用刷新令牌换新的访问令牌。平台会轮换刷新令牌，调用方必须保存返回的新值。
func (p *Provider) Refresh(client *http.Client, refreshToken string) (TokenResponse, error) {
	data := url.Values{
		"client_id":     {p.ClientID},
		"grant_type":    {"refresh_token"},
		"refresh_token": {refreshToken},
	}
	if !p.PKCE {
		data.Set("client_secret", p.ClientSecret)
	}
	return p.postToken(client, data)
}

// Revoke 通知平台作废令牌，尽力而为：失败只返回错误，不影响本地断开。
func (p *Provider) Revoke(client *http.Client, token, tokenTypeHint string) error {
	if p.RevokeURL == "" || token == "" {
		return nil
	}
	data := url.Values{"token": {token}, "client_id": {p.ClientID}}
	if tokenTypeHint != "" {
		data.Set("token_type_hint", tokenTypeHint)
	}
	resp, err := client.PostForm(p.RevokeURL, data)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("revoke 返回 HTTP %d", resp.StatusCode)
	}
	return nil
}

func (p *Provider) postToken(client *http.Client, data url.Values) (TokenResponse, error) {
	req, err := http.NewRequest(http.MethodPost, p.TokenURL, strings.NewReader(data.Encode()))
	if err != nil {
		return TokenResponse{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return TokenResponse{}, fmt.Errorf("token 交换失败: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	var tr TokenResponse
	if resp.StatusCode >= 400 {
		var e struct {
			Error       string `json:"error"`
			Description string `json:"error_description"`
		}
		_ = json.Unmarshal(body, &e)
		if e.Error != "" {
			return TokenResponse{}, &TokenError{Code: e.Error, Description: e.Description}
		}
		return TokenResponse{}, fmt.Errorf("token 接口返回 HTTP %d", resp.StatusCode)
	}
	if err := json.Unmarshal(body, &tr); err != nil {
		// 部分提供商返回 form-encoded 格式（如 GitHub）
		vals, _ := url.ParseQuery(string(body))
		tr.AccessToken = vals.Get("access_token")
	}
	if tr.AccessToken == "" {
		return TokenResponse{}, fmt.Errorf("响应中无 access_token: %s", string(body))
	}
	return tr, nil
}

// TokenError 是 token 接口按 OAuth 规范返回的错误（如 invalid_grant：刷新令牌已失效）
type TokenError struct {
	Code        string
	Description string
}

func (e *TokenError) Error() string {
	if e.Description != "" {
		return e.Code + ": " + e.Description
	}
	return e.Code
}

// GetUserInfo 获取授权用户的基本信息
func (p *Provider) GetUserInfo(client *http.Client, token string) UserInfo {
	if p.UserInfoURL == "" || p.UserInfoParser == nil {
		return UserInfo{}
	}
	req, err := http.NewRequest(http.MethodGet, p.UserInfoURL, nil)
	if err != nil {
		return UserInfo{}
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	// GitHub 要求 User-Agent
	req.Header.Set("User-Agent", "Gridea-Pro")

	resp, err := client.Do(req)
	if err != nil {
		return UserInfo{}
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	info := p.UserInfoParser(body)

	// 如果用户信息没有 email 且提供商有单独的 email 接口，再调一次
	if info.Email == "" && p.EmailURL != "" && p.EmailParser != nil {
		emailReq, err := http.NewRequest(http.MethodGet, p.EmailURL, nil)
		if err == nil {
			emailReq.Header.Set("Authorization", "Bearer "+token)
			emailReq.Header.Set("Accept", "application/json")
			emailReq.Header.Set("User-Agent", "Gridea-Pro")
			emailResp, err := client.Do(emailReq)
			if err == nil {
				defer emailResp.Body.Close()
				emailBody, _ := io.ReadAll(emailResp.Body)
				info.Email = p.EmailParser(emailBody)
			}
		}
	}
	return info
}

// ─── Provider Registry ─────────────────────────────────────────────────────
//
// 注册 OAuth App 地址：
//   GitHub:  https://github.com/settings/applications/new
//            Redirect URI: http://127.0.0.1/oauth/callback（Wails 使用 localhost 随机端口，无需固定端口）
//
// 凭证优先级：ldflags 编译时注入（CI/Release）> 环境变量（本地开发）> 空
//
// 编译时注入（CI/CD 使用）：
//   wails build -ldflags "-X 'gridea-pro/backend/internal/service/oauth.githubClientID=xxx' ..."
//
// 环境变量配置（推荐本地开发使用）：
//   cp .env.example .env && source .env
//
// ⚠ 下面的变量必须以字符串字面量形式初始化。Go 链接器的 -X 标志只对
//   "uninitialized or initialized to a constant string expression" 生效，
//   函数调用初始化（如 getEnvOrDefault(...)）会在 init 阶段覆盖注入值，
//   导致 CI 构建出的 Release 里凭证全部为空。

var (
	githubClientID      = ""
	githubClientSecret  = ""
	netlifyClientID     = ""
	netlifyClientSecret = ""
	vercelClientID      = ""
	vercelClientSecret  = ""
	// vercelIntegrationSlug 是在 Vercel Integration Console 创建时指定的 slug
	vercelIntegrationSlug = "gridea-pro"
	// cloudflareClientID 是 Cloudflare 后台 Manage Account > OAuth clients 里的「Gridea Pro」客户端。
	// 走 PKCE、没有 client secret，ID 本身可以公开。客户端已设为 public（不可撤回），任何 Cloudflare 用户都能授权。
	// 公开的前提是客户端网址 gridea.pro 通过域名验证：gridea.pro 解析里的 cloudflare_oauth_client_publisher TXT 记录不要删。
	// 回调地址在后台登记为 http://127.0.0.1:53685/oauth/callback，改端口要同步改后台登记。
	cloudflareClientID = "dd69fcae0fc91a772bb2c0c7a87070e7"
)

// envFallback 未被 ldflags 注入的变量，尝试从环境变量读取（本地开发场景）
func envFallback(dst *string, key string) {
	if *dst == "" {
		if v := os.Getenv(key); v != "" {
			*dst = v
		}
	}
}

// Providers 所有支持 OAuth 的平台。在 init() 中构建，确保 envFallback 先于
// ClientID / ClientSecret 捕获执行——否则本地开发（只有 env、无 ldflags）时
// Providers 会捕获到空字符串。
var Providers map[string]*Provider

func init() {
	// 未被 ldflags 注入的变量，尝试从环境变量补齐（本地开发）
	envFallback(&githubClientID, "GH_OAUTH_CLIENT_ID")
	envFallback(&githubClientSecret, "GH_OAUTH_CLIENT_SECRET")
	envFallback(&netlifyClientID, "NETLIFY_CLIENT_ID")
	envFallback(&netlifyClientSecret, "NETLIFY_CLIENT_SECRET")
	envFallback(&vercelClientID, "VERCEL_CLIENT_ID")
	envFallback(&vercelClientSecret, "VERCEL_CLIENT_SECRET")
	envFallback(&cloudflareClientID, "CLOUDFLARE_OAUTH_CLIENT_ID")

	Providers = map[string]*Provider{
		"github": {
			ID:           "github",
			AuthURL:      "https://github.com/login/oauth/authorize",
			TokenURL:     "https://github.com/login/oauth/access_token",
			UserInfoURL:  "https://api.github.com/user",
			ClientID:     githubClientID,
			ClientSecret: githubClientSecret,
			Scopes:       []string{"public_repo", "read:user", "user:email"},
			UserInfoParser: func(body []byte) UserInfo {
				var v struct {
					Login     string `json:"login"`
					AvatarURL string `json:"avatar_url"`
					Email     string `json:"email"`
				}
				json.Unmarshal(body, &v)
				return UserInfo{Username: v.Login, AvatarURL: v.AvatarURL, Email: v.Email}
			},
			Bootstrap: ensureGitHubRepo,
		},
		"netlify": {
			ID:           "netlify",
			AuthURL:      "https://app.netlify.com/authorize",
			TokenURL:     "https://api.netlify.com/oauth/token",
			UserInfoURL:  "https://api.netlify.com/api/v1/user",
			ClientID:     netlifyClientID,
			ClientSecret: netlifyClientSecret,
			Scopes:       []string{},
			// Netlify 要求回调地址完全匹配，使用固定端口
			FixedPort: 53684,
			Bootstrap: ensureNetlifySite,
			UserInfoParser: func(body []byte) UserInfo {
				var v struct {
					Email     string `json:"email"`
					FullName  string `json:"full_name"`
					AvatarURL string `json:"avatar_url"`
				}
				json.Unmarshal(body, &v)
				name := v.FullName
				if name == "" {
					name = v.Email
				}
				return UserInfo{Username: name, AvatarURL: v.AvatarURL, Email: v.Email}
			},
		},
		"vercel": {
			ID:           "vercel",
			AuthURL:      "https://vercel.com/integrations/" + vercelIntegrationSlug + "/new",
			TokenURL:     "https://api.vercel.com/v2/oauth/access_token",
			UserInfoURL:  "https://api.vercel.com/v2/user",
			ClientID:     vercelClientID,
			ClientSecret: vercelClientSecret,
			// Vercel Integration 的 redirect URL 必须与在 Vercel 后台注册的完全一致（含端口）
			FixedPort: 53683,
			// Vercel Integration 的授权 URL 不使用标准 OAuth 参数，仅需 state
			CustomBuildAuthURL: func(p *Provider, redirectURI, state string) string {
				return p.AuthURL + "?state=" + state
			},
			UserInfoParser: func(body []byte) UserInfo {
				var wrapper struct {
					User struct {
						Username string `json:"username"`
						Name     string `json:"name"`
						Email    string `json:"email"`
						Avatar   string `json:"avatar"`
					} `json:"user"`
				}
				json.Unmarshal(body, &wrapper)
				name := wrapper.User.Username
				if name == "" {
					name = wrapper.User.Name
				}
				// Vercel 官方头像 URL 格式：根据 username 获取
				avatarURL := ""
				if name != "" {
					avatarURL = "https://vercel.com/api/www/avatar/" + name + "?s=160"
				}
				return UserInfo{Username: name, AvatarURL: avatarURL, Email: wrapper.User.Email}
			},
		},
		"cloudflare": {
			ID:          "cloudflare",
			AuthURL:     "https://dash.cloudflare.com/oauth2/auth",
			TokenURL:    "https://dash.cloudflare.com/oauth2/token",
			RevokeURL:   "https://dash.cloudflare.com/oauth2/revoke",
			UserInfoURL: "https://api.cloudflare.com/client/v4/user",
			ClientID:    cloudflareClientID,
			PKCE:        true,
			FixedPort:   53685,
			// 发布到 Workers 静态资源与绑定自定义域名所需的最小权限；offline_access 用来拿刷新令牌。
			// Workers 按单个 Worker 授权：workers-scripts.edit 只能改已存在的 Worker，第一次发布要新建
			// Worker，必须有产品级的 workers-scripts.admin。
			// 必须与后台客户端登记的 scopes 一致，多要会被拒绝。
			Scopes: []string{"account-settings.read", "user-details.read", "workers-scripts.admin", "workers-scripts.edit", "zone.read", "offline_access"},
			UserInfoParser: func(body []byte) UserInfo {
				var v struct {
					Result struct {
						Email     string `json:"email"`
						FirstName string `json:"first_name"`
						LastName  string `json:"last_name"`
					} `json:"result"`
				}
				_ = json.Unmarshal(body, &v) // 读不出名字时退回邮箱或留空，不影响授权
				name := strings.TrimSpace(v.Result.FirstName + " " + v.Result.LastName)
				if name == "" {
					name = v.Result.Email
				}
				return UserInfo{Username: name, Email: v.Result.Email}
			},
		},
	}
}

// IsOAuthSupported 平台是否支持 OAuth
func IsOAuthSupported(providerID string) bool {
	if providerID == EdgeOneProviderID {
		return true
	}
	_, ok := Providers[providerID]
	return ok
}

// IsOAuthConfigured 平台 OAuth 凭证是否已配置
func IsOAuthConfigured(providerID string) bool {
	// EdgeOne 复用官方 CLI 的浏览器登录，不需要注册应用
	if providerID == EdgeOneProviderID {
		return true
	}
	p, ok := Providers[providerID]
	if !ok {
		return false
	}
	return p.ClientID != "" && (p.PKCE || p.ClientSecret != "")
}

// SupportedProviders 返回所有支持 OAuth 的平台 ID 列表
func SupportedProviders() []string {
	return []string{"github", "netlify", "vercel", "cloudflare", EdgeOneProviderID}
}
