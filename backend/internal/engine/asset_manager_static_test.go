package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gridea-pro/backend/internal/domain"
)

// TestCopySiteAssets_StaticToRoot static/ 下的文件（含子目录）原样发布到站点根目录，并被 manifest 跟踪。
func TestCopySiteAssets_StaticToRoot(t *testing.T) {
	appDir := t.TempDir()
	buildDir := filepath.Join(appDir, DirOutput)
	files := map[string]string{
		"llms.txt":                 "# Site\n",
		"post/old-slug/index.html": "<meta http-equiv=\"refresh\" content=\"0; url=/post/new/\">",
	}
	for rel, body := range files {
		p := filepath.Join(appDir, DirStatic, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}

	m := NewAssetManager(appDir, nil)
	mf := NewRenderManifest(buildDir)
	m.SetManifest(mf)
	if err := m.CopySiteAssets(buildDir); err != nil {
		t.Fatal(err)
	}

	tracked := mf.Files()
	for rel, body := range files {
		got, err := os.ReadFile(filepath.Join(buildDir, rel))
		if err != nil {
			t.Fatalf("%s not published to site root: %v", rel, err)
		}
		if string(got) != body {
			t.Fatalf("%s content = %q", rel, got)
		}
		if _, ok := tracked[filepath.ToSlash(rel)]; !ok {
			t.Fatalf("%s not tracked by manifest; keys=%v", rel, tracked)
		}
	}
	if _, err := os.Stat(filepath.Join(buildDir, DirStatic)); !os.IsNotExist(err) {
		t.Fatalf("static/ prefix should not appear in output")
	}
}

// TestCopySiteAssets_NoStaticDir 没有 static 目录时不报错。
func TestCopySiteAssets_NoStaticDir(t *testing.T) {
	appDir := t.TempDir()
	m := NewAssetManager(appDir, nil)
	m.SetManifest(NewRenderManifest(filepath.Join(appDir, DirOutput)))
	if err := m.CopySiteAssets(filepath.Join(appDir, DirOutput)); err != nil {
		t.Fatal(err)
	}
}

// TestGoogleVerification HTML 文件验证名 → 生成验证文件且不输出 meta；普通验证码 → 只输出 meta。
func TestGoogleVerification(t *testing.T) {
	if got := GoogleVerificationFileName(" googlea4223896f417412f.html "); got != "googlea4223896f417412f.html" {
		t.Fatalf("file name not recognised: %q", got)
	}
	if got := GoogleVerificationFileName("abcDEF_123-token"); got != "" {
		t.Fatalf("meta token misread as file: %q", got)
	}

	buildDir := t.TempDir()
	g := NewSeoGenerator()
	g.SetManifest(NewRenderManifest(buildDir))
	if err := g.RenderGoogleVerificationFile(buildDir, "googlea4223896f417412f.html"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(buildDir, "googlea4223896f417412f.html"))
	if err != nil || string(b) != "google-site-verification: googlea4223896f417412f.html" {
		t.Fatalf("verification file = %q, %v", b, err)
	}

	for code, wantMeta := range map[string]bool{"googlea4223896f417412f.html": false, "abcDEF_123-token": true} {
		pp := NewHtmlPostProcessor(&domain.SeoSetting{GoogleSearchConsoleCode: code}, &domain.CdnSetting{}, &domain.PwaSetting{},
			"https://example.com", "Site", "Desc", "zh-CN", "", "default", "1.0.0", false)
		out := pp.injectSeo("<html><head></head><body></body></html>", "index", "/", nil, "")
		if got := strings.Contains(out, "google-site-verification"); got != wantMeta {
			t.Fatalf("code %q: meta present = %v, want %v", code, got, wantMeta)
		}
	}
}

// TestBlogPostingAuthor 文章 JSON-LD 的作者用 siteAuthor；未设置时回退到站点名。
func TestBlogPostingAuthor(t *testing.T) {
	for author, want := range map[string]string{"Eliauk": `"name":"Eliauk"`, "": `"name":"Site"`} {
		pp := NewHtmlPostProcessor(&domain.SeoSetting{EnableJsonLD: true}, &domain.CdnSetting{}, &domain.PwaSetting{},
			"https://example.com", "Site", "Desc", "zh-CN", "", "default", "1.0.0", false)
		pp.SetAuthor(author)
		out := pp.authorJSON()
		b, _ := json.Marshal(out)
		if !strings.Contains(string(b), want) || !strings.Contains(string(b), `"url":"https://example.com/"`) {
			t.Fatalf("author %q → %s", author, b)
		}
	}
}
