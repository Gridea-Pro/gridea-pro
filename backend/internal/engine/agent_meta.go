package engine

import (
	"strings"

	"golang.org/x/net/html"
)

// 仅处理 head 中的真实 meta，避免误改文章示例、脚本或注释。
// 旧主题自带的声明默认保留；显式设置公开地址时覆盖该标签并去重。
func agentMeta(head, endpoint string) (string, bool) {
	if !strings.Contains(strings.ToLower(head), "agent:endpoint") {
		return head, false
	}
	z := html.NewTokenizer(strings.NewReader(head))
	var out strings.Builder
	offset, last := 0, 0
	found := false
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			break
		}
		start := offset
		offset += len(z.Raw())
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		tag, _ := z.TagName()
		if string(tag) != "meta" {
			continue
		}
		for {
			key, val, more := z.TagAttr()
			if string(key) == "name" && strings.EqualFold(string(val), "agent:endpoint") {
				if endpoint == "" {
					return head, true
				}
				out.WriteString(head[last:start])
				if !found {
					out.WriteString(`<meta name="agent:endpoint" content="` + escapeAttr(endpoint) + `">`)
				}
				found = true
				last = offset
				break
			}
			if !more {
				break
			}
		}
	}
	if !found {
		return head, false
	}
	out.WriteString(head[last:])
	return out.String(), true
}
