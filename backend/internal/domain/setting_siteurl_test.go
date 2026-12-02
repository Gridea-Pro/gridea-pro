package domain

import "testing"

func TestSiteURL(t *testing.T) {
	gh := func(cfg map[string]any) *Setting {
		return &Setting{Platform: "github", PlatformConfigs: map[string]map[string]any{"github": cfg}}
	}
	cases := []struct {
		name        string
		themeDomain string
		setting     *Setting
		want        string
	}{
		{"主题域名优先", "https://a.com", gh(map[string]any{"cname": "b.com"}), "https://a.com"},
		{"CNAME 优先于平台域名并补协议", "", gh(map[string]any{"cname": "are.ink", "domain": "https://x.github.io"}), "https://are.ink"},
		{"无 CNAME 用平台域名", "", gh(map[string]any{"domain": "https://x.github.io"}), "https://x.github.io"},
		{"平台域名缺协议补 https", "", gh(map[string]any{"domain": "x.netlify.app"}), "https://x.netlify.app"},
		{"都没有", "", gh(map[string]any{}), ""},
		{"没有发布设置", "", nil, ""},
	}
	for _, c := range cases {
		if got := SiteURL(c.themeDomain, c.setting); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
