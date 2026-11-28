package repository

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// 旧版本保存的配置没有 llmsTxtEnabled 字段：读出来应按默认值开启，已有字段保持原值。
func TestSeoSettingNewFieldsTakeDefaults(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "config"), 0755)
	old := `{"metaKeywords":"a,b","sitemapEnabled":false,"robotsEnabled":true}`
	os.WriteFile(filepath.Join(dir, "config", "seo_setting.json"), []byte(old), 0644)

	s, err := NewSeoSettingRepository(dir).GetSeoSetting(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !s.LlmsTxtEnabled {
		t.Error("旧配置缺少 llmsTxtEnabled 时应默认开启")
	}
	if s.SitemapEnabled || s.MetaKeywords != "a,b" {
		t.Errorf("已有字段被默认值覆盖了: %+v", s)
	}
}

// 用户明确关掉的要保持关闭。
func TestSeoSettingExplicitFalseKept(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "config"), 0755)
	os.WriteFile(filepath.Join(dir, "config", "seo_setting.json"), []byte(`{"llmsTxtEnabled":false}`), 0644)
	s, _ := NewSeoSettingRepository(dir).GetSeoSetting(context.Background())
	if s.LlmsTxtEnabled {
		t.Error("用户关闭的 llms.txt 被打开了")
	}
}
