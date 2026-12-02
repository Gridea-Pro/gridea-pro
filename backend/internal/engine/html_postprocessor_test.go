package engine

import (
	"gridea-pro/backend/internal/utils/katexjs"
	"strings"
	"testing"

	"gridea-pro/backend/internal/domain"
	"gridea-pro/backend/internal/template"
)

func newPP(katexEnabled bool) *HtmlPostProcessor {
	return NewHtmlPostProcessor(
		&domain.SeoSetting{}, &domain.CdnSetting{}, &domain.PwaSetting{},
		"https://example.com",
		"Site", "Desc", "zh-CN",
		"", "default", "1.0.0",
		katexEnabled,
	)
}

// TestInjectKatexCSS_WithMath 含 KaTeX 公式且开关开 → 注入 katex.min.css 到 head。
func TestInjectKatexCSS_WithMath(t *testing.T) {
	in := `<html><head><title>x</title></head><body><p><span class="katex"><math></math></span></p></body></html>`
	out := newPP(true).injectKatexCSS(in)
	if !strings.Contains(out, "katex.min.css") {
		t.Fatalf("含公式的页面没注入 KaTeX CSS:\n%s", out)
	}
}

// TestInjectKatexCSS_NoMath 不含公式 → 不注入（节省一个 stylesheet 请求）。
func TestInjectKatexCSS_NoMath(t *testing.T) {
	in := `<html><head><title>x</title></head><body><p>hello</p></body></html>`
	out := newPP(true).injectKatexCSS(in)
	if strings.Contains(out, "katex.min.css") {
		t.Fatalf("无公式的页面不应该注入 KaTeX CSS:\n%s", out)
	}
}

// TestInjectKatexCSS_Disabled 开关关 → 即使含公式也不注入（由主题自行负责）。
func TestInjectKatexCSS_Disabled(t *testing.T) {
	in := `<html><head><title>x</title></head><body><p><span class="katex"></span></p></body></html>`
	out := newPP(false).injectKatexCSS(in)
	if strings.Contains(out, "katex.min.css") {
		t.Fatalf("开关关闭时不应该注入 KaTeX CSS:\n%s", out)
	}
}

// TestInjectKatexCSS_AlreadyHasLink 主题已经引了 katex CSS → 不重复注入。
func TestInjectKatexCSS_AlreadyHasLink(t *testing.T) {
	in := `<html><head><link href="https://example.com/katex.min.css"><title>x</title></head><body><span class="katex"></span></body></html>`
	out := newPP(true).injectKatexCSS(in)
	if strings.Count(out, "katex.min.css") != 1 {
		t.Fatalf("主题已引 katex CSS 时不应再注入:\n%s", out)
	}
}

// TestInjectKatexCSS_AlignsVersionedThemeLink 主题写死旧版本的 CDN 链接 → 换成内嵌版本；
// 已是内嵌版本或无版本号（本地文件）的链接保持原样；开关关时不动主题的链接。
func TestInjectKatexCSS_AlignsVersionedThemeLink(t *testing.T) {
	body := `</head><body><span class="katex"></span></body></html>`
	aligned := `<link rel="stylesheet" href="` + katexCSSURL + `" crossorigin="anonymous">`
	cases := []struct{ name, link, want string }{
		{"cdnjs", `<link rel="stylesheet" href="https://cdnjs.cloudflare.com/ajax/libs/KaTeX/0.10.0/katex.min.css">`, aligned},
		// 带 SRI 哈希的旧链接：哈希必须一并去掉，否则浏览器拒绝加载新文件
		{"jsdelivr-sri", `<link rel="stylesheet" href="https://cdn.jsdelivr.net/npm/katex@0.16.11/dist/katex.min.css" integrity="sha384-nB0miv6" crossorigin="anonymous">`, aligned},
		{"same-version", `<link href="https://unpkg.com/katex@` + katexjs.Version + `/dist/katex.css">`,
			`<link href="https://unpkg.com/katex@` + katexjs.Version + `/dist/katex.css">`},
		{"local", `<link href="/assets/katex.min.css">`, `<link href="/assets/katex.min.css">`},
	}
	for _, c := range cases {
		out := newPP(true).injectKatexCSS(`<html><head>` + c.link + body)
		if !strings.Contains(out, c.want) || strings.Count(out, "<link") != 1 || strings.Contains(out, "integrity") {
			t.Errorf("%s:\n%s", c.name, out)
		}
	}
	old := `<html><head><link href="https://cdnjs.cloudflare.com/ajax/libs/KaTeX/0.10.0/katex.min.css">` + body
	if out := newPP(false).injectKatexCSS(old); out != old {
		t.Errorf("开关关时不应改动主题链接:\n%s", out)
	}
}

// TestSeoImagesAreAbsolute 文章特色图、站点头像是相对路径时，og:image / twitter:image / JSON-LD 都输出绝对 URL。
func TestSeoImagesAreAbsolute(t *testing.T) {
	pp := NewHtmlPostProcessor(
		&domain.SeoSetting{EnableOpenGraph: true, EnableJsonLD: true}, &domain.CdnSetting{}, &domain.PwaSetting{},
		"https://example.com/", "Site", "Desc", "zh-CN",
		"/images/avatar.png", "default", "1.0.0", false,
	)
	post := &template.PostView{Title: "T", Feature: "/post-images/cover.webp", Description: "手写描述"}
	html := pp.Process("<html><head></head><body></body></html>", "post", "/post/t/", post)

	for _, want := range []string{
		`<meta property="og:image" content="https://example.com/post-images/cover.webp">`,
		`<meta name="twitter:image" content="https://example.com/post-images/cover.webp">`,
		`"image":"https://example.com/post-images/cover.webp"`,
		`"url":"https://example.com/images/avatar.png"`,
		`<meta name="description" content="手写描述">`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %s", want)
		}
	}

	home := pp.Process("<html><head></head><body></body></html>", "index", "/", nil)
	if !strings.Contains(home, `<meta property="og:image" content="https://example.com/images/avatar.png">`) {
		t.Errorf("home og:image not absolute")
	}
}

// TestAbsURLKeepsExternal 已是绝对地址或协议相对地址的图片原样保留。
func TestAbsURLKeepsExternal(t *testing.T) {
	pp := newPP(false)
	for _, u := range []string{"https://cdn.example.com/a.png", "//cdn.example.com/a.png", ""} {
		if got := pp.absURL(u); got != u {
			t.Errorf("absURL(%q) = %q", u, got)
		}
	}
	if got := pp.absURL("post-images/a.png"); got != "https://example.com/post-images/a.png" {
		t.Errorf("relative without slash: %q", got)
	}
}
