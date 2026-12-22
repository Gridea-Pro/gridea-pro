package repository

import (
	"context"
	"gridea-pro/backend/internal/domain"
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

func TestSearchSettingsIndependentWriters(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	desktop, agent := NewSeoSettingRepository(dir), NewSeoSettingRepository(dir)
	if _, err := desktop.GetSeoSetting(ctx); err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	done := make(chan error, 2)
	go func() {
		<-start
		_, err := desktop.PatchSeoSetting(ctx, map[string]any{"homeTitle": ""}, map[string]any{"homeTitle": "new"})
		done <- err
	}()
	go func() {
		<-start
		_, err := agent.PatchSeoSetting(ctx, map[string]any{"agentSearchEnabled": false}, map[string]any{"agentSearchEnabled": true})
		done <- err
	}()
	close(start)
	for range 2 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	for _, repo := range []domain.SeoSettingRepository{desktop, agent, NewSeoSettingRepository(dir)} {
		got, err := repo.GetSeoSetting(ctx)
		if err != nil || got.HomeTitle != "new" || !got.AgentSearchEnabled {
			t.Fatalf("lost concurrent changes: %+v %v", got, err)
		}
	}
	_, err := desktop.PatchSeoSetting(ctx, map[string]any{"homeTitle": "", "agentSearchEnabled": true}, map[string]any{"homeTitle": "stale", "agentSearchEnabled": false})
	if err == nil {
		t.Fatal("stale edit accepted")
	}
	got, err := agent.GetSeoSetting(ctx)
	if err != nil || got.HomeTitle != "new" || !got.AgentSearchEnabled {
		t.Fatalf("partial write after conflict: %+v %v", got, err)
	}
}

func TestSearchSettingsRejectCorruptFile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "config", "seo_setting.json")
	r := NewSeoSettingRepository(dir)
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("{"), 0644); err != nil {
		t.Fatal(err)
	}
	_, err := r.PatchSeoSetting(context.Background(), map[string]any{"homeTitle": ""}, map[string]any{"homeTitle": "new"})
	if err == nil {
		t.Fatal("corrupt settings overwritten")
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != "{" {
		t.Fatal("original file was changed")
	}
}
