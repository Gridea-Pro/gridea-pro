package boot

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"gridea-pro/backend/internal/localfileauth"
)

func TestFileServerMiddleware(t *testing.T) {
	base := t.TempDir()
	site := filepath.Join(base, "site")
	outside := filepath.Join(base, "outside")
	mustWrite := func(p, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite(filepath.Join(site, "post-images", "a.png"), "post-image")
	mustWrite(filepath.Join(site, "images", "avatar.png"), "avatar")
	mustWrite(filepath.Join(site, "config", "setting.json"), `{"secret":1}`)
	mustWrite(filepath.Join(site, "config", "leak.png"), "site-but-not-post-images")
	mustWrite(filepath.Join(outside, "secret.png"), "outside-secret")
	mustWrite(filepath.Join(outside, "picked.png"), "picked")
	if err := os.Symlink(filepath.Join(outside, "secret.png"), filepath.Join(site, "images", "link.png")); err != nil {
		t.Skipf("无法创建符号链接: %v", err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret.png"), filepath.Join(site, "post-images", "link.png")); err != nil {
		t.Fatal(err)
	}
	localfileauth.Authorize(filepath.Join(outside, "picked.png"))

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusTeapot) })
	h := NewFileServerMiddleware(site)(next)

	// rawPath 直接写入 URL.Path，模拟编码后（..%2f）被解码进路径的请求，绕开 httptest 的规范化。
	do := func(path, query string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.URL.Path = path
		req.URL.RawQuery = query
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	local := func(p string) string { return "path=" + url.QueryEscape(p) }

	cases := []struct {
		name     string
		path     string
		query    string
		wantCode int
		wantBody string
	}{
		{"文章图片", "/post-images/a.png", "", 200, "post-image"},
		{"文章图片 ../ 越界到站点配置", "/post-images/../config/setting.json", "", 403, ""},
		{"文章图片 ../ 越界到站点内其他图片", "/post-images/../config/leak.png", "", 403, ""},
		{"文章图片 符号链接指向站点外", "/post-images/link.png", "", 403, ""},
		{"文章图片 不存在", "/post-images/none.png", "", 404, ""},
		{"本地图片 站点内", "/local-file", local(filepath.Join(site, "images", "avatar.png")), 200, "avatar"},
		{"本地图片 非图片扩展名", "/local-file", local(filepath.Join(site, "config", "setting.json")), 403, ""},
		{"本地图片 站点内符号链接指向外部", "/local-file", local(filepath.Join(site, "images", "link.png")), 403, ""},
		{"本地图片 ../ 逃出站点", "/local-file", local(filepath.Join(site, "images", "..", "..", "outside", "secret.png")), 403, ""},
		{"本地图片 站点外未授权", "/local-file", local(filepath.Join(outside, "secret.png")), 403, ""},
		{"本地图片 站点外已授权", "/local-file", local(filepath.Join(outside, "picked.png")), 200, "picked"},
		{"本地图片 缺参数", "/local-file", "", 400, ""},
		{"其他请求交给下一层", "/index.html", "", http.StatusTeapot, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := do(c.path, c.query)
			if rec.Code != c.wantCode {
				t.Fatalf("状态码 = %d, 期望 %d（body=%q）", rec.Code, c.wantCode, rec.Body.String())
			}
			if c.wantBody != "" && rec.Body.String() != c.wantBody {
				t.Fatalf("body = %q, 期望 %q", rec.Body.String(), c.wantBody)
			}
			if c.wantCode == 200 && rec.Header().Get("Content-Security-Policy") == "" {
				t.Fatal("返回文件时必须带 CSP")
			}
		})
	}
}
