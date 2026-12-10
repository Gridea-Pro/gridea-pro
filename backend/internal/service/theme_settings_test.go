package service

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"gridea-pro/backend/internal/domain"
	"gridea-pro/backend/internal/repository"
)

// newThemeSite 建一个有 alpha、beta 两个主题的站点，config.json 写入给定内容（模拟升级前的老文件）。
func newThemeSite(t *testing.T, config string) (*ThemeService, string) {
	t.Helper()
	appDir := t.TempDir()
	writeJSON := func(rel, content string) {
		p := filepath.Join(appDir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	writeJSON("themes/alpha/config.json", `{"name":"Alpha","customConfig":[
		{"name":"fontFamily","type":"select","value":"serif","options":[{"label":"衬线","value":"serif"},{"label":"文楷","value":"wenkai"}]},
		{"name":"memosServer","type":"input","value":""},
		{"name":"shared","type":"input","value":""}]}`)
	writeJSON("themes/beta/config.json", `{"name":"Beta","customConfig":[
		{"name":"fontFamily","type":"select","value":"sans","options":[{"label":"无衬线","value":"sans"}]},
		{"name":"gallery","type":"input","value":""},
		{"name":"shared","type":"input","value":""}]}`)
	writeJSON("config/config.json", config)
	return NewThemeService(repository.NewThemeRepository(appDir), appDir), appDir
}

// writeThemeSetting 直接写新版的 theme_setting.json（模拟已升级过的站点）。
func writeThemeSetting(t *testing.T, appDir, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(appDir, "config", "theme_setting.json"), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func readConfigFile(t *testing.T, appDir string) map[string]interface{} {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(appDir, "config", "theme_setting.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]interface{}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func switchTheme(t *testing.T, s *ThemeService, theme string) {
	t.Helper()
	cfg, err := s.LoadThemeConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	cfg.ThemeName = theme
	if err := s.SaveThemeConfig(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
}

func customOf(t *testing.T, s *ThemeService) map[string]interface{} {
	t.Helper()
	cfg, err := s.LoadThemeConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return cfg.CustomConfig
}

// 升级：老文件只有一份共用设置，里面混着 alpha 的值。升级后不改动文件内容，
// 换到 beta 再换回 alpha，alpha 的设置一项不少。
func TestThemeSettings_UpgradeAndSwitchBackKeepsEverything(t *testing.T) {
	legacy := map[string]interface{}{
		"fontFamily": "wenkai", "memosServer": "https://memos.example.com", "shared": "共用值", "gallery": "旧 beta 值",
	}
	raw, _ := json.Marshal(map[string]interface{}{"themeName": "alpha", "siteName": "老站点", "customConfig": legacy})
	s, appDir := newThemeSite(t, string(raw))

	if got := customOf(t, s); !reflect.DeepEqual(got, legacy) {
		t.Fatalf("升级后当前主题的设置应原样保留，实际 %v", got)
	}

	switchTheme(t, s, "beta")
	got := customOf(t, s)
	// beta 第一次出现：只带它声明过的配置项；fontFamily 的值 wenkai 不是 beta 的合法选项，不带
	want := map[string]interface{}{"shared": "共用值", "gallery": "旧 beta 值"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("切到 beta 应带过去 %v，实际 %v", want, got)
	}

	switchTheme(t, s, "alpha")
	if got := customOf(t, s); !reflect.DeepEqual(got, legacy) {
		t.Fatalf("切回 alpha 应原样恢复 %v，实际 %v", legacy, got)
	}

	// 新版本只写 theme_setting.json，升级前的 config.json 原样保留，退回旧版本时仍能读
	legacyFile, err := os.ReadFile(filepath.Join(appDir, "config", "config.json"))
	if err != nil || string(legacyFile) != string(raw) {
		t.Fatalf("升级前的 config.json 不应被改动，err=%v 内容=%s", err, legacyFile)
	}
}

// 两个主题各自保存，来回切换互不影响。
func TestThemeSettings_SwitchKeepsEachThemeSeparate(t *testing.T) {
	s, appDir := newThemeSite(t, `{"themeName":"alpha"}`)
	ctx := context.Background()

	alpha := map[string]interface{}{"fontFamily": "wenkai", "memosServer": "https://a"}
	if err := s.SaveThemeCustomConfig(ctx, "alpha", alpha); err != nil {
		t.Fatal(err)
	}
	switchTheme(t, s, "beta")
	beta := map[string]interface{}{"fontFamily": "sans", "gallery": "相册"}
	if err := s.SaveThemeCustomConfig(ctx, "beta", beta); err != nil {
		t.Fatal(err)
	}

	switchTheme(t, s, "alpha")
	if got := customOf(t, s); !reflect.DeepEqual(got, alpha) {
		t.Fatalf("alpha 应为 %v，实际 %v", alpha, got)
	}
	switchTheme(t, s, "beta")
	if got := customOf(t, s); !reflect.DeepEqual(got, beta) {
		t.Fatalf("beta 应为 %v，实际 %v", beta, got)
	}

	// 文件结构：共用配置区 + 按主题分开的自定义配置区，顶层没有别的东西
	file := readConfigFile(t, appDir)
	if len(file) != 2 {
		t.Fatalf("配置文件顶层应只有共用配置和主题自定义配置两个区域，实际 %v", file)
	}
	shared, _ := file["sharedConfig"].(map[string]interface{})
	if shared["themeName"] != "beta" || shared["customConfig"] != nil {
		t.Fatalf("共用配置区应记录当前主题且不含自定义设置，实际 %v", shared)
	}
	custom, _ := file["themeCustomConfigs"].(map[string]interface{})
	if !reflect.DeepEqual(custom["alpha"], alpha) || !reflect.DeepEqual(custom["beta"], beta) {
		t.Fatalf("各主题应各存一份，实际 %v", custom)
	}
}

// 恢复默认只清当前主题，存档里的其他主题不动。
func TestThemeSettings_ResetOnlyCurrentTheme(t *testing.T) {
	s, _ := newThemeSite(t, `{"themeName":"alpha","customConfig":{"memosServer":"https://a"}}`)
	ctx := context.Background()
	switchTheme(t, s, "beta")
	if err := s.SaveThemeCustomConfig(ctx, "beta", map[string]interface{}{}); err != nil {
		t.Fatal(err)
	}
	switchTheme(t, s, "alpha")
	if got := customOf(t, s); got["memosServer"] != "https://a" {
		t.Fatalf("重置 beta 不应影响 alpha，实际 %v", got)
	}
	// beta 已经用过（被恢复成默认），再切回去保持默认，不会重新从 alpha 带值
	switchTheme(t, s, "beta")
	if got := customOf(t, s); len(got) != 0 {
		t.Fatalf("恢复默认过的 beta 应保持默认，实际 %v", got)
	}
}

// 表单装载后换过主题，再保存会把旧主题的表单写进新主题，必须拒绝。
func TestThemeSettings_RejectStaleThemeForm(t *testing.T) {
	s, _ := newThemeSite(t, `{"themeName":"alpha","customConfig":{"memosServer":"https://a"}}`)
	switchTheme(t, s, "beta")
	err := s.SaveThemeCustomConfig(context.Background(), "alpha", map[string]interface{}{"memosServer": "旧表单"})
	if !errors.Is(err, domain.ErrStaleSettingsForm) {
		t.Fatalf("应拒绝过期表单，实际 err=%v", err)
	}
	switchTheme(t, s, "alpha")
	if got := customOf(t, s); got["memosServer"] != "https://a" {
		t.Fatalf("被拒绝的保存不应写入，alpha 实际 %v", got)
	}
}

// 主题选择、站点信息、个性化保存时带来的自定义设置一律忽略，以磁盘为准。
func TestThemeSettings_SaveThemeConfigIgnoresIncomingCustomConfig(t *testing.T) {
	s, appDir := newThemeSite(t, `{"themeName":"alpha"}`)
	writeThemeSetting(t, appDir, `{"sharedConfig":{"themeName":"alpha"},"themeCustomConfigs":{"alpha":{"memosServer":"https://a"},"beta":{"gallery":"相册"}}}`)
	cfg, _ := s.LoadThemeConfig(context.Background())
	cfg.SiteName = "新站名"
	cfg.CustomConfig = map[string]interface{}{"memosServer": "别的站点的值"}
	cfg.ThemeCustomConfigs = nil
	if err := s.SaveThemeConfig(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	got, _ := s.LoadThemeConfig(context.Background())
	if got.SiteName != "新站名" {
		t.Fatalf("站点信息应保存，实际 %q", got.SiteName)
	}
	if got.CustomConfig["memosServer"] != "https://a" || got.ThemeCustomConfigs["beta"]["gallery"] != "相册" {
		t.Fatalf("各主题的自定义设置应保持磁盘上的值，实际 %v %v", got.CustomConfig, got.ThemeCustomConfigs)
	}
}
