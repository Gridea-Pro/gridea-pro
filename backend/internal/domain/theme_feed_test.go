package domain

import (
	"encoding/json"
	"testing"
)

// feedEnabled：老配置/出厂配置缺这一项时默认开（生成 feed.xml），
// 显式 false 必须原样保留（themes#28）。
func TestThemeConfigUnmarshal_FeedEnabled(t *testing.T) {
	cases := []struct {
		name, js string
		want     bool
	}{
		{"老配置缺这一项", `{"themeName":"flavor"}`, true},
		{"显式开启", `{"feedEnabled":true}`, true},
		{"显式关闭", `{"feedEnabled":false}`, false},
	}
	for _, c := range cases {
		var cfg ThemeConfig
		if err := json.Unmarshal([]byte(c.js), &cfg); err != nil {
			t.Fatal(err)
		}
		if cfg.FeedEnabled != c.want {
			t.Errorf("%s：应为 feedEnabled=%v，实际 %v", c.name, c.want, cfg.FeedEnabled)
		}
	}
}
