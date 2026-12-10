package domain

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// 老格式：扁平对象，自定义设置归当前主题。
func TestParseThemeSetting_Legacy(t *testing.T) {
	cfg, err := ParseThemeSetting([]byte(`{"themeName":"fly","siteName":"站","customConfig":{"skin":"dark"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SiteName != "站" || cfg.CustomConfig["skin"] != "dark" || cfg.ThemeCustomConfigs["fly"]["skin"] != "dark" {
		t.Fatalf("老格式应原样读出并归到当前主题，实际 %+v", cfg)
	}
	if !cfg.KatexEnabled {
		t.Fatal("缺 katexEnabled 时应默认开启")
	}
}

// 新格式写出再读回，共用配置与各主题设置都不变；当前主题以 CustomConfig 为准。
func TestThemeSetting_RoundTrip(t *testing.T) {
	in := ThemeConfig{
		ThemeName: "fly", SiteName: "站", KatexEnabled: false,
		CustomConfig: map[string]interface{}{"skin": "dark"},
		ThemeCustomConfigs: map[string]map[string]interface{}{
			"fly":   {"skin": "旧值会被当前值覆盖"},
			"notes": {"siteFont": "serif"},
		},
	}
	data, err := MarshalThemeSetting(in)
	if err != nil {
		t.Fatal(err)
	}
	var top map[string]json.RawMessage
	_ = json.Unmarshal(data, &top)
	if _, ok := top["sharedConfig"]; !ok || len(top) != 2 {
		t.Fatalf("顶层应只有两个区域，实际 %s", data)
	}

	out, err := ParseThemeSetting(data)
	if err != nil {
		t.Fatal(err)
	}
	if out.SiteName != "站" || out.KatexEnabled {
		t.Fatalf("共用配置应原样读回，实际 %+v", out)
	}
	want := map[string]map[string]interface{}{"fly": {"skin": "dark"}, "notes": {"siteFont": "serif"}}
	if !reflect.DeepEqual(out.ThemeCustomConfigs, want) || out.CustomConfig["skin"] != "dark" {
		t.Fatalf("各主题设置应原样读回，实际 %v / %v", out.ThemeCustomConfigs, out.CustomConfig)
	}
}

// 当前主题从没保存过自定义设置：读出为空，写出时占一格空对象，表示「用过、用默认值」。
func TestThemeSetting_CurrentThemeWithoutSettings(t *testing.T) {
	cfg, err := ParseThemeSetting([]byte(`{"sharedConfig":{"themeName":"simple"},"themeCustomConfigs":{"fly":{"skin":"dark"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.CustomConfig != nil {
		t.Fatalf("当前主题没有存过设置时应为空，实际 %v", cfg.CustomConfig)
	}
	data, _ := MarshalThemeSetting(cfg)
	again, _ := ParseThemeSetting(data)
	if settings, ok := again.ThemeCustomConfigs["simple"]; !ok || len(settings) != 0 {
		t.Fatalf("应为当前主题写入空设置，实际 %v", again.ThemeCustomConfigs)
	}
}

// 读取顺序：有 theme_setting.json 就只读它；没有时读升级前的 config.json；都没有时 found=false。
func TestReadThemeSetting_PrefersNewFile(t *testing.T) {
	appDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(appDir, "config"), 0755); err != nil {
		t.Fatal(err)
	}
	if _, _, found, err := ReadThemeSetting(appDir); found || err != nil {
		t.Fatalf("两个文件都没有时应 found=false，实际 found=%v err=%v", found, err)
	}

	legacy := LegacyThemeConfigPath(appDir)
	_ = os.WriteFile(legacy, []byte(`{"themeName":"fly","siteName":"老文件"}`), 0644)
	cfg, source, found, err := ReadThemeSetting(appDir)
	if err != nil || !found || source != legacy || cfg.SiteName != "老文件" {
		t.Fatalf("只有老文件时应读老文件，实际 %+v source=%s err=%v", cfg, source, err)
	}

	_ = os.WriteFile(ThemeSettingPath(appDir), []byte(`{"sharedConfig":{"themeName":"fly","siteName":"新文件"},"themeCustomConfigs":{}}`), 0644)
	cfg, source, _, _ = ReadThemeSetting(appDir)
	if source != ThemeSettingPath(appDir) || cfg.SiteName != "新文件" {
		t.Fatalf("有新文件时应只读新文件，实际 %+v source=%s", cfg, source)
	}
}
