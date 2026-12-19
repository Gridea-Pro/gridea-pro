package engine

import (
	"fmt"
	"path/filepath"
	"strings"

	"gridea-pro/backend/internal/template"
)

// LlmsTxtFileName 站点根目录下的 llms.txt（https://llmstxt.org）
const LlmsTxtFileName = "llms.txt"

// LlmsTxtOptions 生成 llms.txt 所需的设置项
type LlmsTxtOptions struct {
	Summary            string   // 简介（blockquote）：SEO 站点描述，空则用站点描述
	Extra              string   // 补充说明（Markdown），原样放在简介之后
	OptionalCategories []string // 归入「## Optional」的分类 slug
	AgentSearch        bool     // 附 Agent 搜索端点（/.well-known/search）指引段
}

// BuildLlmsTxt 按 llmstxt.org 的格式生成内容：
//
//	# 站点名
//	> 简介
//	补充说明
//	## 分类名（按分类管理里的顺序）
//	- [标题](绝对地址): 文章摘要
//	## 其他文章（未分类）
//	## Optional（用户指定可跳过的分类）
//
// 只收录列表里可见的已发布文章（与 sitemap 一致）；一篇文章属于多个分类时只出现在第一个分类下。
func BuildLlmsTxt(data *template.TemplateData, opt LlmsTxtOptions) string {
	domainURL := strings.TrimRight(data.ThemeConfig.Domain, "/")
	optional := map[string]bool{}
	for _, slug := range opt.OptionalCategories {
		optional[slug] = true
	}

	// 按分类管理里的顺序分组
	groups := map[string][]template.PostView{}
	var uncategorized []template.PostView
	for _, p := range getVisiblePosts(data.Posts) {
		if len(p.Categories) == 0 {
			uncategorized = append(uncategorized, p)
			continue
		}
		groups[p.Categories[0].Slug] = append(groups[p.Categories[0].Slug], p)
	}

	line := func(p template.PostView) string {
		link := p.Link
		if domainURL != "" && strings.HasPrefix(link, "/") {
			link = domainURL + link
		}
		title := strings.NewReplacer("[", "［", "]", "］").Replace(p.Title)
		desc := oneLine(postDescription(&p))
		if desc == "" {
			return fmt.Sprintf("- [%s](%s)\n", title, link)
		}
		return fmt.Sprintf("- [%s](%s): %s\n", title, link, desc)
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "# %s\n\n", oneLine(data.ThemeConfig.SiteName))
	if s := oneLine(opt.Summary); s != "" {
		fmt.Fprintf(&sb, "> %s\n\n", s)
	}
	if extra := strings.TrimSpace(opt.Extra); extra != "" {
		sb.WriteString(extra + "\n\n")
	}

	var optionalPosts []template.PostView
	for _, c := range data.Categories {
		posts := groups[c.Slug]
		if len(posts) == 0 {
			continue
		}
		if optional[c.Slug] {
			optionalPosts = append(optionalPosts, posts...)
			continue
		}
		fmt.Fprintf(&sb, "## %s\n\n", oneLine(c.Name))
		if d := oneLine(c.Description); d != "" {
			sb.WriteString(d + "\n\n")
		}
		for _, p := range posts {
			sb.WriteString(line(p))
		}
		sb.WriteString("\n")
	}
	if len(uncategorized) > 0 {
		heading := "Other posts"
		if strings.HasPrefix(strings.ToLower(data.ThemeConfig.Language), "zh") {
			heading = "其他文章"
		}
		fmt.Fprintf(&sb, "## %s\n\n", heading)
		for _, p := range uncategorized {
			sb.WriteString(line(p))
		}
		sb.WriteString("\n")
	}
	if len(optionalPosts) > 0 {
		sb.WriteString("## Optional\n\n")
		for _, p := range optionalPosts {
			sb.WriteString(line(p))
		}
		sb.WriteString("\n")
	}
	if opt.AgentSearch {
		sb.WriteString("## Agent search\n\n")
		fmt.Fprintf(&sb, "- Search endpoint: `GET %s` returns Markdown excerpts with source links; query with keywords or a natural-language question instead of crawling individual pages.\n\n",
			AgentSearchEndpoint(data.ThemeConfig.Domain))
	}
	return strings.TrimRight(sb.String(), "\n") + "\n"
}

// oneLine 把多行文本压成一行（llms.txt 的标题、简介、列表项都要求单行）
func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// RenderLlmsTxt 写出站点根目录的 llms.txt
func (g *SeoGenerator) RenderLlmsTxt(buildDir string, data *template.TemplateData, opt LlmsTxtOptions) error {
	content := BuildLlmsTxt(data, opt)
	g.logger.Info(fmt.Sprintf("✅ llms.txt 生成成功 (%d 篇文章)", len(getVisiblePosts(data.Posts))))
	return g.manifest.WriteFile(filepath.Join(buildDir, LlmsTxtFileName), []byte(content), 0644)
}
