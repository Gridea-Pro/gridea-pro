package deploy

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gridea-pro/backend/internal/domain"
)

// cnameFile 是 GitHub Pages / Coding Pages 识别自定义域名的文件，放在站点根目录。
const cnameFile = "CNAME"

// cnameMarkerFile 记录应用上一次写进 output/CNAME 的内容，放在站点目录（不在 output 里，不会被发布）。
// 有了它才能区分「应用写的残留」和「用户自己放的 CNAME」：用户清空某平台的自定义域名后，
// 旧域名已不在任何平台配置里，只凭配置判断会把这份残留当成用户文件一直保留下去。
const cnameMarkerFile = ".deploy-cname"

// cnamePlatforms 是靠站点根目录 CNAME 文件绑定自定义域名的平台。
// Vercel 的自定义域名走 API 绑定（见 setting_facade），Netlify / SFTP 不认这个文件。
var cnamePlatforms = map[string]bool{"github": true, "coding": true}

// UsesCNAMEFile 判断平台是否靠 output 根目录的 CNAME 文件绑定域名（Git Pages 类）。
// 这类平台发布前要改写 output/CNAME，多平台同时发布时它们之间必须按顺序执行。
func UsesCNAMEFile(platform string) bool { return cnamePlatforms[platform] }

// PrepareCNAME 在每个平台发布前，按「这个平台该有什么」重写 output/CNAME。
//
// 多平台发布轮流复用同一个 output 目录，上一个平台写入的 CNAME 不处理就会被下一个平台带上去。
// 规则：
//   - 本平台靠 CNAME 文件绑域名且配置了域名 → 写入该域名；
//   - 否则，现有 CNAME 是应用写的（等于上次写入的内容，或等于任一平台配置的域名）→ 删除；
//   - 其余情况视为用户自己放的文件，保留。
func PrepareCNAME(appDir, outputDir string, setting *domain.Setting, logger LogFunc) error {
	cnamePath := filepath.Join(outputDir, cnameFile)
	markerPath := filepath.Join(appDir, cnameMarkerFile)

	if want := strings.TrimSpace(setting.CNAME()); want != "" && cnamePlatforms[setting.Platform] {
		if err := os.WriteFile(cnamePath, []byte(want), 0644); err != nil {
			return fmt.Errorf("写入 CNAME 失败: %w", err)
		}
		// 标记写失败只影响以后识别残留，不影响本次发布
		_ = os.WriteFile(markerPath, []byte(want), 0644)
		logger(fmt.Sprintf("Generated CNAME file: %s", want))
		return nil
	}

	data, err := os.ReadFile(cnamePath)
	if err != nil {
		return nil // 没有 CNAME 文件，无事可做
	}
	current := string(bytes.TrimSpace(data))
	if current == "" || !isAppWrittenCNAME(current, markerPath, setting) {
		return nil
	}
	if err := os.Remove(cnamePath); err != nil {
		return fmt.Errorf("删除残留 CNAME 失败: %w", err)
	}
	logger(fmt.Sprintf("Removed CNAME left by another platform: %s", current))
	return nil
}

// isAppWrittenCNAME 判断 CNAME 内容是否出自应用：等于上次写入的内容，或等于任一平台配置的域名。
// 后者兜住升级前就已写入、但还没有标记文件的情况。
func isAppWrittenCNAME(content, markerPath string, setting *domain.Setting) bool {
	if last, err := os.ReadFile(markerPath); err == nil && strings.EqualFold(strings.TrimSpace(string(last)), content) {
		return true
	}
	for p := range cnamePlatforms {
		if d := strings.TrimSpace(setting.GetFrom(p, "cname")); d != "" && strings.EqualFold(d, content) {
			return true
		}
	}
	return false
}
