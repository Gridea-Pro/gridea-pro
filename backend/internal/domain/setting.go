package domain

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strconv"
	"strings"
)

// Setting 系统设置
// platform 标识默认/主平台（向后兼容），platformConfigs 按平台独立存储所有配置，
// enabledPlatforms 列出当前启用的平台（部署时会部署到所有已启用平台）。
// 注意：敏感字段（token/password/privateKey）存储于系统 Keychain，不序列化到 JSON
type Setting struct {
	Platform         string                    `json:"platform"`
	PlatformConfigs  map[string]map[string]any `json:"platformConfigs,omitempty"`
	EnabledPlatforms []string                  `json:"enabledPlatforms,omitempty"`
	ProxyEnabled     bool                      `json:"proxyEnabled"`
	ProxyURL         string                    `json:"proxyURL"`
	// NotifyOnDeployComplete 部署完成（成功 / 失败 / 取消）后是否弹系统通知中心通知。
	// 用指针区分"未设置（默认开）"和"显式关闭"，避免新增字段对老用户默认变 false。
	NotifyOnDeployComplete *bool `json:"notifyOnDeployComplete,omitempty"`
}

// IsDeployNotifyEnabled 返回部署完成通知是否启用。字段未设置时默认开启。
func (s *Setting) IsDeployNotifyEnabled() bool {
	if s.NotifyOnDeployComplete == nil {
		return true
	}
	return *s.NotifyOnDeployComplete
}

// SensitiveFields 各平台需要存入 Keychain 的敏感字段
// key: 平台 ID，value: 字段名列表
var SensitiveFields = map[string][]string{
	"github":     {"token"},
	"coding":     {"token"},
	"netlify":    {"netlifyAccessToken"},
	"vercel":     {"token"},
	"cloudflare": {"token"},
	"esa":        {"accessKeySecret"},
	"edgeone":    {"token"},
	"sftp":       {"password", "privateKey"},
}

// IsSensitiveField 判断某个平台配置项是否属于敏感字段（任一平台）。供对外展示配置时打码。
func IsSensitiveField(field string) bool {
	for _, fields := range SensitiveFields {
		for _, f := range fields {
			if f == field {
				return true
			}
		}
	}
	return false
}

// ExtractSensitiveFields 从 PlatformConfigs 中提取敏感字段
// 返回 map[credentialKey]value，并将原始配置中的这些字段清空
// credentialKey 格式为 "{platform}:{field}"，与 Keychain 的 account 字段对应
func (s *Setting) ExtractSensitiveFields() map[string]string {
	result := make(map[string]string)
	if s.PlatformConfigs == nil {
		return result
	}
	for platform, fields := range SensitiveFields {
		cfg := s.PlatformConfigs[platform]
		if cfg == nil {
			continue
		}
		for _, field := range fields {
			val, ok := cfg[field].(string)
			if !ok || val == "" {
				continue
			}
			result[platform+":"+field] = val
			delete(cfg, field)
		}
	}
	return result
}

// InjectCredentials 将凭证值注入 PlatformConfigs（用于部署/测试时补全凭证）
// 仅在对应字段为空时才注入（不覆盖前端新传入的值）
func (s *Setting) InjectCredentials(credentials map[string]string) {
	if s.PlatformConfigs == nil {
		s.PlatformConfigs = make(map[string]map[string]any)
	}
	for platform, fields := range SensitiveFields {
		for _, field := range fields {
			key := platform + ":" + field
			val, ok := credentials[key]
			if !ok || val == "" {
				continue
			}
			// 只在字段为空时注入
			cfg := s.PlatformConfigs[platform]
			if cfg == nil {
				cfg = make(map[string]any)
				s.PlatformConfigs[platform] = cfg
			}
			if existing, _ := cfg[field].(string); existing == "" {
				cfg[field] = val
			}
		}
	}
}

// platformFieldOrder 定义各平台配置项的输出顺序，与前端表单顺序一致
var platformFieldOrder = map[string][]string{
	"github":     {"domain", "repository", "branch", "username", "email", "tokenUsername", "token", "cname"},
	"coding":     {"domain", "repository", "branch", "username", "email", "tokenUsername", "token", "cname"},
	"netlify":    {"domain", "netlifySiteId", "netlifyAccessToken"},
	"vercel":     {"domain", "repository", "token", "cname"},
	"cloudflare": {"domain", "repository", "accountId", "token", "cname"},
	"esa":        {"domain", "repository", "accessKeyId", "accessKeySecret", "cname"},
	"edgeone":    {"domain", "repository", "token"},
	"sftp":       {"domain", "transferProtocol", "ftpMode", "allowInsecureTLS", "server", "port", "username", "password", "privateKey", "remotePath"},
}

// MarshalJSON 自定义 JSON 序列化，确保平台配置项按前端表单顺序输出
func (s Setting) MarshalJSON() ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString(`{"platform":`)
	p, _ := json.Marshal(s.Platform)
	buf.Write(p)

	if len(s.PlatformConfigs) > 0 {
		buf.WriteString(`,"platformConfigs":{`)

		// 平台名按字母序排列
		platforms := make([]string, 0, len(s.PlatformConfigs))
		for k := range s.PlatformConfigs {
			platforms = append(platforms, k)
		}
		sort.Strings(platforms)

		for i, platform := range platforms {
			if i > 0 {
				buf.WriteByte(',')
			}
			pk, _ := json.Marshal(platform)
			buf.Write(pk)
			buf.WriteByte(':')

			cfg := s.PlatformConfigs[platform]
			order := platformFieldOrder[platform]
			if order == nil {
				// 未知平台，使用默认序列化
				d, _ := json.Marshal(cfg)
				buf.Write(d)
			} else {
				buf.WriteByte('{')
				first := true
				// 按定义顺序输出已有字段
				for _, key := range order {
					v, ok := cfg[key]
					if !ok {
						continue
					}
					if !first {
						buf.WriteByte(',')
					}
					first = false
					kk, _ := json.Marshal(key)
					buf.Write(kk)
					buf.WriteByte(':')
					vv, _ := json.Marshal(v)
					buf.Write(vv)
				}
				// 输出不在 order ���的额外字段
				for key, v := range cfg {
					found := false
					for _, ok := range order {
						if ok == key {
							found = true
							break
						}
					}
					if !found {
						if !first {
							buf.WriteByte(',')
						}
						first = false
						kk, _ := json.Marshal(key)
						buf.Write(kk)
						buf.WriteByte(':')
						vv, _ := json.Marshal(v)
						buf.Write(vv)
					}
				}
				buf.WriteByte('}')
			}
		}
		buf.WriteByte('}')
	}

	// 序列化 enabledPlatforms
	if len(s.EnabledPlatforms) > 0 {
		buf.WriteString(`,"enabledPlatforms":`)
		ep, _ := json.Marshal(s.EnabledPlatforms)
		buf.Write(ep)
	}

	// 序列化代理设置
	buf.WriteString(`,"proxyEnabled":`)
	buf.WriteString(strconv.FormatBool(s.ProxyEnabled))
	buf.WriteString(`,"proxyURL":`)
	proxyURL, _ := json.Marshal(s.ProxyURL)
	buf.Write(proxyURL)

	if s.NotifyOnDeployComplete != nil {
		buf.WriteString(`,"notifyOnDeployComplete":`)
		buf.WriteString(strconv.FormatBool(*s.NotifyOnDeployComplete))
	}

	buf.WriteByte('}')
	return buf.Bytes(), nil
}

// getConfig 获取当前平台的配置 map
func (s *Setting) getConfig() map[string]any {
	if s.PlatformConfigs == nil {
		return nil
	}
	return s.PlatformConfigs[s.Platform]
}

// Get 获取当前平台的指定配置项
func (s *Setting) Get(key string) string {
	m := s.getConfig()
	if m == nil {
		return ""
	}
	switch v := m[key].(type) {
	case string:
		return v
	case float64:
		if v >= 0 && v <= 65535 && v == float64(int(v)) {
			return strconv.Itoa(int(v))
		}
	case int:
		return strconv.Itoa(v)
	}
	return ""
}

// GetFrom 获取指定平台的指定配置项
func (s *Setting) GetFrom(platform, key string) string {
	if s.PlatformConfigs == nil {
		return ""
	}
	m := s.PlatformConfigs[platform]
	if m == nil {
		return ""
	}
	switch v := m[key].(type) {
	case string:
		return v
	case float64:
		if v >= 0 && v <= 65535 && v == float64(int(v)) {
			return strconv.Itoa(int(v))
		}
	case int:
		return strconv.Itoa(v)
	}
	return ""
}

// Domain 当前平台的域名
func (s *Setting) Domain() string { return s.Get("domain") }

// Repository 当前平台的仓库名/项目名
func (s *Setting) Repository() string { return s.Get("repository") }

// Branch 当前平台的分支
func (s *Setting) Branch() string { return s.Get("branch") }

// Username 当前平台的用户名
func (s *Setting) Username() string { return s.Get("username") }

// Email 当前平台的邮箱
func (s *Setting) Email() string { return s.Get("email") }

// TokenUsername 当前平台的 Token 用户名
func (s *Setting) TokenUsername() string { return s.Get("tokenUsername") }

// Token 当前平台的 Token
func (s *Setting) Token() string { return s.Get("token") }

// CNAME 当前平台的 CNAME
func (s *Setting) CNAME() string { return s.Get("cname") }

// SiteURL 站点对外地址：主题配置的域名优先；为空时取发布设置的 CNAME，再退到平台域名，
// 缺协议时补 https://。网站生成与评论回复的站点链接共用这一个口径。
func SiteURL(themeDomain string, setting *Setting) string {
	if themeDomain != "" || setting == nil {
		return themeDomain
	}
	d := setting.CNAME()
	if d == "" {
		d = setting.Domain()
	}
	if d != "" && !strings.HasPrefix(d, "http") {
		d = "https://" + d
	}
	return d
}

// Password 当前平台的密码
func (s *Setting) Password() string { return s.Get("password") }

// PrivateKey 当前平台的私钥路径
func (s *Setting) PrivateKey() string { return s.Get("privateKey") }

// NetlifyAccessToken 当前平台的 Netlify Access Token
func (s *Setting) NetlifyAccessToken() string { return s.Get("netlifyAccessToken") }

// NetlifySiteId 当前平台的 Netlify Site ID
func (s *Setting) NetlifySiteId() string { return s.Get("netlifySiteId") }

// AccountID 当前平台的账户 ID（Cloudflare）
func (s *Setting) AccountID() string { return s.Get("accountId") }

// AccessKeyID 当前平台的 AccessKey ID（阿里云 ESA）
func (s *Setting) AccessKeyID() string { return s.Get("accessKeyId") }

// AccessKeySecret 当前平台的 AccessKey Secret（阿里云 ESA）
func (s *Setting) AccessKeySecret() string { return s.Get("accessKeySecret") }

// Server 当前平台的服务器地址
func (s *Setting) Server() string { return s.Get("server") }

// Port 当前平台的端口
func (s *Setting) Port() string { return s.Get("port") }

// RemotePath 当前平台的远程路径
func (s *Setting) RemotePath() string { return s.Get("remotePath") }

// TransferProtocol 当前平台的传输协议（sftp 或 ftp）
func (s *Setting) TransferProtocol() string { return s.Get("transferProtocol") }

// FtpMode 当 TransferProtocol=="ftp" 时决定是否叠加 TLS：
//
//   - "ftps-explicit"：连接后发送 AUTH TLS 升级到 TLS（21 端口）—— 推荐
//   - "ftps-implicit"：直接用 TLS 建立连接（通常走 990 端口）
//   - "ftp" 或空：明文（不安全，仅兼容老配置）
//
// 空值按"ftp"处理，保持向后兼容。
func (s *Setting) FtpMode() string { return s.Get("ftpMode") }

// AllowInsecureTLS 当启用 FTPS 时是否允许自签/无效证书。默认 false；仅在
// 用户 NAS 自签场景显式开启。在前端设置表单里对应一个"允许不安全证书"开关。
func (s *Setting) AllowInsecureTLS() bool {
	// 宽松解析字符串形式的 bool（前端 Select / Switch 可能落成 "true" / "1" / 布尔）
	v := s.Get("allowInsecureTLS")
	if v == "true" || v == "1" {
		return true
	}
	// 也支持直接存 bool 的历史/兼容路径
	if s.PlatformConfigs == nil {
		return false
	}
	if cfg, ok := s.PlatformConfigs[s.Platform]; ok {
		if b, ok := cfg["allowInsecureTLS"].(bool); ok {
			return b
		}
	}
	return false
}

// Validate 校验配置数据
func (s *Setting) Validate() error {
	if s.Platform == "" && len(s.EnabledPlatforms) == 0 {
		return errors.New("platform is required")
	}
	return nil
}

// SetPlatformConfig 设置指定平台的某个配置项
func (s *Setting) SetPlatformConfig(platform, key string, value any) {
	if s.PlatformConfigs == nil {
		s.PlatformConfigs = make(map[string]map[string]any)
	}
	m := s.PlatformConfigs[platform]
	if m == nil {
		m = make(map[string]any)
	}
	m[key] = value
	s.PlatformConfigs[platform] = m
}

// Clone 返回 Setting 的深拷贝，特别地把嵌套的 PlatformConfigs map 也一并克隆。
//
// 原因：Setting 是值类型，但 PlatformConfigs (map[string]map[string]any) 以及
// 其内嵌的 map[string]any 都是引用类型。任何"看似值传递"的拷贝都会让调用方
// 拿到同一份 inner map 的引用 —— 在 Keychain 凭证注入路径上这会反向污染
// repository 缓存，导致敏感字段泄漏给前端（见 issue #39）。
//
// 所有"要在 Setting 之上做修改"的下游（InjectCredentials / ExtractSensitiveFields /
// 测试连接 / 模板渲染）都应先 Clone 再改。
func (s Setting) Clone() Setting {
	cp := s
	if len(s.EnabledPlatforms) > 0 {
		cp.EnabledPlatforms = make([]string, len(s.EnabledPlatforms))
		copy(cp.EnabledPlatforms, s.EnabledPlatforms)
	}
	if s.PlatformConfigs != nil {
		cp.PlatformConfigs = make(map[string]map[string]any, len(s.PlatformConfigs))
		for platform, inner := range s.PlatformConfigs {
			m := make(map[string]any, len(inner))
			for k, v := range inner {
				m[k] = v
			}
			cp.PlatformConfigs[platform] = m
		}
	}
	if s.NotifyOnDeployComplete != nil {
		v := *s.NotifyOnDeployComplete
		cp.NotifyOnDeployComplete = &v
	}
	return cp
}

// SettingRepository 定义配置存储接口
type SettingRepository interface {
	GetSetting(ctx context.Context) (Setting, error)
	SaveSetting(ctx context.Context, setting Setting) error
}

type DeployResult struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
}
