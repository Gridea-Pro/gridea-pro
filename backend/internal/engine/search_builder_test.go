package engine

import (
	"context"
	"encoding/json"
	htmltpl "html/template"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gridea-pro/backend/internal/template"
)

func renderSearchEntries(t *testing.T, data *template.TemplateData, includeMemos bool) []searchEntry {
	t.Helper()
	buildDir := t.TempDir()
	b := NewSearchIndexBuilder()
	b.SetManifest(NewRenderManifest(buildDir))
	if err := b.RenderSearchJSON(buildDir, data, includeMemos); err != nil {
		t.Fatalf("RenderSearchJSON: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(buildDir, "api", "search.json"))
	if err != nil {
		t.Fatalf("读取 search.json: %v", err)
	}
	var entries []searchEntry
	if err := json.Unmarshal(raw, &entries); err != nil {
		t.Fatalf("解析 search.json: %v", err)
	}
	return entries
}

func searchTestData() *template.TemplateData {
	return &template.TemplateData{
		ThemeConfig: template.ThemeConfigView{MemosPath: "notes"},
		Posts: []template.PostView{
			{Title: "第一篇", Link: "/post/first/", Content: "<p>正文</p>"},
			{Title: "隐藏页", Link: "/post/hidden/", Content: "<p>x</p>", HideInList: true},
		},
		Memos: []template.MemoView{
			{ID: "aB3x9z", Content: htmltpl.HTML("<p>" + strings.Repeat("闪", 40) + "</p>"), Tags: []string{"随想"}, DateFormat: "2026-12-01"},
			{ID: "empty", Content: "<p> </p>"},
		},
	}
}

func TestRenderSearchJSONIncludesMemos(t *testing.T) {
	entries := renderSearchEntries(t, searchTestData(), true)
	if len(entries) != 2 {
		t.Fatalf("期望 1 篇文章 + 1 条闪念（隐藏文章和空闪念不收录），实际 %d 条: %+v", len(entries), entries)
	}

	post := entries[0]
	if post.Type != searchTypePost || post.Link != "/post/first/" {
		t.Errorf("文章条目不对: %+v", post)
	}

	memo := entries[1]
	if memo.Type != searchTypeMemo {
		t.Errorf("闪念条目 type = %q, 期望 %q", memo.Type, searchTypeMemo)
	}
	if memo.Link != "/notes/#memo-aB3x9z" {
		t.Errorf("闪念链接 = %q, 期望 /notes/#memo-aB3x9z", memo.Link)
	}
	if want := strings.Repeat("闪", memoSearchTitleLen) + "…"; memo.Title != want {
		t.Errorf("闪念标题 = %q, 期望截取前 %d 字", memo.Title, memoSearchTitleLen)
	}
	if memo.Content != strings.Repeat("闪", 40) {
		t.Errorf("闪念正文 = %q", memo.Content)
	}
	if len(memo.Tags) != 1 || memo.Tags[0] != "随想" || memo.Date != "2026-12-01" {
		t.Errorf("闪念标签或日期不对: %+v", memo)
	}
}

func TestRenderSearchJSONDefaultMemosPath(t *testing.T) {
	data := searchTestData()
	data.ThemeConfig.MemosPath = ""
	entries := renderSearchEntries(t, data, true)
	if got := entries[len(entries)-1].Link; got != "/"+DefaultMemosPath+"/#memo-aB3x9z" {
		t.Errorf("未配置闪念路径时链接 = %q", got)
	}
}

func TestRenderSearchJSONSkipsMemosWithoutTemplate(t *testing.T) {
	entries := renderSearchEntries(t, searchTestData(), false)
	for _, e := range entries {
		if e.Type == searchTypeMemo {
			t.Fatalf("主题没有闪念页时不应收录闪念: %+v", e)
		}
	}
	if len(entries) != 1 {
		t.Errorf("期望只有 1 篇文章，实际 %d 条", len(entries))
	}
}

func TestStripHTMLForSearchInlineAndBlock(t *testing.T) {
	cases := map[string]string{
		"<p>今天<strong>很</strong>开心，读了<a href=\"/x\">一本书</a></p>":   "今天很开心，读了一本书",
		"<p>第一段</p><p>第二段</p>":                                     "第一段 第二段",
		"<ul><li>甲</li><li>乙</li></ul>":                            "甲 乙",
		"<p>换行<br>之后</p>":                                          "换行 之后",
		"<p>保留<code>代码</code>与<em>强调</em></p><script>x()</script>": "保留代码与强调",
	}
	for in, want := range cases {
		if got := stripHTMLForSearch(in); got != want {
			t.Errorf("stripHTMLForSearch(%q) = %q, 期望 %q", in, got, want)
		}
	}
}

func TestRenderMemosPageReportsWhetherWritten(t *testing.T) {
	const theme = "flavor-theme"
	data := memosLinksTestData(theme, nil)

	appDir := stageTheme(t, theme)
	buildDir := t.TempDir()
	written, err := newRealPageRenderer(t, appDir, theme, buildDir).RenderMemosPage(context.Background(), buildDir, data)
	if err != nil || !written {
		t.Fatalf("正常主题应写出闪念页: written=%v err=%v", written, err)
	}

	// 闪念模板渲染失败：只记警告，不写页面，并告知调用方，search.json 才不会收录闪念
	brokenDir := stageTheme(t, theme)
	if err := os.WriteFile(filepath.Join(brokenDir, DirThemes, theme, DirTemplates, "memos.html"), []byte(`{% if %}`), 0644); err != nil {
		t.Fatal(err)
	}
	brokenBuild := t.TempDir()
	r := newRealPageRenderer(t, brokenDir, theme, brokenBuild)
	written, err = r.RenderMemosPage(context.Background(), brokenBuild, data)
	if err != nil || written {
		t.Fatalf("模板出错时应返回 written=false, err=nil，实际 written=%v err=%v", written, err)
	}
	if _, statErr := os.Stat(filepath.Join(brokenBuild, DefaultMemosPath, FileIndexHTML)); !os.IsNotExist(statErr) {
		t.Errorf("模板出错时不应写出闪念页")
	}
	if len(r.TakeWarnings()) == 0 {
		t.Errorf("模板出错时应记录渲染警告")
	}
}
