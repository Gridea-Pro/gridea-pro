package comment

import (
	"strings"
	"testing"
)

func TestMarkdownToHTML(t *testing.T) {
	cases := []struct {
		name    string
		in      string
		want    []string
		notWant []string
	}{
		{
			name: "常用语法",
			in:   "**粗体** 和 `代码`\n\n> 引用\n\n- 列表项",
			want: []string{"<strong>粗体</strong>", "<code>代码</code>", "<blockquote>", "<li>列表项</li>"},
		},
		{
			name: "单个换行保留为换行",
			in:   "第一行\n第二行",
			want: []string{"第一行<br>", "第二行"},
		},
		{
			name: "链接与自动链接",
			in:   "[博客](https://are.ink) https://gridea.pro",
			want: []string{`<a href="https://are.ink">博客</a>`, `<a href="https://gridea.pro">`},
		},
		{
			name: "紧挨中文标点的粗体",
			in:   "**一家之言。**很有道理",
			want: []string{"<strong>一家之言。</strong>很有道理"},
		},
		{
			name:    "原始 HTML 与危险链接不输出",
			in:      "<script>alert(1)</script>\n\n[点我](javascript:alert(1))",
			notWant: []string{"<script>", "javascript:"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := markdownToHTML(c.in)
			if err != nil {
				t.Fatalf("markdownToHTML: %v", err)
			}
			for _, w := range c.want {
				if !strings.Contains(got, w) {
					t.Errorf("输出缺少 %q\n实际：%s", w, got)
				}
			}
			for _, w := range c.notWant {
				if strings.Contains(got, w) {
					t.Errorf("输出不应包含 %q\n实际：%s", w, got)
				}
			}
		})
	}
}
