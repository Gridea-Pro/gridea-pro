package engine

import (
	"gridea-pro/backend/internal/domain"
	"gridea-pro/backend/internal/template"
	"strings"
	"testing"
	"unicode/utf8"
)

func descTestData(lang string) *template.TemplateData {
	return &template.TemplateData{ThemeConfig: template.ThemeConfigView{SiteName: "述尔", Language: lang}}
}

func TestTagPageDescListsTitlesWithinLimit(t *testing.T) {
	var posts []template.PostView
	for _, title := range []string{"第一篇很长很长的文章标题用来占位置", "第二篇很长很长的文章标题用来占位置", "第三篇很长很长的文章标题用来占位置",
		"第四篇很长很长的文章标题用来占位置", "第五篇很长很长的文章标题用来占位置", "第六篇很长很长的文章标题用来占位置",
		"第七篇很长很长的文章标题用来占位置", "第八篇很长很长的文章标题用来占位置"} {
		posts = append(posts, template.PostView{Title: title})
	}
	got := tagPageDesc(descTestData("zh-CN"), template.TagView{Name: "AI"}, posts)
	if !strings.HasPrefix(got, "述尔中标签「AI」下的 8 篇文章：《第一篇") {
		t.Fatalf("unexpected prefix: %s", got)
	}
	if n := utf8.RuneCountInString(got); n > pageDescMaxRunes {
		t.Fatalf("too long (%d): %s", n, got)
	}
	if !strings.HasSuffix(got, "等") {
		t.Fatalf("overflow should end with 等: %s", got)
	}
}

func TestTagPageDescPadsShortWithFirstPostDescription(t *testing.T) {
	posts := []template.PostView{{Title: "NanoID", Description: "为什么把全部实体的 ID 统一为 6 位 NanoID，以及迁移过程。"}}
	got := tagPageDesc(descTestData("zh-CN"), template.TagView{Name: "NanoID"}, posts)
	if !strings.Contains(got, "《NanoID》 — 为什么把全部实体") {
		t.Fatalf("short desc should append first post description: %s", got)
	}
}

func TestCategoryPageDescPrefersOwnDescription(t *testing.T) {
	long := strings.Repeat("这是站长自己写的分类描述，", 6)
	if got := categoryPageDesc(descTestData("zh-CN"), template.CategoryView{Name: "Tech", Description: "  " + long + "\n "}, nil); got != strings.TrimSpace(long) {
		t.Fatalf("long own description should be used as is, got %q", got)
	}
	posts := []template.PostView{{Title: "A"}}
	got := categoryPageDesc(descTestData("zh-CN"), template.CategoryView{Name: "技术实践", Description: "技术文章"}, posts)
	if !strings.HasPrefix(got, "技术文章。述尔「技术实践」分类下的 1 篇文章：《A》") {
		t.Fatalf("short own description should lead the generated one, got %q", got)
	}
}

func TestPageDescEnglish(t *testing.T) {
	got := tagsPageDesc(descTestData("en"), []template.TagView{{Name: "go", Count: 1}, {Name: "ai", Count: 5}})
	if got != "All 2 tags on 述尔: ai, go" {
		t.Fatalf("got %q", got)
	}
}

func TestProcessPageUsesPageDescription(t *testing.T) {
	pp := NewHtmlPostProcessor(&domain.SeoSetting{}, nil, nil, "https://example.com", "述尔", "站点描述", "zh-CN", "", "t", "1", false)
	out := pp.ProcessPage("<html><head><title>x</title></head><body></body></html>", "tag", "/tag/ai/", nil, "标签页专属描述")
	if !strings.Contains(out, `<meta name="description" content="标签页专属描述">`) {
		t.Fatalf("page description not used:\n%s", out)
	}
	out = pp.Process("<html><head><title>x</title></head><body></body></html>", "index", "/", nil)
	if !strings.Contains(out, `<meta name="description" content="站点描述">`) {
		t.Fatalf("home should keep site description:\n%s", out)
	}
}

func TestMemosAndLinksPageDescUseContent(t *testing.T) {
	d := descTestData("zh-CN")
	d.Memos = []template.MemoView{{Content: "<p>旧的一条</p>", CreatedAtISO: "2026-01-01"}, {Content: "<p>最新的<b>一条</b></p>", CreatedAtISO: "2026-04-22"}}
	if got := memosPageDesc(d); got != "述尔的闪念：2 条随手记下的短想法，最近一条写于 2026-04-22：「最新的一条」、「旧的一条」" {
		t.Fatalf("memos got %q", got)
	}
	d.Site.CustomConfig = map[string]interface{}{"links": []map[string]interface{}{
		{"siteName": "Gridea Pro", "description": "静态博客客户端"}, {"siteName": "GitHub"}}}
	if got := linksPageDesc(d); got != "述尔的友情链接：Gridea Pro（静态博客客户端）、GitHub" {
		t.Fatalf("links got %q", got)
	}
	d.Site.CustomConfig = nil
	if got := linksPageDesc(d); got != "述尔的友情链接：推荐的博客与站点。" {
		t.Fatalf("empty links got %q", got)
	}
}
