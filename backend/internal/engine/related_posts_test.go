package engine

import (
	"html/template"
	"testing"
	"time"

	tpl "gridea-pro/backend/internal/template"
)

func relatedPost(file, title, desc, content string, day int, cats []string, tags []string) tpl.PostView {
	p := tpl.PostView{
		FileName:    file,
		Title:       title,
		Description: desc,
		Content:     template.HTML(content),
		Link:        "/post/" + file + "/",
		Published:   true,
		CreatedAt:   time.Date(2026, 1, day, 0, 0, 0, 0, time.UTC),
	}
	for _, c := range cats {
		p.Categories = append(p.Categories, tpl.CategoryView{Name: c, Slug: c})
	}
	for _, t := range tags {
		p.Tags = append(p.Tags, tpl.TagView{Name: t, Slug: t})
	}
	return p
}

func relatedFiles(list []tpl.SimplePostView) []string {
	var out []string
	for _, p := range list {
		out = append(out, p.FileName)
	}
	return out
}

func TestRelatedTokens(t *testing.T) {
	got := relatedTokens("Hexo、Hugo 静态博客 v2")
	want := map[string]bool{"hexo": true, "hugo": true, "静态": true, "态博": true, "博客": true, "v2": true}
	if len(got) != len(want) {
		t.Fatalf("tokens = %v", got)
	}
	for _, tok := range got {
		if !want[tok] {
			t.Fatalf("unexpected token %q in %v", tok, got)
		}
	}
	// 两个字都是虚词的字对不计入
	for _, tok := range relatedTokens("我们的博客") {
		if tok == "我们" {
			t.Fatalf("stop pair kept: %v", relatedTokens("我们的博客"))
		}
	}
}

func TestComputeRelatedPosts(t *testing.T) {
	posts := []tpl.PostView{
		relatedPost("cold-1", "感冒求生手册", "感冒不需要消炎药", "<h2>感冒病毒</h2>", 1, []string{"health"}, []string{"cold"}),
		relatedPost("cold-2", "感冒时身体在打什么仗", "免疫系统对抗感冒病毒", "<h2>免疫反应</h2>", 2, []string{"health"}, []string{"cold"}),
		relatedPost("cold-3", "为什么我一感冒就要命", "感冒与免疫力", "", 3, []string{"health"}, []string{"cold"}),
		relatedPost("mcp-1", "从零构建 MCP 服务", "让 AI 直接操作博客的 MCP 服务", "<h2>MCP 工具设计</h2>", 4, []string{"product"}, nil),
		relatedPost("mcp-2", "MCP 的设计理念", "MCP 服务的技术取舍", "<h3>工具粒度</h3>", 5, []string{"product"}, nil),
		relatedPost("misc", "程序正义与实体正义", "规则与良知", "", 6, []string{"humanities"}, nil),
		relatedPost("hidden", "感冒隐藏页", "感冒", "", 7, []string{"health"}, []string{"cold"}),
	}
	posts[6].HideInList = true
	for i := 0; i < 20; i++ { // 填充，使 product 成为大分类
		posts = append(posts, relatedPost("filler-"+string(rune('a'+i)), "产品随笔", "随笔", "", 8+i, []string{"product"}, nil))
	}

	rel := computeRelatedPosts(posts)

	cold := relatedFiles(rel["cold-1"])
	if len(cold) != 2 || cold[0] == "hidden" || cold[1] == "hidden" {
		t.Fatalf("cold-1 related = %v, want the other two cold posts", cold)
	}
	for _, f := range cold {
		if f != "cold-2" && f != "cold-3" {
			t.Fatalf("cold-1 related = %v", cold)
		}
	}
	if got := relatedFiles(rel["mcp-1"]); len(got) == 0 || got[0] != "mcp-2" {
		t.Fatalf("mcp-1 related = %v, want mcp-2 first", got)
	}
	if got := rel["misc"]; len(got) != 0 {
		t.Fatalf("unrelated post should get no recommendation, got %v", relatedFiles(got))
	}
	if _, ok := rel["hidden"]; ok {
		t.Fatalf("hidden post should not be computed")
	}
	if rel["cold-1"][0].DateFormat != "" || rel["cold-1"][0].Link == "" {
		t.Fatalf("unexpected view: %+v", rel["cold-1"][0])
	}
	for f, list := range rel {
		if len(list) > relatedMaxPosts {
			t.Fatalf("%s has %d related posts", f, len(list))
		}
	}
}
