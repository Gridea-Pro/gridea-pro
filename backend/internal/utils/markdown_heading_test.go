package utils

import (
	"regexp"
	"strings"
	"testing"
)

var headingIDRe = regexp.MustCompile(`<h[1-6] id="([^"]*)"`)

func headingIDs(md string) []string {
	html, _ := ToHTMLUnsafeWithTOC(md)
	var ids []string
	for _, m := range headingIDRe.FindAllStringSubmatch(html, -1) {
		ids = append(ids, m[1])
	}
	return ids
}

func TestHeadingIDs(t *testing.T) {
	cases := []struct {
		name string
		md   string
		want []string
	}{
		{"纯中文", "## 核心结论", []string{"核心结论"}},
		{"中英混排转小写", "## Hello World 你好", []string{"hello-world-你好"}},
		{"去标点并合并连字符", "## \"引号\" & 标点！？", []string{"引号-标点"}},
		{"行内格式与链接只取显示文字", "### 带 `code` 和 [链接](http://x.com/a) 的 **标题**", []string{"带-code-和-链接-的-标题"}},
		{"转义符按显示文字", `## 1.2 版本 \*注意\*`, []string{"12-版本-注意"}},
		{"表情开头不留连字符", "## :tada: 发布", []string{"发布"}},
		{"重名依次编号", "## 小结\n\n## 小结\n\n## 小结", []string{"小结", "小结-1", "小结-2"}},
		{"编号不与现有标题撞名", "## a-1\n\n## a\n\n## a", []string{"a-1", "a", "a-2"}},
		{"纯符号标题", "## !!!\n\n## ???", []string{"heading", "heading-1"}},
		{"其他语言文字保留", "## Ünïcödé Ελληνικά", []string{"ünïcödé-ελληνικά"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := headingIDs(c.md)
			if strings.Join(got, "|") != strings.Join(c.want, "|") {
				t.Fatalf("锚点应为 %q，实际 %q", c.want, got)
			}
		})
	}
}

// 每篇文章的去重各自独立，不受之前转换过的文章影响。
func TestHeadingIDs_IndependentPerDocument(t *testing.T) {
	for i := 0; i < 2; i++ {
		if got := headingIDs("## 小结"); len(got) != 1 || got[0] != "小结" {
			t.Fatalf("第 %d 次转换应为 小结，实际 %q", i+1, got)
		}
	}
	// ToHTML（摘要、闪念用）同样生成可读锚点
	if html := ToHTML("## 小结"); !strings.Contains(html, `id="小结"`) {
		t.Fatalf("ToHTML 应生成中文锚点：%s", html)
	}
}

func TestTOC(t *testing.T) {
	md := "## 一\n\n### 一.1\n\n#### 一.1.1\n\n##### 太深不进目录\n\n## 二\n\n#### 跳级\n\n## 三 & <b>"
	_, toc := ToHTMLUnsafeWithTOC(md)
	want := `<ul class="markdownIt-TOC">` +
		`<li><a href="#一">一</a><ul>` +
		`<li><a href="#一1">一.1</a><ul>` +
		`<li><a href="#一11">一.1.1</a></li>` +
		`</ul></li></ul></li>` +
		`<li><a href="#二">二</a><ul>` +
		`<li><a href="#跳级">跳级</a></li>` +
		`</ul></li>` +
		`<li><a href="#三">三 &amp;</a></li>` +
		`</ul>`
	if toc != want {
		t.Fatalf("目录结构不符\n得到：%s\n期望：%s", toc, want)
	}
}

// 目录链接和正文锚点必须一一对应，否则点击目录跳不过去。
func TestTOC_LinksMatchHeadingIDs(t *testing.T) {
	md := "## 小结\n\n## Hello World\n\n## 小结\n\n### `go test` 用法"
	html, toc := ToHTMLUnsafeWithTOC(md)
	hrefs := regexp.MustCompile(`href="#([^"]*)"`).FindAllStringSubmatch(toc, -1)
	ids := headingIDRe.FindAllStringSubmatch(html, -1)
	if len(hrefs) != len(ids) {
		t.Fatalf("目录 %d 项，标题 %d 个", len(hrefs), len(ids))
	}
	for i := range ids {
		if hrefs[i][1] != ids[i][1] {
			t.Fatalf("第 %d 项目录链接 %q 与标题锚点 %q 不一致", i+1, hrefs[i][1], ids[i][1])
		}
	}
}

func TestTOC_EmptyWithoutHeadings(t *testing.T) {
	if _, toc := ToHTMLUnsafeWithTOC("只有正文，没有标题。"); toc != "" {
		t.Fatalf("没有标题时目录应为空，实际 %q", toc)
	}
	if _, toc := ToHTMLUnsafeWithTOC(""); toc != "" {
		t.Fatalf("空文章目录应为空，实际 %q", toc)
	}
}
