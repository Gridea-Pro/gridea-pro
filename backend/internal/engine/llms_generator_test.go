package engine

import (
	"strings"
	"testing"

	"gridea-pro/backend/internal/template"
)

func llmsData() *template.TemplateData {
	gp := template.CategoryView{Name: "Gridea Pro", Slug: "gridea-pro", Description: "产品与工程"}
	health := template.CategoryView{Name: "健康科普", Slug: "health"}
	empty := template.CategoryView{Name: "空分类", Slug: "empty"}
	d := &template.TemplateData{}
	d.ThemeConfig.SiteName = "述尔"
	d.ThemeConfig.Domain = "https://are.ink/"
	d.ThemeConfig.Language = "zh-CN"
	d.Categories = []template.CategoryView{gp, health, empty}
	d.Posts = []template.PostView{
		{Title: "MCP 设计", Link: "/post/mcp/", Description: "为什么选 MCP", Published: true, Categories: []template.CategoryView{gp, health}},
		{Title: "感冒手册", Link: "/post/cold/", Description: "感冒科普\n第 1 篇", Published: true, Categories: []template.CategoryView{health}},
		{Title: "为什么写博客", Link: "/post/why/", Abstract: "<p>记录对抗遗忘</p>", Published: true},
		{Title: "关于", Link: "/post/about/", Published: true, HideInList: true},
		{Title: "草稿", Link: "/post/draft/", Published: false},
	}
	return d
}

func TestBuildLlmsTxt(t *testing.T) {
	out := BuildLlmsTxt(llmsData(), LlmsTxtOptions{
		Summary: "述尔是 Eliauk 的个人博客。", Extra: "- 作者介绍：[关于](https://are.ink/post/about/)",
		OptionalCategories: []string{"health"},
	})
	want := `# 述尔

> 述尔是 Eliauk 的个人博客。

- 作者介绍：[关于](https://are.ink/post/about/)

## Gridea Pro

产品与工程

- [MCP 设计](https://are.ink/post/mcp/): 为什么选 MCP

## 其他文章

- [为什么写博客](https://are.ink/post/why/): 记录对抗遗忘

## Optional

- [感冒手册](https://are.ink/post/cold/): 感冒科普 第 1 篇
`
	if out != want {
		t.Fatalf("llms.txt 不符合预期:\n%s\n--- want ---\n%s", out, want)
	}
}

// 隐藏文章、草稿不收录；空分类不出标题；没有 Optional 时不出 Optional 段。
func TestBuildLlmsTxtSkipsHiddenAndEmpty(t *testing.T) {
	out := BuildLlmsTxt(llmsData(), LlmsTxtOptions{})
	for _, bad := range []string{"/post/about/", "/post/draft/", "## 空分类", "## Optional", "> "} {
		if strings.Contains(out, bad) {
			t.Errorf("不应包含 %q:\n%s", bad, out)
		}
	}
	if !strings.Contains(out, "## 健康科普\n\n- [感冒手册]") {
		t.Errorf("未设为 Optional 的分类应正常成段:\n%s", out)
	}
}
