package mcp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gridea-pro/backend/internal/config"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

func call(t *testing.T, h server.ToolHandlerFunc, args map[string]interface{}) (string, bool) {
	t.Helper()
	req := mcp.CallToolRequest{}
	req.Params.Arguments = args
	res, err := h(context.Background(), req)
	if err != nil {
		t.Fatalf("handler error: %v", err)
	}
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String(), res.IsError
}

func newTestServices(t *testing.T) (*Services, string) {
	t.Helper()
	// 钥匙串、应用配置都落在临时 HOME 里，不碰本机真实数据
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	for _, d := range []string{"posts", "config", "post-images"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return initServices(dir), dir
}

func TestCreatePostDoesNotOverwriteExisting(t *testing.T) {
	svc, _ := newTestServices(t)
	create := createPostHandler(svc.Post)

	if out, isErr := call(t, create, map[string]interface{}{"title": "Hello World", "content": "first", "filename": "hello"}); isErr {
		t.Fatalf("first create failed: %s", out)
	}
	out, isErr := call(t, create, map[string]interface{}{"title": "Other", "content": "second", "filename": "hello"})
	if !isErr || !strings.Contains(out, "already exists") {
		t.Fatalf("creating with an existing filename must fail, got %q (error=%v)", out, isErr)
	}
	post, err := svc.Post.GetByFileName(context.Background(), "hello")
	if err != nil || strings.TrimSpace(post.Content) != "first" {
		t.Fatalf("existing post was modified: %+v, %v", post, err)
	}

	// 按标题生成的文件名撞车时自动加序号
	call(t, create, map[string]interface{}{"title": "Same Title", "content": "a"})
	out, isErr = call(t, create, map[string]interface{}{"title": "Same Title", "content": "b"})
	if isErr || !strings.Contains(out, "same-title-2") {
		t.Fatalf("auto filename should get a suffix, got %q", out)
	}
}

func TestUpdatePostChangesCategoryAndFlags(t *testing.T) {
	svc, _ := newTestServices(t)
	ctx := context.Background()
	call(t, createPostHandler(svc.Post), map[string]interface{}{"title": "Post", "content": "x", "filename": "p", "category": "Old"})

	update := updatePostHandler(svc.Post)
	if out, isErr := call(t, update, map[string]interface{}{
		"filename": "p", "category": "New", "isTop": true, "hideInList": true, "featureImage": "https://example.com/a.png",
	}); isErr {
		t.Fatalf("update failed: %s", out)
	}
	post, err := svc.Post.GetByFileName(ctx, "p")
	if err != nil {
		t.Fatal(err)
	}
	newCat, err := svc.Category.GetOrCreateCategory(ctx, "New")
	if err != nil {
		t.Fatal(err)
	}
	if len(post.CategoryIDs) != 1 || post.CategoryIDs[0] != newCat.ID {
		t.Fatalf("category not changed: ids=%v, want [%s]", post.CategoryIDs, newCat.ID)
	}
	if !post.IsTop || !post.HideInList || post.Feature != "https://example.com/a.png" {
		t.Fatalf("flags/cover not applied: %+v", post)
	}

	// 改文件名：旧文件消失、新文件内容不变
	if out, isErr := call(t, update, map[string]interface{}{"filename": "p", "newFilename": "renamed"}); isErr {
		t.Fatalf("rename failed: %s", out)
	}
	if _, err := svc.Post.GetByFileName(ctx, "p"); err == nil {
		t.Fatal("old filename still exists after rename")
	}
	if _, err := svc.Post.GetByFileName(ctx, "renamed"); err != nil {
		t.Fatalf("renamed post missing: %v", err)
	}
}

func TestSettingsSectionMasksAndKeepsSecrets(t *testing.T) {
	svc, _ := newTestServices(t)
	sections := settingsSections(svc)
	update := updateSettingsSectionHandler(sections)
	get := getSettingsSectionHandler(sections)

	if out, isErr := call(t, update, map[string]interface{}{"section": "cdn", "configJson": `{"enabled":true,"githubToken":"real-token","githubRepo":"r"}`}); isErr {
		t.Fatalf("update failed: %s", out)
	}
	out, _ := call(t, get, map[string]interface{}{"section": "cdn"})
	if strings.Contains(out, "real-token") || !strings.Contains(out, `"githubToken": "***"`) {
		t.Fatalf("secret not masked: %s", out)
	}

	// 把读到的 *** 原样写回，不能覆盖真实值
	if out, isErr := call(t, update, map[string]interface{}{"section": "cdn", "configJson": `{"githubToken":"***","githubRepo":"r2"}`}); isErr {
		t.Fatalf("update failed: %s", out)
	}
	got, err := svc.CdnSetting.GetCdnSetting(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.GithubToken != "real-token" || got.GithubRepo != "r2" || !got.Enabled {
		t.Fatalf("unexpected cdn setting after masked write-back: %+v", got)
	}

	if out, isErr := call(t, update, map[string]interface{}{"section": "seo", "configJson": `{"noSuchField":1}`}); !isErr {
		t.Fatalf("unknown field must be rejected, got %s", out)
	}

	// Agent 搜索端点开关经 MCP seo section 读写（与桌面端同一份配置）
	if out, isErr := call(t, update, map[string]interface{}{"section": "seo", "configJson": `{"agentSearchEnabled":true}`}); isErr {
		t.Fatalf("enable agent search failed: %s", out)
	}
	out, _ = call(t, get, map[string]interface{}{"section": "seo"})
	if !strings.Contains(out, `"agentSearchEnabled": true`) {
		t.Fatalf("agentSearchEnabled not persisted: %s", out)
	}
	seo, err := svc.SeoSetting.GetSeoSetting(context.Background())
	if err != nil || !seo.AgentSearchEnabled {
		t.Fatalf("unexpected seo setting: %+v err=%v", seo, err)
	}
}

func TestMergePatchMergesNestedObjects(t *testing.T) {
	dst := map[string]interface{}{
		"platform": "Waline",
		"platformConfigs": map[string]interface{}{
			"Waline": map[string]interface{}{"serverURLs": "https://a", "masterKey": "k"},
		},
	}
	var patch map[string]interface{}
	_ = json.Unmarshal([]byte(`{"platformConfigs":{"Waline":{"serverURLs":"https://b","masterKey":"***"}}}`), &patch)
	mergePatch(dst, patch)
	w := dst["platformConfigs"].(map[string]interface{})["Waline"].(map[string]interface{})
	if w["serverURLs"] != "https://b" || w["masterKey"] != "k" {
		t.Fatalf("nested merge wrong: %v", w)
	}
}

func TestGetAppDirFollowsActiveSite(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SOURCE_DIR", "")
	t.Setenv("GRIDEA_SOURCE_DIR", "")
	site := t.TempDir()

	cm, err := config.NewConfigManager()
	if err != nil {
		t.Fatal(err)
	}
	if err := cm.SaveSites([]config.SiteEntry{{Path: t.TempDir()}, {Path: site, Active: true}}); err != nil {
		t.Fatal(err)
	}
	if got := GetAppDir(); got != site {
		t.Fatalf("GetAppDir() = %q, want active site %q", got, site)
	}

	t.Setenv("SOURCE_DIR", "/explicit")
	if got := GetAppDir(); got != "/explicit" {
		t.Fatalf("SOURCE_DIR must win, got %q", got)
	}
}

func TestGeoSettingsSection(t *testing.T) {
	svc, _ := newTestServices(t)
	sections := settingsSections(svc)
	update, get := updateSettingsSectionHandler(sections), getSettingsSectionHandler(sections)
	change := func(section, patch string, fail bool) {
		t.Helper()
		msg, failed := call(t, update, map[string]any{"section": section, "configJson": patch})
		if failed != fail {
			t.Fatalf("unexpected result for %s: %s", patch, msg)
		}
	}
	change("seo", `{"homeTitle":"Keep","llmsTxtExtra":"Hello"}`, false)
	change("geo", `{"agentSearchEnabled":true,"agentSearchUrl":"https://agent.example.org/search"}`, false)
	change("geo", `{"homeTitle":"erase"}`, true)
	change("geo", `{"agentSearchUrl":null}`, true)
	change("geo", `{"agentSearchUrl":"https://bad","llmsTxtExtra":"lost"}`, true)
	change("seo", `{"agentSearchUrl":"http://example.org/search"}`, true)
	msg, failed := call(t, get, map[string]any{"section": "geo"})
	if failed || strings.Contains(msg, "homeTitle") || !strings.Contains(msg, "https://agent.example.org/search") {
		t.Fatal(msg)
	}
	cfg, err := svc.SeoSetting.GetSeoSetting(context.Background())
	if err != nil || cfg.HomeTitle != "Keep" || cfg.LlmsTxtExtra != "Hello" || !cfg.AgentSearchEnabled {
		t.Fatal(cfg, err)
	}
	change("geo", `{"agentSearchUrl":""}`, false)
	cfg, err = svc.SeoSetting.GetSeoSetting(context.Background())
	if err != nil || cfg.AgentSearchURL != "" || !cfg.AgentSearchEnabled {
		t.Fatal(cfg, err)
	}
}
