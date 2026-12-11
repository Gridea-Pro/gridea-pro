package deploy

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"gridea-pro/backend/internal/domain"
)

// ConfigSuggester 由能在授权连接后推导配置的发布方式实现。
// 只对 setting 里还空着的字段给出建议值，已经填过的字段不出现在返回值里。
// 推导到一半出错时，返回已经确定的部分和错误，调用方照样可以先填上这部分。
type ConfigSuggester interface {
	SuggestConfig(ctx context.Context, setting *domain.Setting) (map[string]string, error)
}

// defaultProjectName 授权后自动起的项目名。被占用时依次尝试 gridea-pro-blog-2、-3…，
// 绝不复用账号里已有的同名项目：那可能是用户别的网站，发布会把它整个覆盖掉。
const defaultProjectName = "gridea-pro-blog"

func pickFreeProjectName(taken func(name string) (bool, error)) (string, error) {
	for i := 1; i <= 50; i++ {
		name := defaultProjectName
		if i > 1 {
			name = fmt.Sprintf("%s-%d", defaultProjectName, i)
		}
		used, err := taken(name)
		if err != nil {
			return "", err
		}
		if !used {
			return name, nil
		}
	}
	return "", errors.New("没能找到可用的项目名称，请手动填写")
}

// SuggestConfig 推导账户 ID、项目名称和 workers.dev 默认网址。只读，不创建任何东西：
// workers.dev 网址由项目名和账户子域决定，第一次发布时项目才会被创建。
func (p *CloudflareProvider) SuggestConfig(ctx context.Context, setting *domain.Setting) (map[string]string, error) {
	out := map[string]string{}
	cfg := cloudflareConfig{
		token:     strings.TrimSpace(setting.Token()),
		accountID: strings.TrimSpace(setting.AccountID()),
		name:      strings.TrimSpace(setting.Repository()),
	}
	if cfg.token == "" {
		return out, errors.New("未填写 Cloudflare API 令牌")
	}

	accountID, err := p.resolveAccountID(ctx, cfg)
	if err != nil {
		return out, err
	}
	if cfg.accountID == "" {
		out["accountId"] = accountID
	}

	if cfg.name == "" {
		var scripts []struct {
			ID string `json:"id"`
		}
		if err := p.call(ctx, http.MethodGet, "/accounts/"+accountID+"/workers/scripts", cfg.token, nil, &scripts); err != nil {
			return out, fmt.Errorf("读取已有 Workers 失败: %w", err)
		}
		existing := make(map[string]bool, len(scripts))
		for _, s := range scripts {
			existing[s.ID] = true
		}
		name, err := pickFreeProjectName(func(n string) (bool, error) { return existing[n], nil })
		if err != nil {
			return out, err
		}
		cfg.name = name
		out["repository"] = name
	}

	if strings.TrimSpace(setting.Get("domain")) == "" && validProjectName(cfg.name) {
		sub, err := p.workersSubdomain(ctx, cfg.token, accountID)
		if err != nil {
			return out, err
		}
		out["domain"] = fmt.Sprintf("https://%s.%s.workers.dev", cfg.name, sub)
	}
	return out, nil
}

// SuggestConfig 推导项目名称和默认网址。EdgeOne 的默认域名带随机后缀，项目建好才知道，
// 所以这里会先把项目建出来（与第一次发布时创建的完全一样）。
func (p *EdgeOneProvider) SuggestConfig(ctx context.Context, setting *domain.Setting) (map[string]string, error) {
	out := map[string]string{}
	cfg := edgeoneConfig{
		token: strings.TrimSpace(setting.Token()),
		name:  strings.TrimSpace(setting.Repository()),
		area:  strings.TrimSpace(setting.Get("area")),
	}
	if cfg.token == "" {
		return out, errors.New("未填写 EdgeOne Pages API 令牌")
	}
	switch cfg.area {
	case EdgeOneAreaOverseas, EdgeOneAreaGlobal, EdgeOneAreaMainland:
	default:
		cfg.area = EdgeOneAreaOverseas
	}
	base, err := p.resolveBase(ctx, cfg.token)
	if err != nil {
		return out, err
	}

	if cfg.name == "" {
		name, err := pickFreeProjectName(func(n string) (bool, error) {
			pr, err := p.findProject(ctx, base, edgeoneConfig{token: cfg.token, name: n})
			if err != nil {
				// 同名但从 Git 导入的项目也算占用；其他错误照常上报
				var gitErr *edgeoneGitProjectError
				if errors.As(err, &gitErr) {
					return true, nil
				}
				return false, err
			}
			return pr != nil, nil
		})
		if err != nil {
			return out, err
		}
		cfg.name = name
		out["repository"] = name
	}

	if strings.TrimSpace(setting.Get("domain")) == "" && validProjectName(cfg.name) {
		pr, err := p.ensureProject(ctx, base, cfg, func(string) {})
		if err != nil {
			return out, err
		}
		if u := pr.siteURL(base); u != "" {
			out["domain"] = u
		}
	}
	return out, nil
}
