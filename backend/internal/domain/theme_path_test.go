package domain

import (
	"encoding/json"
	"testing"
)

// 文章 / 标签网址前缀：缺这一项补默认值，显式空串是「精简」，必须原样保留。
func TestThemeConfigUnmarshal_PathModes(t *testing.T) {
	cases := []struct {
		name, js          string
		wantPost, wantTag string
	}{
		{"老配置缺这一项", `{"themeName":"notes"}`, "post", "tag"},
		{"默认模式", `{"postPath":"post","tagPath":"tag"}`, "post", "tag"},
		{"精简模式", `{"postPath":"","tagPath":""}`, "", ""},
		{"只有文章精简", `{"postPath":""}`, "", "tag"},
		{"路径穿越回退默认", `{"postPath":"../x","tagPath":"a/b"}`, "post", "tag"},
	}
	for _, c := range cases {
		var cfg ThemeConfig
		if err := json.Unmarshal([]byte(c.js), &cfg); err != nil {
			t.Fatal(err)
		}
		if cfg.PostPath != c.wantPost || cfg.TagPath != c.wantTag {
			t.Errorf("%s：应为 post=%q tag=%q，实际 post=%q tag=%q", c.name, c.wantPost, c.wantTag, cfg.PostPath, cfg.TagPath)
		}
	}

	// 保存再读回，精简模式不能丢
	out, _ := json.Marshal(ThemeConfig{PostPath: "", TagPath: ""})
	var back ThemeConfig
	_ = json.Unmarshal(out, &back)
	if back.PostPath != "" || back.TagPath != "" {
		t.Fatalf("精简模式保存后读回应仍为空，实际 post=%q tag=%q", back.PostPath, back.TagPath)
	}
}
