package utils

import (
	"strings"
	"testing"
)

// TestCJKFriendlyEmphasis 紧挨中文标点的强调 / 删除线按强调渲染（CommonMark 原规则会留下字面星号），
// 拉丁文仍按 CommonMark；与编辑器（marked-cjk-friendly）、预览（markdown-it-cjk-friendly）同一套规则。
func TestCJKFriendlyEmphasis(t *testing.T) {
	cases := []struct{ in, want string }{
		{"他说**一家之言。**很有道理", "他说<strong>一家之言。</strong>很有道理"},
		{"这是**“引用”**吧", "<strong>"},
		{"*斜体。*后", "<em>斜体。</em>后"},
		{"~~删掉。~~后面", "<del>删掉。</del>后面"},
		{"H~2~O 与 ~~删除~~", "H<sub>2</sub>O 与 <del>删除</del>"},
		{"（**括号**）里", "（<strong>括号</strong>）里"},
		{"a **b.**c", "a **b.**c"},
	}
	for _, c := range cases {
		for name, out := range map[string]string{"safe": ToHTML(c.in), "unsafe": ToHTMLUnsafe(c.in)} {
			if !strings.Contains(out, c.want) {
				t.Errorf("%s %q => %s，期望包含 %s", name, c.in, out, c.want)
			}
		}
	}
}
