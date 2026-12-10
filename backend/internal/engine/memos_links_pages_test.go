package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gridea-pro/backend/internal/template"
)

func memosLinksTestData(themeName string, menus []template.MenuView) *template.TemplateData {
	return &template.TemplateData{
		ThemeConfig: template.ThemeConfigView{
			SiteName:  "Test Site",
			ThemeName: themeName,
			Domain:    "https://blog.example.com",
		},
		Site: template.SiteView{
			CustomConfig: map[string]interface{}{
				"links": []map[string]interface{}{
					{"siteName": "朋友的博客", "siteLink": "https://friend.example.com", "description": "一句介绍", "avatar": ""},
				},
			},
			Utils: template.NewSiteUtils(),
		},
		Menus: menus,
		Memos: []template.MemoView{
			{ID: "m1", Content: "<p>一条闪念内容</p>", Tags: []string{"随想"}, CreatedAtISO: "2026-12-01", DateFormat: "2026-12-01"},
		},
	}
}

// 随包分发的主题都要自带闪念页和友链页：默认菜单里就有这两个入口。
var builtinThemesWithMemosLinks = []string{
	"simple", "notes", "fly", "inotes",
	"amore", "amore-jinja2", "flavor-theme", "letters-theme",
}

func TestBuiltinThemesRenderMemosAndLinks(t *testing.T) {
	for _, themeName := range builtinThemesWithMemosLinks {
		t.Run(themeName, func(t *testing.T) {
			appDir := stageTheme(t, themeName)
			buildDir := filepath.Join(appDir, DirOutput)
			r := newRealPageRenderer(t, appDir, themeName, buildDir)
			data := memosLinksTestData(themeName, nil)

			if err := r.RenderMemos(context.Background(), buildDir, data); err != nil {
				t.Fatalf("RenderMemos 失败: %v", err)
			}
			memos, err := os.ReadFile(filepath.Join(buildDir, DefaultMemosPath, FileIndexHTML))
			if err != nil {
				t.Fatalf("闪念页未生成: %v", err)
			}
			if !strings.Contains(string(memos), "一条闪念内容") {
				t.Errorf("闪念页没有输出闪念内容，产物:\n%s", truncate(string(memos)))
			}

			if err := r.RenderFriends(context.Background(), buildDir, data); err != nil {
				t.Fatalf("RenderFriends 失败: %v", err)
			}
			links, err := os.ReadFile(filepath.Join(buildDir, DefaultLinksPath, FileIndexHTML))
			if err != nil {
				t.Fatalf("友链页未生成: %v", err)
			}
			if !strings.Contains(string(links), "朋友的博客") || !strings.Contains(string(links), "https://friend.example.com") {
				t.Errorf("友链页没有输出友链，产物:\n%s", truncate(string(links)))
			}

			if w := r.TakeWarnings(); len(w) > 0 {
				t.Errorf("内置主题渲染闪念/友链不应产生警告: %v", w)
			}
		})
	}
}

// 主题缺页面模板时：菜单指向这个页面才警告（否则访客点进去是 404），菜单没有它就保持安静。
func TestMissingPageTemplateWarnsOnlyWhenMenuLinksToIt(t *testing.T) {
	appDir := stageTheme(t, "fly")
	for _, f := range []string{"memos.ejs", "links.ejs"} {
		if err := os.Remove(filepath.Join(appDir, DirThemes, "fly", DirTemplates, f)); err != nil {
			t.Fatal(err)
		}
	}
	buildDir := filepath.Join(appDir, DirOutput)
	r := newRealPageRenderer(t, appDir, "fly", buildDir)

	render := func(menus []template.MenuView) []string {
		data := memosLinksTestData("fly", menus)
		if err := r.RenderMemos(context.Background(), buildDir, data); err != nil {
			t.Fatal(err)
		}
		if err := r.RenderFriends(context.Background(), buildDir, data); err != nil {
			t.Fatal(err)
		}
		return r.TakeWarnings()
	}

	if w := render([]template.MenuView{{Name: "首页", Link: "/"}}); len(w) != 0 {
		t.Fatalf("菜单没指向缺失的页面时不应警告，实际 %v", w)
	}

	w := render([]template.MenuView{
		{Name: "闪念", Link: "/memos"},
		{Name: "更多", Link: "/", Children: []template.MenuView{{Name: "朋友们", Link: "/links/"}}},
	})
	if len(w) != 2 || !strings.Contains(w[0], "「闪念」") || !strings.Contains(w[1], "「朋友们」") {
		t.Fatalf("应分别警告闪念和友链（含子菜单），实际 %v", w)
	}
	if _, err := os.Stat(filepath.Join(buildDir, DefaultMemosPath)); !os.IsNotExist(err) {
		t.Errorf("缺模板时不应产出闪念页目录，err=%v", err)
	}
}

func TestMenuEntryFor(t *testing.T) {
	const domain = "https://blog.example.com"
	cases := []struct {
		link string
		want bool
	}{
		{"/memos", true},
		{"/memos/", true},
		{"memos/", true},
		{"/memos/#top", true},
		{"https://blog.example.com/memos/", true},
		{"https://other.example.com/memos/", false},
		{"/memos/2026/", false},
		{"/post/memos", false},
		{"", false},
	}
	for _, c := range cases {
		got := menuEntryFor([]template.MenuView{{Name: "M", Link: c.link}}, domain, "memos") != ""
		if got != c.want {
			t.Errorf("链接 %q：应为 %v，实际 %v", c.link, c.want, got)
		}
	}
}
