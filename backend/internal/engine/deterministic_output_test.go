package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestSitemapAndFeedStableAcrossBuilds 内容不变时 sitemap.xml 与 feed.xml 必须逐字节相同，
// lastmod 取最新文章的修改时间。
func TestSitemapAndFeedStableAcrossBuilds(t *testing.T) {
	data := categoryTestData("flavor-theme")
	data.ThemeConfig.Domain = "https://example.com"
	latest := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	for i := range data.Posts {
		data.Posts[i].Published = true
		data.Posts[i].UpdatedAt = latest.Add(-time.Duration(i+1) * time.Hour)
	}
	data.Posts[len(data.Posts)-1].UpdatedAt = latest

	render := func() (string, string) {
		buildDir := t.TempDir()
		g := NewSeoGenerator()
		g.SetManifest(NewRenderManifest(buildDir))
		if err := g.RenderSitemap(buildDir, data); err != nil {
			t.Fatal(err)
		}
		if err := g.RenderRSS(buildDir, data); err != nil {
			t.Fatal(err)
		}
		sm, _ := os.ReadFile(filepath.Join(buildDir, "sitemap.xml"))
		feed, _ := os.ReadFile(filepath.Join(buildDir, "feed.xml"))
		return string(sm), string(feed)
	}
	sm1, feed1 := render()
	time.Sleep(1100 * time.Millisecond)
	sm2, feed2 := render()
	if sm1 != sm2 {
		t.Error("两次生成的 sitemap.xml 不一致")
	}
	if feed1 != feed2 {
		t.Error("两次生成的 feed.xml 不一致")
	}
	if want := "<loc>https://example.com/</loc>\n    <lastmod>" + latest.Format("2006-01-02T15:04:05-07:00"); !strings.Contains(sm1, want) {
		t.Errorf("首页 lastmod 应为最新文章的修改时间，产物:\n%s", truncate(sm1))
	}
}

// TestSitemapOmitsLastModWithoutPosts 没有文章时不写 lastmod，而不是写生成时间。
func TestSitemapOmitsLastModWithoutPosts(t *testing.T) {
	data := categoryTestData("flavor-theme")
	data.ThemeConfig.Domain = "https://example.com"
	data.Posts = nil
	buildDir := t.TempDir()
	g := NewSeoGenerator()
	g.SetManifest(NewRenderManifest(buildDir))
	if err := g.RenderSitemap(buildDir, data); err != nil {
		t.Fatal(err)
	}
	sm, _ := os.ReadFile(filepath.Join(buildDir, "sitemap.xml"))
	if strings.Contains(string(sm), "<lastmod>") {
		t.Errorf("没有文章时不应出现 lastmod，产物:\n%s", truncate(string(sm)))
	}
}

// TestContentVersionFollowsContent 内容相同版本号相同；任一文件内容变化版本号就变；排除的文件不影响。
func TestContentVersionFollowsContent(t *testing.T) {
	build := func(index, extra string) string {
		dir := t.TempDir()
		m := NewRenderManifest(dir)
		for rel, body := range map[string]string{"index.html": index, "a/b.css": "body{}", serviceWorkerFile: extra} {
			p := filepath.Join(dir, filepath.FromSlash(rel))
			_ = os.MkdirAll(filepath.Dir(p), 0o755)
			if err := m.WriteFile(p, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return m.ContentVersion(serviceWorkerFile)
	}
	v1 := build("<h1>a</h1>", "sw-1")
	if v2 := build("<h1>a</h1>", "sw-2"); v1 != v2 {
		t.Errorf("内容相同（只有排除的文件不同）时版本号应相同：%s vs %s", v1, v2)
	}
	if v3 := build("<h1>b</h1>", "sw-1"); v1 == v3 {
		t.Error("内容变化后版本号应改变")
	}
	if len(v1) != 16 {
		t.Errorf("版本号长度应为 16，实际 %q", v1)
	}
}
