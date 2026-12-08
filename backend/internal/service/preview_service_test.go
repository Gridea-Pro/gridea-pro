package service

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestPreviewFileHandler(t *testing.T) {
	base := t.TempDir()
	build := filepath.Join(base, "output")
	write := func(rel, content string) {
		t.Helper()
		p := filepath.Join(build, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("index.html", "home")
	write("404.html", "not-found-page")
	write("post/hello/index.html", "hello-post")
	write("styles/main.css", "body{}")
	if err := os.WriteFile(filepath.Join(base, "secret.txt"), []byte("outside-secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(base, "secret.txt"), filepath.Join(build, "leak.txt")); err != nil {
		t.Skipf("无法创建符号链接: %v", err)
	}

	h := newPreviewFileHandler(build)
	do := func(p string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.URL.Path = p
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	cases := []struct {
		name     string
		path     string
		wantCode int
		wantBody string
		wantLoc  string
	}{
		{"首页", "/", 200, "home", ""},
		{"文章目录带斜杠", "/post/hello/", 200, "hello-post", ""},
		{"文章目录不带斜杠重定向", "/post/hello", 301, "", "hello/"},
		{"静态资源", "/styles/main.css", 200, "body{}", ""},
		{"不存在的页面回落 404.html", "/nope/", 404, "not-found-page", ""},
		{"无 index 的子目录回落 404.html", "/styles/", 404, "not-found-page", ""},
		{"../ 越界", "/../secret.txt", 404, "not-found-page", ""},
		{"符号链接指向目录外", "/leak.txt", 404, "not-found-page", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := do(c.path)
			if rec.Code != c.wantCode {
				t.Fatalf("状态码 = %d, 期望 %d（body=%q）", rec.Code, c.wantCode, rec.Body.String())
			}
			if c.wantBody != "" && rec.Body.String() != c.wantBody {
				t.Fatalf("body = %q, 期望 %q", rec.Body.String(), c.wantBody)
			}
			if c.wantLoc != "" && rec.Header().Get("Location") != c.wantLoc {
				t.Fatalf("Location = %q, 期望 %q", rec.Header().Get("Location"), c.wantLoc)
			}
		})
	}

	// 预览目录不存在（尚未渲染）时不应崩溃
	missing := newPreviewFileHandler(filepath.Join(base, "none"))
	rec := httptest.NewRecorder()
	missing.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("预览目录不存在时应 404，实际 %d", rec.Code)
	}
}
