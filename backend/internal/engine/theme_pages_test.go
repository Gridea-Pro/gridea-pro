package engine

import (
	"context"
	"gridea-pro/backend/internal/domain"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// addThemePage 往已复制的主题里放一个 templates/pages/ 模板。
func addThemePage(t *testing.T, appDir, themeName, file, body string) {
	t.Helper()
	dir := filepath.Join(appDir, DirThemes, themeName, DirTemplates, DirThemePages)
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, file), []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestThemePageSlugsSkipsInvalidAndReserved(t *testing.T) {
	const theme = "flavor-theme"
	appDir := stageTheme(t, theme)
	for _, f := range []string{"shelf.html", "now.html", "Shelf_2.html", "tags.html", "styles.html", "notes.txt"} {
		addThemePage(t, appDir, theme, f, "x")
	}
	r := newRealPageRenderer(t, appDir, theme, t.TempDir())
	cfg := categoryTestData(theme).ThemeConfig

	got := r.ThemePageSlugs(cfg)
	if strings.Join(got, ",") != "now,shelf" {
		t.Fatalf("页面列表 = %v，期望 [now shelf]", got)
	}
	warnings := strings.Join(r.TakeWarnings(), "\n")
	for _, want := range []string{"Shelf_2.html", "tags.html", "styles.html"} {
		if !strings.Contains(warnings, want) {
			t.Errorf("缺少关于 %s 的警告，实际：\n%s", want, warnings)
		}
	}
	if strings.Contains(warnings, "notes.txt") {
		t.Errorf("非模板文件不该产生警告：\n%s", warnings)
	}
}

func TestThemePageSlugsRespectsConfiguredPaths(t *testing.T) {
	const theme = "flavor-theme"
	appDir := stageTheme(t, theme)
	addThemePage(t, appDir, theme, "memos.html", "x")
	addThemePage(t, appDir, theme, "notes.html", "x")
	r := newRealPageRenderer(t, appDir, theme, t.TempDir())
	cfg := categoryTestData(theme).ThemeConfig
	cfg.MemosPath = "notes"

	// 闪念改到 /notes/ 后，memos 空出来可用，notes 被占用
	if got := r.ThemePageSlugs(cfg); strings.Join(got, ",") != "memos" {
		t.Fatalf("页面列表 = %v，期望 [memos]", got)
	}
}

func TestThemePageSlugsWithoutPagesDir(t *testing.T) {
	const theme = "flavor-theme"
	appDir := stageTheme(t, theme)
	r := newRealPageRenderer(t, appDir, theme, t.TempDir())
	if got := r.ThemePageSlugs(categoryTestData(theme).ThemeConfig); len(got) != 0 {
		t.Fatalf("没有 pages 目录时应为空，得到 %v", got)
	}
}

func TestRenderThemePages(t *testing.T) {
	const theme = "flavor-theme"
	appDir := stageTheme(t, theme)
	addThemePage(t, appDir, theme, "shelf.html",
		`{% extends "base.html" %}{% block content %}<p id="probe">{{ posts|length }} 篇 · {{ theme_pages|join:"," }}</p>{% endblock %}`)
	addThemePage(t, appDir, theme, "broken.html", `{% if %}`)
	buildDir := t.TempDir()
	r := newRealPageRenderer(t, appDir, theme, buildDir)

	data := categoryTestData(theme)
	data.ThemePages = r.ThemePageSlugs(data.ThemeConfig)
	if err := r.RenderThemePages(context.Background(), buildDir, data); err != nil {
		t.Fatalf("RenderThemePages 失败: %v", err)
	}

	html, err := os.ReadFile(filepath.Join(buildDir, "shelf", FileIndexHTML))
	if err != nil {
		t.Fatalf("/shelf/ 未生成: %v", err)
	}
	if !strings.Contains(string(html), `<p id="probe">1 篇 · broken,shelf</p>`) {
		t.Errorf("页面应拿到全站数据和页面列表，产物：\n%s", truncate(string(html)))
	}
	if !strings.Contains(string(html), `class="site-header"`) {
		t.Errorf("页面应套用主题的 base 布局，产物：\n%s", truncate(string(html)))
	}
	if _, err := os.Stat(filepath.Join(buildDir, "broken", FileIndexHTML)); err == nil {
		t.Errorf("模板出错的页面不应生成")
	}
	if w := strings.Join(r.TakeWarnings(), "\n"); !strings.Contains(w, "/broken/") {
		t.Errorf("模板出错应上报警告，实际：%s", w)
	}
}

func TestThemePageOwnDescription(t *testing.T) {
	const theme = "flavor-theme"
	appDir := stageTheme(t, theme)
	addThemePage(t, appDir, theme, "shelf.html",
		`{% extends "base.html" %}{% block head %}<meta name="description" content="看过的电影 &amp; 读过的书">{% endblock %}{% block content %}x{% endblock %}`)
	buildDir := t.TempDir()
	r := newRealPageRenderer(t, appDir, theme, buildDir)
	r.SetPostProcessor(NewHtmlPostProcessor(&domain.SeoSetting{}, &domain.CdnSetting{}, &domain.PwaSetting{},
		"https://example.com", "Test Site", "站点描述", "zh-CN", "", theme, "", false))

	data := categoryTestData(theme)
	data.ThemePages = r.ThemePageSlugs(data.ThemeConfig)
	if err := r.RenderThemePages(context.Background(), buildDir, data); err != nil {
		t.Fatal(err)
	}
	html, _ := os.ReadFile(filepath.Join(buildDir, "shelf", FileIndexHTML))
	if n := strings.Count(string(html), `name="description"`); n != 1 {
		t.Errorf("description 应只有 1 条，实际 %d 条：\n%s", n, truncate(string(html)))
	}
	if !strings.Contains(string(html), `content="看过的电影 &amp; 读过的书"`) {
		t.Errorf("应采用页面自带的描述，产物：\n%s", truncate(string(html)))
	}
}

func TestSitemapIncludesThemePages(t *testing.T) {
	buildDir := t.TempDir()
	g := NewSeoGenerator()
	g.SetManifest(NewRenderManifest(buildDir))

	data := categoryTestData("flavor-theme")
	data.ThemeConfig.Domain = "https://example.com"
	data.ThemePages = []string{"shelf"}

	if err := g.RenderSitemap(buildDir, data); err != nil {
		t.Fatalf("RenderSitemap 失败: %v", err)
	}
	xml, err := os.ReadFile(filepath.Join(buildDir, "sitemap.xml"))
	if err != nil {
		t.Fatalf("sitemap 未生成: %v", err)
	}
	if !strings.Contains(string(xml), "https://example.com/shelf/") {
		t.Errorf("sitemap 缺少主题页面，产物:\n%s", truncate(string(xml)))
	}
}
