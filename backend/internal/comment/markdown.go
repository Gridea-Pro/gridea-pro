package comment

import (
	"bytes"
	cjkfriendly "github.com/tats-u/goldmark-cjk-friendly/v2"

	"github.com/yuin/goldmark"
	emoji "github.com/yuin/goldmark-emoji"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/renderer/html"
)

// replyMarkdown 把站长在客户端写的 Markdown 回复转成 HTML，供「存 HTML」的平台使用。
//
// Twikoo、Valine 的网页端在提交前就把 Markdown 渲染成 HTML，服务端原样存、页面原样显示；
// 直接提交 Markdown 原文，博客上会露出 ** / > 等符号。Waline 存 Markdown 原文、读取时由服务端渲染，
// GitHub 原生 Markdown，这两个平台不经过这里。
//
// 不开 WithUnsafe：源码里的原始 HTML 会被省略、javascript: 等危险链接不输出 href。
var replyMarkdown = goldmark.New(
	goldmark.WithExtensions(extension.GFM, cjkfriendly.CJKFriendlyEmphasisAndStrikethrough, emoji.New(emoji.WithRenderingMethod(emoji.Unicode))),
	goldmark.WithRendererOptions(html.WithHardWraps()),
)

func markdownToHTML(src string) (string, error) {
	var buf bytes.Buffer
	if err := replyMarkdown.Convert([]byte(src), &buf); err != nil {
		return "", err
	}
	return buf.String(), nil
}
