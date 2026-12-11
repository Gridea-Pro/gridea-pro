package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"gridea-pro/backend/internal/config"
	"gridea-pro/backend/internal/deploy"
	"gridea-pro/backend/internal/domain"
	"gridea-pro/backend/internal/service/credential"
	"gridea-pro/backend/internal/service/oauth"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// PlatformStatus 平台连接状态（返回前端）
type PlatformStatus struct {
	Connected    bool   `json:"connected"`
	ConnectedVia string `json:"connectedVia"` // "oauth" | "manual" | ""
	Username     string `json:"username,omitempty"`
	AvatarURL    string `json:"avatarUrl,omitempty"`
	Email        string `json:"email,omitempty"`
}

// OAuthService 处理平台授权与凭证管理
type OAuthService struct {
	credService  *credential.Service
	configMgr    *config.ConfigManager
	mu           sync.Mutex
	activeServer *http.Server

	// settingRepo 指向当前活跃站点的配置仓库，用于读取代理设置（国内连接
	// github.com/login/oauth/access_token 基本必须走代理）。OAuthService 本身
	// 是应用级单例，但代理跟随当前站点，切站时由 AppServices.UpdateAppDir
	// 通过 SetSettingRepo 更新指针。
	settingMu   sync.RWMutex
	settingRepo domain.SettingRepository

	// refreshMu 串行化令牌续期：平台每次续期都会轮换刷新令牌，并发续期会让后到的那次拿着已作废的旧值失败
	refreshMu sync.Mutex
}

// oauthRefreshField 刷新令牌在 Keychain 中的字段名（不属于 SensitiveFields，不进设置、不回传前端）
const oauthRefreshField = "oauthRefreshToken"

// tokenRefreshLeeway 离过期不到这个时长就提前续期，留够一次发布的时间
const tokenRefreshLeeway = 10 * time.Minute

func NewOAuthService(credService *credential.Service, configMgr *config.ConfigManager, settingRepo domain.SettingRepository) *OAuthService {
	return &OAuthService{
		credService: credService,
		configMgr:   configMgr,
		settingRepo: settingRepo,
	}
}

// SetSettingRepo 切换站点后更新代理读取源
func (s *OAuthService) SetSettingRepo(repo domain.SettingRepository) {
	s.settingMu.Lock()
	s.settingRepo = repo
	s.settingMu.Unlock()
}

// currentProxyURL 读取当前活跃站点的代理 URL，未启用或读取失败返回空串
func (s *OAuthService) currentProxyURL() string {
	s.settingMu.RLock()
	repo := s.settingRepo
	s.settingMu.RUnlock()
	if repo == nil {
		return ""
	}
	setting, err := repo.GetSetting(context.Background())
	if err != nil || !setting.ProxyEnabled {
		return ""
	}
	return setting.ProxyURL
}

// StartOAuthFlow 启动 OAuth 流程：打开本地回调服务器 + 唤起浏览器
func (s *OAuthService) StartOAuthFlow(ctx context.Context, providerID, lang string) error {
	if !oauth.IsOAuthConfigured(providerID) {
		return fmt.Errorf("平台 %s 的 OAuth 应用尚未配置，请使用「手动配置」填写 Token", providerID)
	}
	if providerID == oauth.EdgeOneProviderID {
		return s.startEdgeOneLogin(ctx, lang)
	}
	p := oauth.Providers[providerID]

	// 某些平台要求回调地址完全匹配，使用固定端口
	listenAddr := "127.0.0.1:0"
	if p.FixedPort > 0 {
		listenAddr = fmt.Sprintf("127.0.0.1:%d", p.FixedPort)
	}
	listener, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return fmt.Errorf("无法启动本地回调服务器: %w", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	redirectURI := fmt.Sprintf("http://127.0.0.1:%d/oauth/callback", port)

	state, err := generateOAuthState()
	if err != nil {
		listener.Close()
		return err
	}

	verifier := ""
	if p.PKCE {
		if verifier, err = oauth.NewPKCEVerifier(); err != nil {
			_ = listener.Close()
			return err
		}
	}

	go s.runCallbackServer(ctx, listener, providerID, lang, p, redirectURI, state, verifier)

	authURL := p.BuildAuthURL(redirectURI, state, verifier)
	runtime.BrowserOpenURL(ctx, authURL)
	return nil
}

// CancelOAuthFlow 取消正在进行的 OAuth 流程（关闭本地回调服务器）
func (s *OAuthService) CancelOAuthFlow() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.activeServer != nil {
		s.activeServer.Close()
		s.activeServer = nil
	}
}

// RevokeToken 撤销平台授权（删除 Keychain 中的凭证 + 清除 meta 信息）
func (s *OAuthService) RevokeToken(ctx context.Context, providerID string) error {
	// 平台支持撤销的，先通知平台作废（作废刷新令牌会连带作废它签发的访问令牌）。
	// 尽力而为：网络不通也照样断开本地连接，用户仍可在平台的授权管理页手动撤销。
	if p, ok := oauth.Providers[providerID]; ok && p.RevokeURL != "" {
		refreshKey := providerID + ":" + oauthRefreshField
		if rt := s.credService.Get(refreshKey); rt != "" {
			if err := p.Revoke(newHTTPClient(s.currentProxyURL()), rt, "refresh_token"); err != nil {
				slog.Warn("撤销平台授权失败，仅清除本地凭证", "platform", providerID, "error", err)
			}
		}
		_ = s.credService.Delete(refreshKey)
	}
	fields := getAllCredentialFields(providerID)
	for _, field := range fields {
		key := providerID + ":" + field
		_ = s.credService.Delete(key)
	}
	return s.configMgr.SavePlatformMeta(providerID, config.PlatformMeta{})
}

// GetAllStatuses 获取所有平台的连接状态
func (s *OAuthService) GetAllStatuses(ctx context.Context) map[string]PlatformStatus {
	result := make(map[string]PlatformStatus, len(domain.SensitiveFields))
	for p := range domain.SensitiveFields {
		result[p] = s.getStatus(p)
	}
	return result
}

// HasCredential 检查指定平台的某个凭证字段是否已存储
func (s *OAuthService) HasCredential(providerID, field string) bool {
	return s.credService.Has(providerID + ":" + field)
}

// GetCredential 读取凭证（部署 / 测试时内部使用）
func (s *OAuthService) GetCredential(providerID, field string) string {
	if field == primaryCredField(providerID) {
		s.refreshIfExpiring(providerID)
	}
	return s.credService.Get(providerID + ":" + field)
}

// SaveManualCredentials 手动保存多个凭证字段（从 SaveSettingFromFrontend 路由过来）
func (s *OAuthService) SaveManualCredentials(ctx context.Context, providerID string, credentials map[string]string) error {
	// 前端拿不到令牌明文，只在用户亲手填了新令牌时才会传值。授权连接下填入不同的令牌，
	// 视为改用手动配置：停掉自动续期，否则下次续期会把手填的令牌覆盖掉。
	if v := credentials[primaryCredField(providerID)]; v != "" {
		meta := s.configMgr.GetPlatformMeta(providerID)
		if meta.ConnectedVia == "oauth" && v != s.credService.Get(providerID+":"+primaryCredField(providerID)) {
			_ = s.credService.Delete(providerID + ":" + oauthRefreshField)
			_ = s.configMgr.SavePlatformMeta(providerID, config.PlatformMeta{ConnectedVia: "manual"})
		}
	}
	for field, value := range credentials {
		key := providerID + ":" + field
		if value == "" {
			_ = s.credService.Delete(key)
			continue
		}
		if err := s.credService.Set(key, value); err != nil {
			return fmt.Errorf("保存 %s 凭证失败: %w", field, err)
		}
	}
	// 更新 meta：标记为手动配置。
	// 注意：已通过 OAuth 连接的平台不降级——保存设置时前端会把 OAuth 拿到的
	// token 一并回传并路由到这里，若无条件改成 manual，会导致「已连接」在每次
	// 改配置保存后错误退回「已配置」。只有原本不是 OAuth 连接的才标记 manual。
	if len(credentials) > 0 {
		meta := s.configMgr.GetPlatformMeta(providerID)
		if meta.ConnectedVia != "oauth" {
			meta.ConnectedVia = "manual"
			_ = s.configMgr.SavePlatformMeta(providerID, meta)
		}
	}
	return nil
}

// GetAllCredentials 批量读取所有平台所有凭证（给部署服务使用）
func (s *OAuthService) GetAllCredentials() map[string]string {
	result := make(map[string]string)
	for platform, fields := range domain.SensitiveFields {
		s.refreshIfExpiring(platform)
		for _, field := range fields {
			key := platform + ":" + field
			val := s.credService.Get(key)
			if val != "" {
				result[key] = val
			}
		}
	}
	return result
}

// OAuthSupportedProviders 返回所有支持 OAuth 的平台（包括是否已配置 client_id）
func (s *OAuthService) OAuthSupportedProviders() []string {
	return oauth.SupportedProviders()
}

// IsOAuthAvailable 检查平台是否支持 OAuth 且已配置凭证
func (s *OAuthService) IsOAuthAvailable(providerID string) bool {
	return oauth.IsOAuthConfigured(providerID)
}

// ─── Private ──────────────────────────────────────────────────────────────

func (s *OAuthService) getStatus(providerID string) PlatformStatus {
	fields := getAllCredentialFields(providerID)
	hasAny := false
	for _, f := range fields {
		if s.credService.Has(providerID + ":" + f) {
			hasAny = true
			break
		}
	}
	if !hasAny {
		return PlatformStatus{Connected: false}
	}
	meta := s.configMgr.GetPlatformMeta(providerID)
	via := meta.ConnectedVia
	if via == "" {
		// 有凭证却没有连接记录，只能是手动填写的（授权登录一定会写记录），
		// 例如旧版本保存的配置。不归为 manual 的话界面会显示成「未连接」。
		via = "manual"
	}
	return PlatformStatus{
		Connected:    true,
		ConnectedVia: via,
		Username:     meta.Username,
		AvatarURL:    meta.AvatarURL,
		Email:        meta.Email,
	}
}

func (s *OAuthService) runCallbackServer(ctx context.Context, listener net.Listener, providerID, lang string, p *oauth.Provider, redirectURI, expectedState, codeVerifier string) {
	mux := http.NewServeMux()
	server := &http.Server{Handler: mux}

	s.mu.Lock()
	if s.activeServer != nil {
		s.activeServer.Close()
	}
	s.activeServer = server
	s.mu.Unlock()

	// 5 分钟内无操作自动关闭
	go func() {
		select {
		case <-time.After(5 * time.Minute):
		case <-ctx.Done():
		}
		server.Close()
		listener.Close()
	}()

	mux.HandleFunc("/oauth/callback", func(w http.ResponseWriter, r *http.Request) {
		// 延迟关闭服务器，确保 HTML 响应完整发送到浏览器
		defer func() {
			go func() {
				time.Sleep(3 * time.Second)
				server.Close()
			}()
		}()

		errParam := r.URL.Query().Get("error")
		if errParam != "" {
			writeOAuthResult(w, false, providerID, lang, errParam, "", "")
			runtime.EventsEmit(ctx, "oauth:error", map[string]string{"provider": providerID, "error": errParam})
			return
		}

		code := r.URL.Query().Get("code")
		state := r.URL.Query().Get("state")
		if state != expectedState {
			writeOAuthResult(w, false, providerID, lang, "state 验证失败，请重新授权", "", "")
			return
		}

		// 复用包内支持代理（HTTP/HTTPS/SOCKS）+ 60s 超时的 helper；
		// 国内用户访问 github.com/login/oauth/access_token 基本必须走代理
		client := newHTTPClient(s.currentProxyURL())
		tokenResp, err := p.ExchangeCode(client, code, redirectURI, codeVerifier)
		if err != nil {
			writeOAuthResult(w, false, providerID, lang, err.Error(), "", "")
			runtime.EventsEmit(ctx, "oauth:error", map[string]string{"provider": providerID, "error": err.Error()})
			return
		}

		// 存入 Keychain
		credKey := providerID + ":" + primaryCredField(providerID)
		if err := s.credService.Set(credKey, tokenResp.AccessToken); err != nil {
			writeOAuthResult(w, false, providerID, lang, "存储凭证失败: "+err.Error(), "", "")
			return
		}

		// 刷新令牌：有就存，没有就清掉旧的，避免下次拿上一次授权的刷新令牌去续期
		refreshKey := providerID + ":" + oauthRefreshField
		if tokenResp.RefreshToken != "" {
			if err := s.credService.Set(refreshKey, tokenResp.RefreshToken); err != nil {
				writeOAuthResult(w, false, providerID, lang, "存储凭证失败: "+err.Error(), "", "")
				return
			}
		} else {
			_ = s.credService.Delete(refreshKey)
		}

		// 获取用户信息
		userInfo := p.GetUserInfo(client, tokenResp.AccessToken)

		// 平台 Bootstrap（如自动创建默认仓库/站点）
		var extraConfig map[string]string
		if p.Bootstrap != nil && userInfo.Username != "" {
			cfg, err := p.Bootstrap(client, tokenResp.AccessToken, userInfo.Username)
			if err != nil {
				// Bootstrap 失败不阻断授权流程，仅记录日志
				fmt.Printf("[OAuth] Bootstrap for %s failed: %v\n", providerID, err)
			}
			extraConfig = cfg
		}

		// 先保存 meta：后面推导配置会读取凭证，旧 meta 的过期时间会让刚拿到的令牌被误判为要续期
		_ = s.configMgr.SavePlatformMeta(providerID, config.PlatformMeta{
			ConnectedVia:   "oauth",
			Username:       userInfo.Username,
			AvatarURL:      userInfo.AvatarURL,
			Email:          userInfo.Email,
			TokenExpiresAt: tokenExpiresAt(tokenResp),
		})

		// 能从平台推导的配置（账户、项目名、默认网址）一并带给前端填上
		if suggested := s.suggestPlatformConfig(ctx, providerID); len(suggested) > 0 {
			if extraConfig == nil {
				extraConfig = map[string]string{}
			}
			for k, v := range suggested {
				extraConfig[k] = v
			}
		}

		// 通知前端
		runtime.EventsEmit(ctx, "oauth:success", map[string]interface{}{
			"provider":    providerID,
			"username":    userInfo.Username,
			"avatarUrl":   userInfo.AvatarURL,
			"email":       userInfo.Email,
			"extraConfig": extraConfig,
		})

		writeOAuthResult(w, true, providerID, lang, "", userInfo.Username, userInfo.AvatarURL)
	})

	server.Serve(listener)
}

// ─── Config suggestion ────────────────────────────────────────────────────

// suggestPlatformConfig 授权成功后，让发布模块推导当前站点该平台配置里还空着的字段。
// 只填空字段、不覆盖用户填过的；推导失败只记日志，用户仍可手动填写。
func (s *OAuthService) suggestPlatformConfig(ctx context.Context, providerID string) map[string]string {
	s.settingMu.RLock()
	repo := s.settingRepo
	s.settingMu.RUnlock()
	if repo == nil {
		return nil
	}
	current, err := repo.GetSetting(ctx)
	if err != nil {
		slog.Warn("读取站点设置失败，跳过自动填充", "platform", providerID, "error", err)
		return nil
	}
	setting := current.Clone()
	setting.Platform = providerID
	setting.InjectCredentials(s.GetAllCredentials())

	suggester, ok := deploy.NewProvider(&setting, "").(deploy.ConfigSuggester)
	if !ok {
		return nil
	}
	sctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	out, err := suggester.SuggestConfig(sctx, &setting)
	if err != nil {
		slog.Warn("自动推导平台配置未完成", "platform", providerID, "error", err)
	}
	for k := range out {
		if setting.Get(k) != "" {
			delete(out, k)
		}
	}
	return out
}

// ─── Token refresh ────────────────────────────────────────────────────────

// tokenExpiresAt 换算过期时间；平台没给有效期或没给刷新令牌（续不了期）时记 0
func tokenExpiresAt(tr oauth.TokenResponse) int64 {
	if tr.ExpiresIn <= 0 || tr.RefreshToken == "" {
		return 0
	}
	return time.Now().Unix() + tr.ExpiresIn
}

// refreshIfExpiring 授权令牌快过期时用刷新令牌续期。失败只记日志、保留旧令牌：
// 发布会因令牌失效报错，用户重新授权即可；这里不打断读凭证的调用方。
func (s *OAuthService) refreshIfExpiring(providerID string) {
	p, ok := oauth.Providers[providerID]
	if !ok || p.TokenURL == "" {
		return
	}
	needsRefresh := func(meta config.PlatformMeta) bool {
		return meta.ConnectedVia == "oauth" && meta.TokenExpiresAt > 0 &&
			time.Until(time.Unix(meta.TokenExpiresAt, 0)) < tokenRefreshLeeway
	}
	if !needsRefresh(s.configMgr.GetPlatformMeta(providerID)) {
		return
	}

	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	// 拿到锁后再看一次：可能刚被另一个调用续过
	meta := s.configMgr.GetPlatformMeta(providerID)
	if !needsRefresh(meta) {
		return
	}
	refreshKey := providerID + ":" + oauthRefreshField
	rt := s.credService.Get(refreshKey)
	if rt == "" {
		return
	}
	tr, err := p.Refresh(newHTTPClient(s.currentProxyURL()), rt)
	if err != nil {
		var te *oauth.TokenError
		if errors.As(err, &te) && te.Code == "invalid_grant" {
			// 刷新令牌已失效（用户在平台撤销了授权，或长期未用）：不再反复重试
			_ = s.credService.Delete(refreshKey)
			meta.TokenExpiresAt = 0
			_ = s.configMgr.SavePlatformMeta(providerID, meta)
		}
		slog.Warn("授权令牌续期失败", "platform", providerID, "error", err)
		return
	}
	// 先存轮换后的刷新令牌：旧的在平台侧已作废，丢了它只能让用户重新授权
	if tr.RefreshToken != "" {
		if err := s.credService.Set(refreshKey, tr.RefreshToken); err != nil {
			slog.Warn("保存续期后的刷新令牌失败", "platform", providerID, "error", err)
		}
	} else {
		// 平台没轮换就沿用旧刷新令牌
		tr.RefreshToken = rt
	}
	if err := s.credService.Set(providerID+":"+primaryCredField(providerID), tr.AccessToken); err != nil {
		slog.Warn("保存续期后的令牌失败", "platform", providerID, "error", err)
		return
	}
	meta.TokenExpiresAt = tokenExpiresAt(tr)
	_ = s.configMgr.SavePlatformMeta(providerID, meta)
}

// ─── Helpers ──────────────────────────────────────────────────────────────

func getAllCredentialFields(providerID string) []string {
	return domain.SensitiveFields[providerID]
}

// primaryCredField 返回该平台的主 Token 字段名（OAuth 授权后存储的字段）
func primaryCredField(providerID string) string {
	switch providerID {
	case "netlify":
		return "netlifyAccessToken"
	default:
		return "token"
	}
}

func generateOAuthState() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
