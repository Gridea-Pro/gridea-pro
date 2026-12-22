package domain

import "testing"

func TestPublicSearchAddress(t *testing.T) {
	for _, bad := range []string{"http://example.org/find", "/find", "https://", "https://example.org", "https://example.org/a b", "https://user:pass@host/search", "https://x:99999/search", "https://x/search?q={query}", "https://x/a#", "https://x/%zz", "https://x/\nfoo", "https://x/\\foo"} {
		if _, err := NormalizeAgentSearchURL(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	for _, s := range []string{"", "https://example.org/.well-known/search", "https://example.org:8443/v2/find/"} {
		got, err := NormalizeAgentSearchURL(" " + s + " ")
		if err != nil || got != s {
			t.Error(s, got, err)
		}
	}
	cfg := SeoSetting{AgentSearchURL: "https://example.org/find"}
	if cfg.AgentSearchEndpoint("https://blog.example.org") != "" {
		t.Fatal("disabled")
	}
	cfg.AgentSearchEnabled = true
	cfg.AgentSearchURL = ""
	if cfg.AgentSearchEndpoint("https://example.org/site/") != "https://example.org/site/.well-known/search?q={query}" {
		t.Fatal("default")
	}
}
