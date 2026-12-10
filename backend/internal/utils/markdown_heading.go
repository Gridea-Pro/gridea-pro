package utils

import (
	"html"
	"strconv"
	"strings"
	"unicode"

	emojiast "github.com/yuin/goldmark-emoji/ast"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// tocMaxLevel 是进入文章目录的最深标题级别。h5/h6 多是细节小节，放进目录只会让目录过长。
const tocMaxLevel = 4

// tocEntriesKey 在一次转换的 parser.Context 里传递收集到的标题，供 ToHTMLUnsafeWithTOC 取出。
var tocEntriesKey = parser.NewContextKey()

type tocEntry struct {
	level int
	id    string
	text  string
}

// headingIDTransformer 为每个标题生成锚点 id，并收集文章目录条目。
//
// 取代 goldmark 自带的 AutoHeadingID：那套规则只保留 ASCII 字母数字，中文标题全变成
// heading、heading-1。这里按 GitHub 的口径生成：保留各语言的文字和数字原文（网址里由
// 浏览器自动编码），英文转小写，空白变连字符，去掉标点；同名标题依次加 -1、-2。
// 不用拼音：多音字会转错，而且又长又难读。
// 锚点取自渲染后的标题文字（而非 Markdown 原文），链接网址、强调符号不会混进 id。
type headingIDTransformer struct{}

func (headingIDTransformer) Transform(doc *ast.Document, reader text.Reader, pc parser.Context) {
	src := reader.Source()
	used := map[string]bool{}
	var entries []tocEntry

	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		h, ok := n.(*ast.Heading)
		if !ok {
			return ast.WalkContinue, nil
		}
		label := strings.TrimSpace(plainText(h, src))
		id := uniqueID(slugifyHeading(label), used)
		h.SetAttributeString("id", []byte(id))
		if h.Level <= tocMaxLevel && label != "" {
			entries = append(entries, tocEntry{level: h.Level, id: id, text: label})
		}
		return ast.WalkSkipChildren, nil
	})
	pc.Set(tocEntriesKey, entries)
}

// plainText 取节点渲染后的纯文字：跳过原始 HTML 与脚注引用，行内公式取公式原文，表情取字符。
func plainText(n ast.Node, src []byte) string {
	var b strings.Builder
	var walk func(ast.Node)
	walk = func(n ast.Node) {
		for c := n.FirstChild(); c != nil; c = c.NextSibling() {
			switch v := c.(type) {
			case *ast.Text:
				b.Write(v.Segment.Value(src))
				if v.SoftLineBreak() || v.HardLineBreak() {
					b.WriteByte(' ')
				}
			case *ast.String:
				if v.IsCode() {
					// 排版替换产出的是 HTML 实体（如 &ldquo;），还原成字符
					b.WriteString(html.UnescapeString(string(v.Value)))
				} else {
					b.Write(v.Value)
				}
			case *ast.RawHTML:
			case *emojiast.Emoji:
				if v.Value != nil {
					b.WriteString(string(v.Value.Unicode))
				}
			case *inlineMath:
				b.Write(v.Equation)
			default:
				walk(c)
			}
		}
	}
	walk(n)
	// 源文本里的反斜杠转义与实体引用在渲染时才解析，这里同样解析，和页面显示一致
	return string(util.ResolveNumericReferences(util.ResolveEntityNames(util.UnescapePunctuations([]byte(b.String())))))
}

// slugifyHeading 把标题文字转成锚点 id；结果为空时用 heading。
// 在 GitHub 口径上多做一步：连续的连字符合并、首尾的去掉，
// 免得「🎉 发布」「引号 & 标点」这类标题得到 -发布、引号--标点。
func slugifyHeading(s string) string {
	var b strings.Builder
	pendingHyphen := false
	for _, r := range strings.ToLower(s) {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r), unicode.IsMark(r), r == '_':
			if pendingHyphen && b.Len() > 0 {
				b.WriteByte('-')
			}
			pendingHyphen = false
			b.WriteRune(r)
		case unicode.IsSpace(r), r == '-':
			pendingHyphen = true
		}
	}
	if b.Len() == 0 {
		return "heading"
	}
	return b.String()
}

// uniqueID 在同一篇文章内去重：已用过就依次尝试 base-1、base-2……
// 逐个探测而不是只计数，避免和本身就叫「xxx-1」的标题撞名。
func uniqueID(base string, used map[string]bool) string {
	id := base
	for i := 1; used[id]; i++ {
		id = base + "-" + strconv.Itoa(i)
	}
	used[id] = true
	return id
}

// renderTOC 把标题条目渲染成嵌套列表。
//
// 结构和类名沿用 Gridea 原版（markdown-it-toc-and-anchor）的 ul.markdownIt-TOC，
// 内置与第三方老主题的目录样式和滚动高亮脚本都依赖它。
// 层级按相对深度嵌套：文章从 h2 起笔时 h2 就是第一层；跳级（h2 直接到 h4）只下沉一层。
func renderTOC(entries []tocEntry) string {
	if len(entries) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<ul class="markdownIt-TOC">`)
	var stack []int // 当前每层打开的列表对应的标题级别
	stack = append(stack, entries[0].level)
	for i, e := range entries {
		if i > 0 {
			top := stack[len(stack)-1]
			switch {
			case e.level > top:
				b.WriteString("<ul>")
				stack = append(stack, e.level)
			default:
				b.WriteString("</li>")
				for len(stack) > 1 && e.level < stack[len(stack)-1] && e.level <= stack[len(stack)-2] {
					b.WriteString("</ul></li>")
					stack = stack[:len(stack)-1]
				}
				// 回退到比当前层更浅、但比上层更深的级别时，就地沿用当前层
			}
		}
		b.WriteString(`<li><a href="#`)
		b.WriteString(html.EscapeString(e.id))
		b.WriteString(`">`)
		b.WriteString(html.EscapeString(e.text))
		b.WriteString("</a>")
	}
	b.WriteString("</li>")
	for len(stack) > 1 {
		b.WriteString("</ul></li>")
		stack = stack[:len(stack)-1]
	}
	b.WriteString("</ul>")
	return b.String()
}
