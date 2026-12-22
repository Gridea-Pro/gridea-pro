package domain

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
	"unicode"
)

const AgentSearchPath = "/.well-known/search"

// NormalizeAgentSearchURL 只公布可直接查询的地址，查询参数由渲染器统一添加。
// 不从该地址下载内容，也不改变站点原有的函数路由或文章链接。
func NormalizeAgentSearchURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	invalid := errors.New("agentSearchUrl must be a full HTTPS endpoint with a path and without credentials, query or fragment")
	if strings.ContainsAny(s, "?#\\<>\"\x60{}") || strings.IndexFunc(s, unicode.IsSpace) >= 0 {
		return "", invalid
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Hostname() == "" || u.Path == "" || strings.HasSuffix(u.Host, ":") {
		return "", invalid
	}
	if port := u.Port(); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return "", invalid
		}
	}
	return u.String(), nil
}

func (s SeoSetting) AgentSearchEndpoint(site string) string {
	if !s.AgentSearchEnabled {
		return ""
	}
	base := s.AgentSearchURL
	if base == "" {
		base = strings.TrimRight(site, "/") + AgentSearchPath
	}
	return base + "?q={query}"
}
