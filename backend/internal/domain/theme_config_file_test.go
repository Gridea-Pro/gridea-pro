package domain

import (
	"encoding/json"
	"reflect"
	"testing"
)

// 老格式：扁平对象，自定义设置归当前主题。
func TestParseThemeConfigFile_Legacy(t *testing.T) {
	cfg, err := ParseThemeConfigFile([]byte(`{"themeName":"fly","siteName":"站","customConfig":{"skin":"dark"}}`))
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
func TestThemeConfigFile_RoundTrip(t *testing.T) {
	in := ThemeConfig{
		ThemeName: "fly", SiteName: "站", KatexEnabled: false,
		CustomConfig: map[string]interface{}{"skin": "dark"},
		ThemeCustomConfigs: map[string]map[string]interface{}{
			"fly":   {"skin": "旧值会被当前值覆盖"},
			"notes": {"siteFont": "serif"},
		},
	}
	data, err := MarshalThemeConfigFile(in)
	if err != nil {
		t.Fatal(err)
	}
	if IsLegacyThemeConfigFile(data) {
		t.Fatal("写出的应是新格式")
	}
	var top map[string]json.RawMessage
	_ = json.Unmarshal(data, &top)
	if len(top) != 2 {
		t.Fatalf("顶层应只有两个区域，实际 %s", data)
	}

	out, err := ParseThemeConfigFile(data)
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
func TestThemeConfigFile_CurrentThemeWithoutSettings(t *testing.T) {
	cfg, err := ParseThemeConfigFile([]byte(`{"sharedConfig":{"themeName":"simple"},"themeCustomConfigs":{"fly":{"skin":"dark"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.CustomConfig != nil {
		t.Fatalf("当前主题没有存过设置时应为空，实际 %v", cfg.CustomConfig)
	}
	data, _ := MarshalThemeConfigFile(cfg)
	again, _ := ParseThemeConfigFile(data)
	if settings, ok := again.ThemeCustomConfigs["simple"]; !ok || len(settings) != 0 {
		t.Fatalf("应为当前主题写入空设置，实际 %v", again.ThemeCustomConfigs)
	}
}
