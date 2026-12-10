package app

import (
	"embed"
	"testing"
	"testing/fstest"
	"time"

	"gridea-pro/backend/internal/domain"
	"gridea-pro/backend/internal/facade"
	"gridea-pro/backend/internal/service"
)

func testDefaultAssetsFS() fstest.MapFS {
	return fstest.MapFS{
		"frontend/public/default-files/posts/hello.md": &fstest.MapFile{
			Data: []byte("---\ntitle: 'Hello Gridea Pro'\ndate: __INIT_DATE_00__\ntags: ['Gridea Pro']\npublished: true\nhideInList: false\nfeature:\nisTop: false\n---\n\nHello world\n"),
		},
		"frontend/public/default-files/config/tags.json": &fstest.MapFile{
			Data: []byte(`{"tags":[{"id":"Gr1dPr","name":"Gridea Pro","slug":"gridea-pro","used":true,"color":"#22c55e"}]}`),
		},
		"frontend/public/default-files/config/categories.json": &fstest.MapFile{
			Data: []byte(`{"categories":[{"id":"DfCat0","name":"默认分类","slug":"default","description":"默认分类"}]}`),
		},
		"frontend/public/default-files/config/theme_setting.json": &fstest.MapFile{
			Data: []byte(`{"sharedConfig":{"themeName":"simple","siteName":"Gridea Pro"},"themeCustomConfigs":{}}`),
		},
		"frontend/public/default-files/config/menus.json": &fstest.MapFile{
			Data: []byte(`{"menus":[]}`),
		},
		"frontend/public/default-files/config/links.json": &fstest.MapFile{
			Data: []byte(`{"links":[]}`),
		},
		"frontend/public/default-files/config/memos.json": &fstest.MapFile{
			Data: []byte(`{"memos":[]}`),
		},
		"frontend/public/default-files/config/setting.json": &fstest.MapFile{
			Data: []byte(`{"platform":"github"}`),
		},
		"frontend/public/default-files/themes/simple/config.json": &fstest.MapFile{
			Data: []byte(`{"name":"Simple","version":"1.0.0"}`),
		},
	}
}

func TestLoadSiteWaitsForStartupBarrier(t *testing.T) {
	appDir := t.TempDir()
	assets := testDefaultAssetsFS()

	// 模拟在 InitSite 之前构造 services（此时站点目录为空，Audit 会触发空缓存）
	services := facade.NewAppServices(appDir, embed.FS{})
	services.Services.Scaffold = service.NewScaffoldService(assets)

	application := NewApp(appDir, services, "test")

	resultCh := make(chan map[string]interface{}, 1)
	go func() {
		resultCh <- application.LoadSite()
	}()

	// 在 Startup 完成标记之前，LoadSite 应当阻塞等待
	select {
	case <-resultCh:
		t.Fatal("LoadSite returned before Startup completed")
	case <-time.After(50 * time.Millisecond):
	}

	if err := services.Services.Scaffold.InitSite(appDir); err != nil {
		t.Fatalf("InitSite failed: %v", err)
	}
	services.InvalidateAllCaches()
	application.markStartupDone()

	var siteData map[string]interface{}
	select {
	case siteData = <-resultCh:
	case <-time.After(3 * time.Second):
		t.Fatal("LoadSite did not unblock after markStartupDone")
	}

	posts, ok := siteData["posts"].([]domain.Post)
	if !ok {
		t.Fatalf("expected posts slice, got %T", siteData["posts"])
	}
	tags, ok := siteData["tags"].([]domain.Tag)
	if !ok {
		t.Fatalf("expected tags slice, got %T", siteData["tags"])
	}
	categories, ok := siteData["categories"].([]domain.Category)
	if !ok {
		t.Fatalf("expected categories slice, got %T", siteData["categories"])
	}

	if len(posts) != 1 {
		t.Fatalf("expected 1 post after startup cache invalidation, got %d", len(posts))
	}
	if len(tags) != 1 {
		t.Fatalf("expected 1 tag after startup cache invalidation, got %d", len(tags))
	}
	if len(categories) != 1 {
		t.Fatalf("expected 1 category after startup cache invalidation, got %d", len(categories))
	}
}

func TestPreInitScaffoldPopulatesBeforeNewAppServices(t *testing.T) {
	appDir := t.TempDir()
	assets := testDefaultAssetsFS()

	if err := service.NewScaffoldService(assets).InitSite(appDir); err != nil {
		t.Fatalf("pre-init scaffold failed: %v", err)
	}

	services := facade.NewAppServices(appDir, embed.FS{})
	application := NewApp(appDir, services, "test")
	application.markStartupDone()

	siteData := application.LoadSite()
	posts, ok := siteData["posts"].([]domain.Post)
	if !ok {
		t.Fatalf("expected posts slice, got %T", siteData["posts"])
	}
	tags, ok := siteData["tags"].([]domain.Tag)
	if !ok {
		t.Fatalf("expected tags slice, got %T", siteData["tags"])
	}
	categories, ok := siteData["categories"].([]domain.Category)
	if !ok {
		t.Fatalf("expected categories slice, got %T", siteData["categories"])
	}

	if len(posts) != 1 || len(tags) != 1 || len(categories) != 1 {
		t.Fatalf("expected scaffolded data to be loaded immediately, got posts=%d tags=%d categories=%d",
			len(posts), len(tags), len(categories))
	}
}

func TestShowToastNilContextDoesNotPanic(t *testing.T) {
	application := NewApp(t.TempDir(), nil, "test")
	application.ShowToast("test", "info")
}
