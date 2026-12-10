package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gridea-pro/backend/internal/domain"
	"gridea-pro/backend/internal/template"
)

func TestSectionURL(t *testing.T) {
	if got := sectionURL("post", "hello"); got != "/post/hello/" {
		t.Fatalf("默认模式应为 /post/hello/，实际 %s", got)
	}
	if got := sectionURL("", "hello"); got != "/hello/" {
		t.Fatalf("精简模式应为 /hello/，实际 %s", got)
	}
	if got := blogListPath(""); got != "post" {
		t.Fatalf("精简模式下博客列表仍在 /post/，实际 %s", got)
	}
}

// 文章链接、标签链接跟随配置：精简模式不再退回 /post/、/tag/。
func TestConvertPost_LinksFollowPathMode(t *testing.T) {
	b := NewTemplateDataBuilder(nil, nil, nil, NewThemeConfigService(t.TempDir()))
	post := domain.Post{FileName: "hello", Title: "你好", Tags: []string{"Go"}, Published: true, CreatedAt: time.Now()}
	tagByName := map[string]domain.Tag{"Go": {ID: "t1", Name: "Go", Slug: "go"}}

	cases := []struct {
		postPath, tagPath, wantLink, wantTag string
	}{
		{"post", "tag", "/post/hello/", "/tag/go/"},
		{"", "", "/hello/", "/go/"},
		{"", "tag", "/hello/", "/tag/go/"},
	}
	for _, c := range cases {
		cfg := domain.ThemeConfig{PostPath: c.postPath, TagPath: c.tagPath}
		pv := b.convertPost(post, cfg, nil, nil, nil, tagByName)
		if pv.Link != c.wantLink {
			t.Errorf("postPath=%q：文章链接应为 %s，实际 %s", c.postPath, c.wantLink, pv.Link)
		}
		if len(pv.Tags) != 1 || pv.Tags[0].Link != c.wantTag {
			t.Errorf("tagPath=%q：标签链接应为 %s，实际 %+v", c.tagPath, c.wantTag, pv.Tags)
		}
	}
}

func renderPostAt(t *testing.T, postPath string) string {
	t.Helper()
	r, _, buildDir := newRecordingPageRenderer(t)
	r.dataBuilder = NewTemplateDataBuilder(nil, nil, nil, NewThemeConfigService(t.TempDir()))
	data := &template.TemplateData{}
	data.ThemeConfig.PostPath = postPath
	data.ThemeConfig.Domain = "https://example.com"
	post := domain.Post{FileName: "hello", Title: "你好", Published: true, CreatedAt: time.Now()}
	if err := r.RenderPost(context.Background(), buildDir, post, data); err != nil {
		t.Fatal(err)
	}
	return buildDir
}

func TestRenderPost_RootModeWritesPageAndRedirect(t *testing.T) {
	buildDir := renderPostAt(t, "")
	if _, err := os.Stat(filepath.Join(buildDir, "hello", FileIndexHTML)); err != nil {
		t.Fatalf("精简模式应生成 /hello/：%v", err)
	}
	redirect, err := os.ReadFile(filepath.Join(buildDir, "post", "hello", FileIndexHTML))
	if err != nil {
		t.Fatalf("精简模式应在旧网址 /post/hello/ 生成跳转页：%v", err)
	}
	for _, want := range []string{`url=/hello/`, `rel="canonical" href="https://example.com/hello/"`, `noindex`} {
		if !strings.Contains(string(redirect), want) {
			t.Fatalf("跳转页缺少 %q：\n%s", want, redirect)
		}
	}
}

func TestRenderPost_DefaultModeUnchanged(t *testing.T) {
	buildDir := renderPostAt(t, "post")
	if _, err := os.Stat(filepath.Join(buildDir, "post", "hello", FileIndexHTML)); err != nil {
		t.Fatalf("默认模式应生成 /post/hello/：%v", err)
	}
	if _, err := os.Stat(filepath.Join(buildDir, "hello")); !os.IsNotExist(err) {
		t.Fatalf("默认模式不应在根目录生成文章目录")
	}
}

// 精简模式下与站点页面重名的文章、与页面或文章重名的标签被跳过并给出警告。
func TestRootConflicts(t *testing.T) {
	r, _, _ := newRecordingPageRenderer(t)
	data := &template.TemplateData{
		Posts: []template.PostView{
			{FileName: "tags", Published: true},
			{FileName: "archives", Published: true},
			{FileName: "hello", Published: true},
			{FileName: "draft-tags", Published: false},
		},
		Tags: []template.TagView{
			{Name: "Hello", Slug: "hello"},
			{Name: "Go", Slug: "go"},
			{Name: "Memos", Slug: "memos"},
		},
		ThemePages: []string{"now"},
	}
	data.ThemeConfig.ThemeName = "none"
	data.ThemeConfig.TagPath = ""
	data.ThemeConfig.PostPath = ""

	posts, tags := r.rootConflicts(data)
	if !posts["tags"] || !posts["archives"] || posts["hello"] || len(posts) != 2 {
		t.Fatalf("应跳过 tags、archives 两篇文章，实际 %v", posts)
	}
	if !tags["hello"] || !tags["memos"] || tags["go"] || len(tags) != 2 {
		t.Fatalf("应跳过与文章重名的 hello 和与闪念页重名的 memos 标签，实际 %v", tags)
	}
	if w := r.TakeWarnings(); len(w) != 2 {
		t.Fatalf("应有文章、标签各一条警告，实际 %v", w)
	}

	// 默认模式没有冲突可言
	data.ThemeConfig.PostPath, data.ThemeConfig.TagPath = "post", "tag"
	posts, tags = r.rootConflicts(data)
	if len(posts)+len(tags) != 0 {
		t.Fatalf("默认模式不应跳过任何条目，实际 %v %v", posts, tags)
	}
}
