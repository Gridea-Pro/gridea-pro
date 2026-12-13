package engine

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/net/html"

	"gridea-pro/backend/internal/template"
)

// SearchIndexBuilder 负责生成搜索索引数据
type SearchIndexBuilder struct {
	logger   *slog.Logger
	manifest *RenderManifest
}

// NewSearchIndexBuilder 创建 SearchIndexBuilder
func NewSearchIndexBuilder() *SearchIndexBuilder {
	return &SearchIndexBuilder{
		logger: slog.Default(),
	}
}

// SetManifest 设置渲染产物跟踪器
func (b *SearchIndexBuilder) SetManifest(m *RenderManifest) {
	b.manifest = m
}

// memoSearchTitleLen 闪念没有标题，取正文开头这么多字作为搜索结果里的标题
const memoSearchTitleLen = 30

// RenderSearchJSON 生成搜索数据 /api/search.json
// includeMemos 为 true 时一并收录闪念；主题没有闪念页模板时应传 false，否则搜索结果会链到不存在的页面。
func (b *SearchIndexBuilder) RenderSearchJSON(buildDir string, data *template.TemplateData, includeMemos bool) error {
	var entries []searchEntry
	for _, post := range data.Posts {
		if post.HideInList {
			continue
		}
		// 将 HTML 内容转为纯文本用于搜索
		plainContent := stripHTMLForSearch(string(post.Content))
		// 限制内容长度，3000 字足以覆盖绝大多数搜索场景
		if len([]rune(plainContent)) > 3000 {
			plainContent = string([]rune(plainContent)[:3000])
		}

		// 收集标签名称
		var tagNames []string
		for _, t := range post.Tags {
			tagNames = append(tagNames, t.Name)
		}

		entries = append(entries, searchEntry{
			Type:    searchTypePost,
			Title:   post.Title,
			Link:    post.Link,
			Date:    post.DateFormat,
			Tags:    tagNames,
			Content: plainContent,
		})
	}

	postCount := len(entries)
	if includeMemos {
		entries = append(entries, memoSearchEntries(data)...)
	}

	jsonData, err := json.Marshal(entries)
	if err != nil {
		return fmt.Errorf("序列化搜索数据失败: %w", err)
	}

	apiDir := filepath.Join(buildDir, "api")
	if err := os.MkdirAll(apiDir, 0755); err != nil {
		return err
	}

	b.logger.Info(fmt.Sprintf("✅ 搜索数据生成成功 (%d 篇文章, %d 条闪念)", postCount, len(entries)-postCount))
	return b.manifest.WriteFile(filepath.Join(apiDir, "search.json"), jsonData, 0644)
}

// memoSearchEntries 把闪念转成搜索条目，链接指向闪念页里这条闪念的锚点 #memo-<id>。
func memoSearchEntries(data *template.TemplateData) []searchEntry {
	if len(data.Memos) == 0 {
		return nil
	}
	memosPath := strings.Trim(data.ThemeConfig.MemosPath, "/")
	if memosPath == "" {
		memosPath = DefaultMemosPath
	}
	pageLink := "/" + memosPath + "/"

	entries := make([]searchEntry, 0, len(data.Memos))
	for _, memo := range data.Memos {
		plainContent := stripHTMLForSearch(string(memo.Content))
		if plainContent == "" {
			continue
		}
		runes := []rune(plainContent)
		title := plainContent
		if len(runes) > memoSearchTitleLen {
			title = string(runes[:memoSearchTitleLen]) + "…"
		}
		if len(runes) > 3000 {
			plainContent = string(runes[:3000])
		}
		link := pageLink
		if memo.ID != "" {
			link += "#memo-" + url.PathEscape(memo.ID)
		}
		entries = append(entries, searchEntry{
			Type:    searchTypeMemo,
			Title:   title,
			Link:    link,
			Date:    memo.DateFormat,
			Tags:    memo.Tags,
			Content: plainContent,
		})
	}
	return entries
}

// searchBlockTags 块级元素：前后各断开一次，避免相邻段落的文字粘在一起。
// 行内元素（strong、a、code……）不断开，否则中文里加粗或链接的地方会多出空格。
var searchBlockTags = map[string]bool{
	"address": true, "article": true, "aside": true, "blockquote": true, "br": true,
	"dd": true, "details": true, "div": true, "dl": true, "dt": true,
	"figcaption": true, "figure": true, "footer": true, "h1": true, "h2": true,
	"h3": true, "h4": true, "h5": true, "h6": true, "header": true, "hr": true,
	"li": true, "main": true, "nav": true, "ol": true, "p": true, "pre": true,
	"section": true, "summary": true, "table": true, "td": true, "th": true,
	"tr": true, "ul": true,
}

// stripHTMLForSearch 移除 HTML 标签，返回纯文本（用于搜索索引）。
func stripHTMLForSearch(s string) string {
	doc, err := html.Parse(strings.NewReader(s))
	if err != nil {
		return s
	}

	var buf strings.Builder
	var extractText func(*html.Node)
	extractText = func(n *html.Node) {
		if n.Type == html.TextNode {
			buf.WriteString(n.Data)
		}
		block := n.Type == html.ElementNode && searchBlockTags[n.Data]
		if block {
			buf.WriteByte(' ')
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == html.ElementNode && (c.Data == "script" || c.Data == "style") {
				continue
			}
			extractText(c)
		}
		if block {
			buf.WriteByte(' ')
		}
	}
	extractText(doc)

	return strings.Join(strings.Fields(buf.String()), " ")
}
