package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gridea-pro/backend/internal/domain"
	"gridea-pro/backend/internal/template"
)

func agentSearchData() *template.TemplateData {
	d := &template.TemplateData{}
	d.ThemeConfig.SiteName = "述尔"
	d.ThemeConfig.Domain = "https://are.ink/"
	d.ThemeConfig.Language = "zh-CN"
	d.ThemeConfig.AgentSearchEndpoint = domain.SeoSetting{AgentSearchEnabled: true}.AgentSearchEndpoint(d.ThemeConfig.Domain)
	d.Posts = []template.PostView{
		{
			Title: "免费永久服务器", Link: "/post/free-server/", Description: "Oracle 免费层",
			Published: true, CreatedAt: time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC),
			Tags:       []template.TagView{{Name: "羊毛"}},
			Categories: []template.CategoryView{{Name: "羊毛日报", Slug: "deals"}},
			Content:    "<p>第一段讲免费永久服务器。</p><p>第二段讲绑卡风险。</p>",
		},
		{Title: "关于", Link: "/post/about/", Published: true, HideInList: true, Content: "<p>隐藏</p>"},
		{Title: "草稿", Link: "/post/draft/", Published: false, Content: "<p>草稿</p>"},
	}
	d.Memos = []template.MemoView{
		{Content: "<p>一条闪念</p>", CreatedAtISO: "2026-12-19", Tags: []string{"日常"}},
		{Content: "<p>  </p>", CreatedAtISO: "2026-12-18"},
	}
	return d
}

// 索引只收可见已发布文章与非空闪念，URL 拼成绝对地址，段落分块保留。
func TestBuildAgentSearchIndex(t *testing.T) {
	idx := BuildAgentSearchIndex(agentSearchData(), "Eliauk")
	if idx.Site != "https://are.ink" || idx.Endpoint != "https://are.ink/.well-known/search?q={query}" {
		t.Fatalf("site/endpoint 不对: %+v", idx)
	}
	if len(idx.Documents) != 2 {
		t.Fatalf("应有 1 篇文章 + 1 条闪念，实际 %d: %+v", len(idx.Documents), idx.Documents)
	}
	post := idx.Documents[0]
	if post.URL != "https://are.ink/post/free-server/" || post.Date != "2026-12-19" ||
		post.Category != "羊毛日报" || len(post.Tags) != 1 || post.Tags[0] != "羊毛" {
		t.Errorf("文章文档字段不对: %+v", post)
	}
	if len(post.Chunks) != 1 || !strings.Contains(post.Chunks[0], "第一段") ||
		!strings.Contains(post.Chunks[0], "\n\n第二段") {
		t.Errorf("正文应按段落分块: %q", post.Chunks)
	}
	memo := idx.Documents[1]
	if memo.Type != "memo" || memo.URL != "https://are.ink/memos/" || memo.Title != "一条闪念" {
		t.Errorf("闪念文档不对: %+v", memo)
	}
	raw, _ := json.Marshal(idx)
	for _, bad := range []string{"/post/about/", "/post/draft/"} {
		if strings.Contains(string(raw), bad) {
			t.Errorf("索引不应包含 %q", bad)
		}
	}
}

// 内容不变时索引逐字节相同（不写生成时间）。
func TestAgentSearchIndexDeterministic(t *testing.T) {
	a, _ := json.Marshal(BuildAgentSearchIndex(agentSearchData(), "Eliauk"))
	b, _ := json.Marshal(BuildAgentSearchIndex(agentSearchData(), "Eliauk"))
	if string(a) != string(b) {
		t.Error("两次构建的索引不一致")
	}
}

// RenderAgentSearch 写出索引与 Pages Function 两个产物。
func TestRenderAgentSearchWritesFiles(t *testing.T) {
	buildDir := t.TempDir()
	g := NewSeoGenerator()
	g.SetManifest(NewRenderManifest(buildDir))
	if err := g.RenderAgentSearch(buildDir, agentSearchData(), "Eliauk"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(buildDir, AgentSearchIndexFileName))
	if err != nil {
		t.Fatal(err)
	}
	var idx agentSearchIndex
	if err := json.Unmarshal(raw, &idx); err != nil || len(idx.Documents) != 2 {
		t.Fatalf("索引文件不对: err=%v docs=%d", err, len(idx.Documents))
	}
	fn, err := os.ReadFile(filepath.Join(buildDir, "functions", ".well-known", "search.js"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(fn), "onRequest") || !strings.Contains(string(fn), "search-index.json") {
		t.Error("Pages Function 内容不对")
	}
}

// 开关开启时 llms.txt 与 robots.txt 附端点指引，关闭时不附；自定义 robots 不改动。
func TestAgentSearchGuidanceInLlmsAndRobots(t *testing.T) {
	data := agentSearchData()
	if out := BuildLlmsTxt(data, LlmsTxtOptions{}); !strings.Contains(out, "## Agent search") ||
		!strings.Contains(out, "https://are.ink/.well-known/search?q={query}") {
		t.Errorf("llms.txt 缺 Agent search 段:\n%s", out)
	}
	data.ThemeConfig.AgentSearchEndpoint = ""
	if out := BuildLlmsTxt(data, LlmsTxtOptions{}); strings.Contains(out, "Agent search") {
		t.Errorf("关闭时 llms.txt 不应有 Agent search 段:\n%s", out)
	}

	buildDir := t.TempDir()
	g := NewSeoGenerator()
	g.SetManifest(NewRenderManifest(buildDir))
	data = agentSearchData()
	if err := g.RenderRobotsTxt(buildDir, data, ""); err != nil {
		t.Fatal(err)
	}
	robots, _ := os.ReadFile(filepath.Join(buildDir, "robots.txt"))
	if !strings.Contains(string(robots), "# Agent search: https://are.ink/.well-known/search?q={query}") {
		t.Errorf("robots.txt 缺端点指引:\n%s", robots)
	}
	if err := g.RenderRobotsTxt(buildDir, data, "User-agent: *\nDisallow: /private/"); err != nil {
		t.Fatal(err)
	}
	robots, _ = os.ReadFile(filepath.Join(buildDir, "robots.txt"))
	if strings.Contains(string(robots), "Agent search") {
		t.Errorf("自定义 robots.txt 不应被改动:\n%s", robots)
	}
}

// 开关开启时每页 head 注入 agent:* 发现 meta，关闭时不注入。
func TestAgentSearchMetaInjection(t *testing.T) {
	html := `<html><head><title>x</title></head><body>hi</body></html>`
	on := NewHtmlPostProcessor(&domain.SeoSetting{AgentSearchEnabled: true}, nil, nil,
		"https://are.ink", "述尔", "", "zh-CN", "", "t", "1", false)
	out := on.Process(html, "index", "/", nil)
	for _, want := range []string{
		`name="agent:instructions"`,
		`name="agent:endpoint" content="https://are.ink/.well-known/search?q={query}"`,
		`name="agent:method" content="GET"`,
		`name="agent:documentation"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("head 缺 %s:\n%s", want, out)
		}
	}
	off := NewHtmlPostProcessor(&domain.SeoSetting{}, nil, nil,
		"https://are.ink", "述尔", "", "zh-CN", "", "t", "1", false)
	if out := off.Process(html, "index", "/", nil); strings.Contains(out, "agent:") {
		t.Errorf("关闭时不应注入 agent meta:\n%s", out)
	}
	// 主题已自带 agent:endpoint 时不重复注入
	themed := `<html><head><title>x</title><meta name="agent:endpoint" content="https://are.ink/.well-known/search?q={query}"></head><body>hi</body></html>`
	if out := on.Process(themed, "index", "/", nil); strings.Count(out, `name="agent:endpoint"`) != 1 {
		t.Errorf("主题自带 agent meta 时不应重复注入:\n%s", out)
	}
}

func TestCustomAgentSearchDiscovery(t *testing.T) {
	data := agentSearchData()
	cfg := domain.SeoSetting{AgentSearchEnabled: true, AgentSearchURL: "https://api.example.org/find"}
	const want = "https://api.example.org/find?q={query}"
	data.ThemeConfig.AgentSearchEndpoint = cfg.AgentSearchEndpoint(data.ThemeConfig.Domain)
	index := BuildAgentSearchIndex(data, "author")
	if index.Endpoint != want || index.Site != "https://are.ink" || index.Documents[0].URL != "https://are.ink/post/free-server/" {
		t.Fatalf("unexpected index: %+v", index)
	}
	if !strings.Contains(BuildLlmsTxt(data, LlmsTxtOptions{}), want) {
		t.Fatal("missing public endpoint in llms.txt")
	}
	dir := t.TempDir()
	g := NewSeoGenerator()
	g.SetManifest(NewRenderManifest(dir))
	if err := g.RenderRobotsTxt(dir, data, ""); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "robots.txt"))
	if err != nil || !strings.Contains(string(raw), want) {
		t.Fatal("robots.txt", err, string(raw))
	}
	pp := NewHtmlPostProcessor(&cfg, nil, nil, data.ThemeConfig.Domain, "demo", "", "en", "", "theme", "1", false)
	for _, tags := range []string{"", `<meta content="old" NAME='agent:endpoint'/><meta name="agent:endpoint" content="old">`} {
		const script = `<script>const demo='<meta name="agent:endpoint" content="sample">'</script>`
		out := pp.Process("<html><head>"+script+tags+"</head><body>example</body></html>", "post", "/x/", nil)
		if strings.Count(out, want) != 1 || strings.Contains(out, "old") || !strings.Contains(out, script) {
			t.Error(out)
		}
	}
}
