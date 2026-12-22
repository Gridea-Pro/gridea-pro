package deploy

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"gridea-pro/backend/internal/domain"
)

func writeSite(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for rel, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func platformSetting(platform string, cfg map[string]any) *domain.Setting {
	return &domain.Setting{Platform: platform, PlatformConfigs: map[string]map[string]any{platform: cfg}}
}

// fakeCloudflare 模拟 Cloudflare 接口：记录收到的清单、上传内容与发布元数据。
type fakeCloudflare struct {
	mu            sync.Mutex
	alreadyHave   map[string]bool // 服务端已有的内容哈希
	manifest      map[string]map[string]any
	uploaded      map[string]string // hash → 解码后的内容
	module        string
	metadata      map[string]any
	subdomainOn   bool
	customDomain  map[string]any
	accounts      []map[string]string
	noSubdomain   bool
	uploadedCalls int
	scripts       []string // 账户里已有的 Workers
}

func (f *fakeCloudflare) handler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		ok := func(result any) {
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "errors": []any{}, "result": result})
		}
		p := r.URL.Path
		switch {
		case r.Method == http.MethodGet && p == "/accounts":
			ok(f.accounts)
		case strings.HasSuffix(p, "/assets-upload-session"):
			if r.Header.Get("Authorization") != "Bearer tok" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			var body struct {
				Manifest map[string]map[string]any `json:"manifest"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			f.manifest = body.Manifest
			var missing []string
			for _, v := range body.Manifest {
				h := v["hash"].(string)
				if !f.alreadyHave[h] {
					missing = append(missing, h)
				}
			}
			if len(missing) == 0 {
				ok(map[string]any{"jwt": "completion-direct", "buckets": [][]string{}})
				return
			}
			ok(map[string]any{"jwt": "upload-jwt", "buckets": [][]string{missing}})
		case strings.HasSuffix(p, "/workers/assets/upload"):
			if r.Header.Get("Authorization") != "Bearer upload-jwt" || r.URL.Query().Get("base64") != "true" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
			mr := multipart.NewReader(r.Body, params["boundary"])
			for {
				part, err := mr.NextPart()
				if err != nil {
					break
				}
				raw, _ := io.ReadAll(part)
				dec, _ := base64.StdEncoding.DecodeString(string(raw))
				f.uploaded[part.FormName()] = string(dec)
			}
			f.uploadedCalls++
			w.WriteHeader(http.StatusCreated)
			ok(map[string]any{"jwt": "completion-after-upload"})
		case r.Method == http.MethodGet && p == "/accounts/acc1/workers/scripts":
			list := make([]map[string]string, 0, len(f.scripts))
			for _, id := range f.scripts {
				list = append(list, map[string]string{"id": id})
			}
			ok(list)
		case r.Method == http.MethodPut && strings.HasPrefix(p, "/accounts/acc1/workers/scripts/"):
			_, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
			mr := multipart.NewReader(r.Body, params["boundary"])
			part, err := mr.NextPart()
			if err != nil || part.FormName() != "metadata" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_ = json.NewDecoder(part).Decode(&f.metadata)
			if part, err = mr.NextPart(); err == nil && part.FormName() == "worker.js" && part.Header.Get("Content-Type") == "application/javascript+module" {
				data, _ := io.ReadAll(part)
				f.module = string(data)
			}
			ok(map[string]any{"id": "my-blog"})
		case p == "/accounts/acc1/workers/subdomain":
			if f.noSubdomain {
				w.WriteHeader(http.StatusNotFound)
				_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "errors": []map[string]any{{"code": 10007, "message": "not found"}}})
				return
			}
			ok(map[string]any{"subdomain": "alice"})
		case strings.HasSuffix(p, "/subdomain") && r.Method == http.MethodPost:
			f.subdomainOn = true
			ok(map[string]any{"enabled": true})
		case p == "/zones":
			if r.URL.Query().Get("name") == "example.com" {
				ok([]map[string]string{{"id": "zone1"}})
				return
			}
			ok([]any{})
		case p == "/accounts/acc1/workers/domains" && r.Method == http.MethodPut:
			_ = json.NewDecoder(r.Body).Decode(&f.customDomain)
			ok(map[string]any{"id": "d1"})
		default:
			t.Errorf("意外的请求 %s %s", r.Method, p)
			w.WriteHeader(http.StatusNotFound)
		}
	}
}

func newTestCloudflare(t *testing.T, f *fakeCloudflare) *CloudflareProvider {
	srv := httptest.NewServer(f.handler(t))
	t.Cleanup(srv.Close)
	p := NewCloudflareProvider("")
	p.apiBase = srv.URL
	return p
}

func TestCloudflareDeployUploadsOnlyMissingAndPublishes(t *testing.T) {
	site := writeSite(t, map[string]string{
		"index.html":        "<h1>home</h1>",
		"post/a/index.html": "<p>a</p>",
		"404.html":          "nope",
		".DS_Store":         "junk",
	})
	indexHash := cloudflareAssetHash([]byte("<h1>home</h1>"), "index.html")
	f := &fakeCloudflare{alreadyHave: map[string]bool{indexHash: true}, uploaded: map[string]string{}}
	p := newTestCloudflare(t, f)

	setting := platformSetting("cloudflare", map[string]any{
		"accountId": "acc1", "repository": "my-blog", "token": "tok", "cname": "https://Blog.Example.com/",
	})
	if err := p.Deploy(context.Background(), site, setting, func(string) {}); err != nil {
		t.Fatalf("Deploy 失败: %v", err)
	}

	if len(f.manifest) != 3 {
		t.Fatalf("清单应有 3 个文件（跳过 .DS_Store），实际 %d：%v", len(f.manifest), f.manifest)
	}
	if _, ok := f.manifest["/post/a/index.html"]; !ok {
		t.Errorf("清单路径应以 / 开头并保留子目录：%v", f.manifest)
	}
	if len(f.uploaded) != 2 {
		t.Errorf("应只上传服务端缺的 2 个文件，实际 %d", len(f.uploaded))
	}
	if _, dup := f.uploaded[indexHash]; dup {
		t.Errorf("服务端已有的 index.html 不应重复上传")
	}
	assets := f.metadata["assets"].(map[string]any)
	if assets["jwt"] != "completion-after-upload" {
		t.Errorf("发布应使用上传完成令牌，实际 %v", assets["jwt"])
	}
	cfg := assets["config"].(map[string]any)
	if cfg["not_found_handling"] != "404-page" || cfg["html_handling"] != "auto-trailing-slash" {
		t.Errorf("静态资源路由配置不对: %v", cfg)
	}
	if _, has := f.metadata["main_module"]; has {
		t.Errorf("纯静态站点不应带脚本模块")
	}
	if !f.subdomainOn {
		t.Errorf("应开启 workers.dev 默认网址")
	}
	if f.customDomain["hostname"] != "blog.example.com" || f.customDomain["zone_id"] != "zone1" || f.customDomain["service"] != "my-blog" {
		t.Errorf("自定义域名绑定参数不对: %v", f.customDomain)
	}
}

func TestCloudflareDeployNothingToUpload(t *testing.T) {
	site := writeSite(t, map[string]string{"index.html": "x"})
	f := &fakeCloudflare{alreadyHave: map[string]bool{cloudflareAssetHash([]byte("x"), "index.html"): true}, uploaded: map[string]string{}}
	p := newTestCloudflare(t, f)
	setting := platformSetting("cloudflare", map[string]any{"accountId": "acc1", "repository": "my-blog", "token": "tok"})
	if err := p.Deploy(context.Background(), site, setting, func(string) {}); err != nil {
		t.Fatal(err)
	}
	if f.uploadedCalls != 0 {
		t.Errorf("内容都在时不应上传")
	}
	if f.metadata["assets"].(map[string]any)["jwt"] != "completion-direct" {
		t.Errorf("应直接使用清单返回的完成令牌")
	}
	if _, has := f.metadata["assets"].(map[string]any)["config"].(map[string]any)["not_found_handling"]; has {
		t.Errorf("没有 404.html 时不应设置 404 页处理")
	}
}

func TestCloudflareAccountIDDerivedWhenSingle(t *testing.T) {
	f := &fakeCloudflare{accounts: []map[string]string{{"id": "acc1", "name": "Alice"}}, uploaded: map[string]string{}}
	p := newTestCloudflare(t, f)
	info, err := p.CheckConnection(context.Background(), platformSetting("cloudflare", map[string]any{"repository": "my-blog", "token": "tok"}))
	if err != nil {
		t.Fatal(err)
	}
	if info.SiteURL != "https://my-blog.alice.workers.dev" {
		t.Errorf("默认网址不对: %s", info.SiteURL)
	}
}

func TestCloudflareMultipleAccountsRequireID(t *testing.T) {
	f := &fakeCloudflare{accounts: []map[string]string{{"id": "a", "name": "A"}, {"id": "b", "name": "B"}}}
	p := newTestCloudflare(t, f)
	_, err := p.CheckConnection(context.Background(), platformSetting("cloudflare", map[string]any{"repository": "my-blog", "token": "tok"}))
	if err == nil || !strings.Contains(err.Error(), "账户 ID") {
		t.Fatalf("多个账户时应提示填写账户 ID，实际 %v", err)
	}
}

func TestCloudflareMissingWorkersSubdomain(t *testing.T) {
	f := &fakeCloudflare{noSubdomain: true}
	p := newTestCloudflare(t, f)
	_, err := p.CheckConnection(context.Background(), platformSetting("cloudflare", map[string]any{"accountId": "acc1", "repository": "my-blog", "token": "tok"}))
	if err == nil || !strings.Contains(err.Error(), "workers.dev") {
		t.Fatalf("未开通子域时应给出指引，实际 %v", err)
	}
}

func TestCloudflareRejectsOversizedFile(t *testing.T) {
	dir := t.TempDir()
	big := make([]byte, cloudflareMaxAssetSize+1)
	if err := os.WriteFile(filepath.Join(dir, "big.bin"), big, 0o644); err != nil {
		t.Fatal(err)
	}
	f := &fakeCloudflare{uploaded: map[string]string{}}
	p := newTestCloudflare(t, f)
	err := p.Deploy(context.Background(), dir, platformSetting("cloudflare", map[string]any{"accountId": "acc1", "repository": "my-blog", "token": "tok"}), func(string) {})
	if err == nil || !strings.Contains(err.Error(), "big.bin") {
		t.Fatalf("超大文件应在上传前报错并指明文件，实际 %v", err)
	}
}

func TestProjectNameValidation(t *testing.T) {
	cases := map[string]bool{"my-blog": true, "a1": true, "My-Blog": false, "-blog": false, "blog-": false, "b": false, "blog_1": false}
	for name, want := range cases {
		if got := validProjectName(name); got != want {
			t.Errorf("validProjectName(%q) = %v，期望 %v", name, got, want)
		}
	}
}

func TestNormalizeHostname(t *testing.T) {
	cases := map[string]string{
		"https://Blog.Example.com/": "blog.example.com",
		" blog.example.com ":        "blog.example.com",
		"blog.example.com:443":      "blog.example.com",
		"":                          "",
	}
	for in, want := range cases {
		if got := normalizeHostname(in); got != want {
			t.Errorf("normalizeHostname(%q) = %q，期望 %q", in, got, want)
		}
	}
}
