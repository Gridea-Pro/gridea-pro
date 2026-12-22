package mcp

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpdateThemeCustomConfig(t *testing.T) {
	services, dir := newTestServices(t)
	handler := updateThemeCustomConfigHandler(services.Theme)
	theme := filepath.Join(dir, "themes", "demo", "config.json")
	settings := filepath.Join(dir, "config", "theme_setting.json")
	if err := os.MkdirAll(filepath.Dir(theme), 0755); err != nil {
		t.Fatal(err)
	}
	write := func(path, s string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(s), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write(theme, `{"name":"Demo","customConfig":[
 {"name":"enabled","type":"toggle"},{"name":"lead","type":"input","card":"post"},
 {"name":"slides","type":"array","value":[{"copy":"hello"},{"copy":"world"}],"arrayItems":[
 {"name":"copy","type":"textarea"},{"name":"target","type":"input","card":"post"},
 {"name":"cover","type":"image"},{"name":"show","type":"switch"},
 {"name":"style","type":"radio","options":[{"value":0},{"value":false}]}]}]}`)
	original := `{"sharedConfig":{"themeName":"demo"},"themeCustomConfigs":{"demo":{"enabled":true,"legacy":"keep"}}}`
	write(settings, original)
	reject := func(raw, want string, confirm any) {
		t.Helper()
		msg, failed := call(t, handler, map[string]any{"configJson": raw, "confirmArrayShrink": confirm})
		if !failed || !strings.Contains(msg, want) {
			t.Errorf("%s: expected error containing %q, got %s", raw, want, msg)
		}
		if got, err := os.ReadFile(settings); err != nil || !bytes.Equal(got, []byte(original)) {
			t.Fatal("failed patch changed file")
		}
	}
	reject("null", "object", false)
	reject(`{"missing":0}`, "missing", false)
	reject(`{"enabled":"false"}`, "enabled", false)
	reject(`{"lead":"a title"}`, "lead", false)
	reject(`{"slides":{}}`, "array", false)
	reject(`{"slides":[null]}`, "slides[0]", true)
	reject(`{"enabled":false,"slides":[{},{"bad":"x"}]}`, "slides[1].bad", true)
	reject(`{"slides":[{"target":123}]}`, "slides[0].target", true)
	reject(`{"slides":[{"target":"javascript:alert(1)"}]}`, "slides[0].target", true)
	reject(`{"slides":[{"style":true}]}`, "slides[0].style", true)
	reject(`{"slides":[{"cover":[]}]}`, "slides[0].cover", true)
	reject(`{"slides":[{"show":0}]}`, "slides[0].show", true)
	reject(`{"slides":[]}`, "confirmArrayShrink", "true")
	reject(`{"slides":[{"copy":"one"}]}`, "from 2 to 1", false)
	accept := func(raw string, confirm bool) {
		t.Helper()
		if msg, failed := call(t, handler, map[string]any{"configJson": raw, "confirmArrayShrink": confirm}); failed {
			t.Fatal(msg)
		}
		b, err := os.ReadFile(settings)
		if err != nil {
			t.Fatal(err)
		}
		original = string(b)
	}
	accept(`{"slides":[{"copy":"a","target":"/first/","style":0,"show":false},{"target":"https://example.org/blog/","style":false},{"target":"","style":"0"}]}`, false)
	reject(`{"slides":[]}`, "from 3 to 0", false)
	accept(`{"slides":[]}`, true)
	cfg, err := services.Theme.LoadThemeConfig(context.Background())
	if err != nil || cfg.CustomConfig["enabled"] != true || cfg.CustomConfig["legacy"] != "keep" || len(cfg.CustomConfig["slides"].([]any)) != 0 {
		t.Fatal("unexpected settings", cfg.CustomConfig, err)
	}
	write(theme, `{"customConfig":[{"name":"slides","type":"array","arrayItems":[{"name":"x"},{"name":"x"}]}]}`)
	reject(`{"slides":[]}`, "duplicate", true)
	write(theme, "{}")
	reject(`{"enabled":false}`, "schema", false)
}

func TestArticleLink(t *testing.T) {
	for _, s := range []string{"", "/post/中文/", "http://example.org/post?a=b#c", "https://example.org:8080/story"} {
		if !validArticleLink(s) {
			t.Errorf("rejected %q", s)
		}
	}
	for _, s := range []string{"//other.example/", "/\\other.example", "post name", "https://", "https:///host", "https://user@host", "https://example.org/%xx", "data:text/plain,hi"} {
		if validArticleLink(s) {
			t.Errorf("accepted %q", s)
		}
	}
}
