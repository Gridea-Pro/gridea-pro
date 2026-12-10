package engine

import (
	"context"
	"testing"
	"time"

	"gridea-pro/backend/internal/template"
)

// recordingRenderer 记录每次渲染收到的数据，不产出真实 HTML。
type recordingRenderer struct {
	calls map[string][]template.TemplateData
}

func (r *recordingRenderer) Render(name string, data *template.TemplateData) (string, error) {
	r.calls[name] = append(r.calls[name], *data)
	return "<html></html>", nil
}
func (r *recordingRenderer) GetEngineType() string { return "jinja2" }
func (r *recordingRenderer) ClearCache()           {}

func orderTestPosts() []template.PostView {
	day := func(y, m, d int) time.Time { return time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC) }
	// 与文章仓库的顺序一致：置顶在前，其余按时间倒序
	return []template.PostView{
		{Title: "置顶旧文", Date: day(2021, 3, 1), IsTop: true, Published: true},
		{Title: "新文", Date: day(2024, 5, 1), Published: true},
		{Title: "中文", Date: day(2023, 1, 1), Published: true},
		{Title: "旧文", Date: day(2020, 7, 1), Published: true},
	}
}

func titles(posts []template.PostView) []string {
	out := make([]string, len(posts))
	for i, p := range posts {
		out[i] = p.Title
	}
	return out
}

func newRecordingPageRenderer(t *testing.T) (*PageRenderer, *recordingRenderer, string) {
	t.Helper()
	buildDir := t.TempDir()
	rec := &recordingRenderer{calls: map[string][]template.TemplateData{}}
	r := NewPageRenderer(t.TempDir(), nil)
	r.SetRenderer(rec)
	r.SetManifest(NewRenderManifest(buildDir))
	return r, rec, buildDir
}

// 归档页是时间线：置顶文章不能排到最前，分页列表与年份分组都按时间倒序。
func TestRenderArchives_IgnoresPinnedOrder(t *testing.T) {
	r, rec, buildDir := newRecordingPageRenderer(t)
	data := &template.TemplateData{Posts: orderTestPosts()}
	data.ThemeConfig.ArchivesPageSize = 3

	if err := r.RenderArchives(context.Background(), buildDir, data); err != nil {
		t.Fatal(err)
	}
	pages := rec.calls["archives"]
	if len(pages) != 2 {
		t.Fatalf("应渲染 2 页，实际 %d", len(pages))
	}

	var got []string
	var years []int
	for _, p := range pages {
		got = append(got, titles(p.Posts)...)
		for _, y := range p.Archives {
			years = append(years, y.Year)
		}
	}
	want := []string{"新文", "中文", "置顶旧文", "旧文"}
	if len(got) != len(want) {
		t.Fatalf("文章数不符：%v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("归档顺序应为 %v，实际 %v", want, got)
		}
	}
	wantYears := []int{2024, 2023, 2021, 2020}
	for i := range wantYears {
		if years[i] != wantYears[i] {
			t.Fatalf("年份分组应为 %v，实际 %v", wantYears, years)
		}
	}

	// 原始数据不能被改动：首页等其他页面共用同一份文章列表
	if data.Posts[0].Title != "置顶旧文" {
		t.Fatalf("不应改动共享的文章列表顺序，现为 %v", titles(data.Posts))
	}
}

// 首页仍然置顶在前。
func TestRenderIndex_KeepsPinnedFirst(t *testing.T) {
	r, rec, buildDir := newRecordingPageRenderer(t)
	data := &template.TemplateData{Posts: orderTestPosts()}

	if err := r.RenderIndex(context.Background(), buildDir, data); err != nil {
		t.Fatal(err)
	}
	pages := rec.calls["index"]
	if len(pages) == 0 || pages[0].Posts[0].Title != "置顶旧文" {
		t.Fatalf("首页第一篇应为置顶文章，实际 %v", titles(pages[0].Posts))
	}
}
