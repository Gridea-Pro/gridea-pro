package engine

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gridea-pro/backend/internal/template"
)

// Agent 搜索端点（/.well-known/search）：给 AI Agent 用的站点检索接口，
// 接口形状对齐 Cloudflare Search for Agents（GET ?q= 返回 Markdown 原文片段），
// 但不依赖 Cloudflare 托管域名——渲染时生成静态索引 search-index.json 与
// Cloudflare Pages Function（functions/.well-known/search.js），部署到
// Cloudflare Pages 后端点即可用；其他静态托管下索引文件本身也可被直接读取。
// 由 SEO 设置里的 agentSearchEnabled 控制，默认关闭（端点需要 Pages Functions
// 运行时，默认开启会在不支持的平台上留下指向 404 的发现 meta）。

// AgentSearchIndexFileName 静态索引文件名（站点根目录）
const AgentSearchIndexFileName = "search-index.json"

// AgentSearchEndpointPath 端点路径
const AgentSearchEndpointPath = "/.well-known/search"

//go:embed agent_search_function.js
var agentSearchFunctionJS []byte

type agentSearchDocument struct {
	Type        string   `json:"type"` // post / memo
	Title       string   `json:"title"`
	URL         string   `json:"url"`
	Date        string   `json:"date,omitempty"` // YYYY-MM-DD
	Description string   `json:"description,omitempty"`
	Tags        []string `json:"tags"`
	Category    string   `json:"category,omitempty"`
	Chunks      []string `json:"chunks"`
}

type agentSearchIndex struct {
	Site      string                `json:"site"`
	SiteName  string                `json:"siteName"`
	Author    string                `json:"author,omitempty"`
	Endpoint  string                `json:"endpoint"`
	Documents []agentSearchDocument `json:"documents"`
}

// AgentSearchEndpoint 返回端点的绝对地址（未配置域名时为相对路径），
// 含 {query} 占位符，与 Cloudflare Search for Agents 的发现 meta 形状一致。
func AgentSearchEndpoint(domain string) string {
	return strings.TrimRight(domain, "/") + AgentSearchEndpointPath + "?q={query}"
}

// BuildAgentSearchIndex 从模板数据构建检索索引。只收录列表可见的已发布文章
// （与 llms.txt / sitemap 一致，隐藏文章与草稿不进索引）与闪念。
// 内容不变时输出逐字节相同（不写生成时间），避免每次渲染都产生无意义的部署 diff。
func BuildAgentSearchIndex(data *template.TemplateData, author string) agentSearchIndex {
	domainURL := strings.TrimRight(data.ThemeConfig.Domain, "/")
	abs := func(link string) string {
		if domainURL != "" && strings.HasPrefix(link, "/") {
			return domainURL + link
		}
		return link
	}

	docs := []agentSearchDocument{}
	for _, p := range getVisiblePosts(data.Posts) {
		tags := make([]string, 0, len(p.Tags))
		for _, t := range p.Tags {
			tags = append(tags, t.Name)
		}
		category := ""
		if len(p.Categories) > 0 {
			category = p.Categories[0].Name
		}
		date := ""
		if !p.CreatedAt.IsZero() {
			date = p.CreatedAt.Format("2006-01-02")
		}
		docs = append(docs, agentSearchDocument{
			Type:        "post",
			Title:       p.Title,
			URL:         abs(p.Link),
			Date:        date,
			Description: oneLine(postDescription(&p)),
			Tags:        tags,
			Category:    category,
			Chunks:      chunkPlainText(htmlParagraphs(string(p.Content))),
		})
	}

	memosPath := data.ThemeConfig.MemosPath
	if memosPath == "" {
		memosPath = DefaultMemosPath
	}
	for _, m := range data.Memos {
		text := strings.TrimSpace(stripHTMLForSearch(string(m.Content)))
		if text == "" {
			continue
		}
		title := []rune(text)
		if len(title) > 24 {
			title = title[:24]
		}
		tags := m.Tags
		if tags == nil {
			tags = []string{}
		}
		docs = append(docs, agentSearchDocument{
			Type:   "memo",
			Title:  string(title),
			URL:    abs("/" + strings.Trim(memosPath, "/") + "/"),
			Date:   m.CreatedAtISO,
			Tags:   tags,
			Chunks: chunkPlainText([]string{text}),
		})
	}

	return agentSearchIndex{
		Site:      domainURL,
		SiteName:  data.ThemeConfig.SiteName,
		Author:    author,
		Endpoint:  AgentSearchEndpoint(data.ThemeConfig.Domain),
		Documents: docs,
	}
}

var blockEndRe = regexp.MustCompile(`(?i)</(p|div|li|h[1-6]|blockquote|pre|tr)>|<br\s*/?>`)

// htmlParagraphs 把文章 HTML 拆成纯文本段落（保留段落边界，供分块摘录）。
func htmlParagraphs(html string) []string {
	var paras []string
	for _, part := range blockEndRe.Split(html, -1) {
		if text := strings.TrimSpace(stripHTMLForSearch(part)); text != "" {
			paras = append(paras, text)
		}
	}
	return paras
}

// chunkPlainText 把段落合并成约 700 字的片段；超长单段按字数硬切。
func chunkPlainText(paras []string) []string {
	const size = 700
	var out []string
	cur := ""
	flush := func() {
		if cur != "" {
			out = append(out, cur)
			cur = ""
		}
	}
	for _, p := range paras {
		if cur != "" && len([]rune(cur))+len([]rune(p))+2 > size {
			flush()
		}
		if cur == "" {
			cur = p
		} else {
			cur += "\n\n" + p
		}
		for len([]rune(cur)) > size*2 {
			r := []rune(cur)
			out = append(out, string(r[:size]))
			cur = string(r[size:])
		}
	}
	flush()
	if len(out) == 0 {
		return []string{}
	}
	return out
}

// RenderAgentSearch 写出 search-index.json 与 Cloudflare Pages Function。
func (g *SeoGenerator) RenderAgentSearch(buildDir string, data *template.TemplateData, author string) error {
	index := BuildAgentSearchIndex(data, author)
	raw, err := json.Marshal(index)
	if err != nil {
		return fmt.Errorf("序列化 Agent 搜索索引失败: %w", err)
	}
	if err := g.manifest.WriteFile(filepath.Join(buildDir, AgentSearchIndexFileName), raw, 0644); err != nil {
		return err
	}
	fnPath := filepath.Join(buildDir, "functions", ".well-known", "search.js")
	if err := os.MkdirAll(filepath.Dir(fnPath), 0755); err != nil {
		return err
	}
	if err := g.manifest.WriteFile(fnPath, agentSearchFunctionJS, 0644); err != nil {
		return err
	}
	g.logger.Info(fmt.Sprintf("✅ Agent 搜索端点生成成功 (%d 个文档)", len(index.Documents)))
	return nil
}
