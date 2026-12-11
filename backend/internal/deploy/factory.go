package deploy

import (
	"context"
	"errors"

	"gridea-pro/backend/internal/domain"
)

var (
	errProjectNameMissing = errors.New("未填写项目名称")
	errProjectNameInvalid = errors.New("项目名称只能使用小写字母、数字和连字符，长度 2–40 位，且不能以连字符开头或结尾")
)

// ConnectionInfo 是测试连接的结果补充：平台能确定的站点默认网址（不能确定时为空）。
type ConnectionInfo struct {
	SiteURL string
}

// ConnectionChecker 由能通过接口校验凭证的发布方式实现，供设置页「测试连接」使用。
type ConnectionChecker interface {
	CheckConnection(ctx context.Context, setting *domain.Setting) (ConnectionInfo, error)
}

// NewProvider 按 setting.Platform 选择发布方式。桌面端发布与 MCP 发布共用这一处，
// 新增平台只改这里。knownHostsPath 是 SFTP 服务器指纹记录文件。
func NewProvider(setting *domain.Setting, knownHostsPath string) Provider {
	proxyURL := ""
	if setting.ProxyEnabled {
		proxyURL = setting.ProxyURL
	}
	switch setting.Platform {
	case "vercel":
		return NewVercelProvider(proxyURL)
	case "netlify":
		return NewNetlifyProvider(proxyURL)
	case "cloudflare":
		return NewCloudflareProvider(proxyURL)
	case "esa":
		return NewESAProvider(proxyURL)
	case "edgeone":
		return NewEdgeOneProvider(proxyURL)
	case "sftp":
		if setting.TransferProtocol() == "ftp" {
			return NewFtpProvider()
		}
		return NewSftpProviderWithKnownHosts(knownHostsPath)
	default: // github、coding
		return NewGitProvider()
	}
}

var platformDisplayNames = map[string]string{
	"github":     "GitHub",
	"coding":     "Coding",
	"gitee":      "Gitee",
	"vercel":     "Vercel",
	"netlify":    "Netlify",
	"cloudflare": "Cloudflare",
	"esa":        "阿里云 ESA",
	"edgeone":    "EdgeOne",
	"sftp":       "SFTP",
}

// PlatformDisplayName 返回发布日志里给用户看的平台名。
func PlatformDisplayName(platform string) string {
	if n, ok := platformDisplayNames[platform]; ok {
		return n
	}
	return platform
}
