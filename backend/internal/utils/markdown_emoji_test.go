package utils

import (
	"strings"
	"testing"
)

func TestEmojiShortcode(t *testing.T) {
	cases := []struct {
		name    string
		in      string
		want    []string
		notWant []string
	}{
		{"旧文章短码渲染为表情", "握手 :handshake: 好", []string{"握手 🤝 好"}, []string{":handshake:"}},
		{"原生 Unicode 表情原样保留", "加油 🚀 ❤️", []string{"🚀", "❤️"}, nil},
		{"未知短码与时间不误判", "会议 8:30:00 开始 :not_an_emoji:", []string{"8:30:00", ":not_an_emoji:"}, nil},
		{"行内代码不转换", "写 `:smile:` 即可", []string{"<code>:smile:</code>"}, []string{"😄"}},
		{"代码块不转换", "```\n:smile:\n```", []string{":smile:"}, []string{"😄"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			for engine, out := range map[string]string{"safe": ToHTML(c.in), "unsafe": ToHTMLUnsafe(c.in)} {
				for _, w := range c.want {
					if !strings.Contains(out, w) {
						t.Errorf("[%s] 缺少 %q\n输出：%s", engine, w, out)
					}
				}
				for _, w := range c.notWant {
					if strings.Contains(out, w) {
						t.Errorf("[%s] 不应包含 %q\n输出：%s", engine, w, out)
					}
				}
			}
		})
	}
}
