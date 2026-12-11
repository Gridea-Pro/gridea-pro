package deploy

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeESA 模拟 ESA OpenAPI 与 OSS 表单上传。
type fakeESA struct {
	mu           sync.Mutex
	srvURL       string
	routineExist bool
	actions      []string
	params       map[string][]map[string]string // action → 每次调用的参数
	zipEntries   []string
	ossFail      bool
	versionState string
	versions     []map[string]string
	deleted      []string
	records      []string
	sites        map[string]string // 站点名 → ID
}

func (f *fakeESA) handler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.URL.Path == "/oss" {
			if f.ossFail {
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte("<Error><Code>AccessDenied</Code></Error>"))
				return
			}
			_, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
			mr := multipart.NewReader(r.Body, params["boundary"])
			var names []string
			for {
				part, err := mr.NextPart()
				if err != nil {
					break
				}
				names = append(names, part.FormName())
				if part.FormName() == "file" {
					raw, _ := io.ReadAll(part)
					zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
					if err != nil {
						t.Errorf("上传的不是有效 zip: %v", err)
						return
					}
					for _, zf := range zr.File {
						f.zipEntries = append(f.zipEntries, zf.Name)
					}
				}
			}
			if names[len(names)-1] != "file" {
				t.Errorf("OSS 要求 file 是最后一个表单字段，实际顺序 %v", names)
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}

		action := r.Header.Get("x-acs-action")
		if !strings.HasPrefix(r.Header.Get("Authorization"), "ACS3-HMAC-SHA256 Credential=AKID,") {
			t.Errorf("%s 缺少签名", action)
		}
		q := map[string]string{}
		for k, v := range r.URL.Query() {
			q[k] = v[0]
		}
		f.actions = append(f.actions, action)
		if f.params == nil {
			f.params = map[string][]map[string]string{}
		}
		f.params[action] = append(f.params[action], q)
		reply := func(v any) { _ = json.NewEncoder(w).Encode(v) }
		fail := func(code string) {
			w.WriteHeader(http.StatusBadRequest)
			reply(map[string]string{"Code": code, "Message": code, "RequestId": "req"})
		}

		switch action {
		case "GetRoutineAccessToken":
			reply(map[string]string{"Token": "tmp-token"})
		case "GetErService":
			reply(map[string]string{"Status": "Running"})
		case "GetRoutine":
			if !f.routineExist {
				fail("Routine.NotExist")
				return
			}
			reply(map[string]any{
				"DefaultRelatedRecord": "my-blog.abc.er.aliyun-esa.net",
				"Envs": []map[string]any{{"Env": "production", "CodeDeploy": map[string]any{
					"CodeVersions": []map[string]string{{"CodeVersion": "v-live"}},
				}}},
			})
		case "CreateRoutine":
			f.routineExist = true
			reply(map[string]string{"Status": "OK"})
		case "CreateRoutineWithAssetsCodeVersion":
			f.versions = append(f.versions, map[string]string{"CodeVersion": "v-new", "Status": "init", "CreateTime": "2026-12-11T10:00:00Z"})
			reply(map[string]any{"CodeVersion": "v-new", "OssPostConfig": map[string]string{
				"OSSAccessKeyId": "oss-ak", "Signature": "sig", "Url": f.srvURL + "/oss",
				"Key": "k/site.zip", "Policy": "pol", "XOssSecurityToken": "sts",
			}})
		case "GetRoutineCodeVersionInfo":
			reply(map[string]string{"Status": f.versionState})
		case "CreateRoutineCodeDeployment":
			reply(map[string]string{"Strategy": "percentage"})
		case "ListRoutineCodeVersions":
			reply(map[string]any{"CodeVersions": f.versions})
		case "DeleteRoutineCodeVersion":
			f.deleted = append(f.deleted, q["CodeVersion"])
			reply(map[string]string{"Status": "OK"})
		case "ListRoutineRelatedRecords":
			var rs []map[string]string
			for _, r := range f.records {
				rs = append(rs, map[string]string{"RecordName": r})
			}
			reply(map[string]any{"RelatedRecords": rs})
		case "ListSites":
			var sites []map[string]any
			if id, ok := f.sites[q["SiteName"]]; ok {
				sites = append(sites, map[string]any{"SiteId": json.Number(id), "SiteName": q["SiteName"]})
			}
			reply(map[string]any{"Sites": sites})
		case "CreateRoutineRelatedRecord":
			f.records = append(f.records, q["RecordName"])
			reply(map[string]string{"Status": "OK"})
		default:
			t.Errorf("意外的接口 %s", action)
			fail("Unknown")
		}
	}
}

func newTestESA(t *testing.T, f *fakeESA) *ESAProvider {
	srv := httptest.NewServer(f.handler(t))
	t.Cleanup(srv.Close)
	f.srvURL = srv.URL
	p := NewESAProvider("")
	p.scheme = "http"
	p.endpoints = []string{strings.TrimPrefix(srv.URL, "http://")}
	p.pollEvery = time.Millisecond
	return p
}

func esaSetting(extra map[string]any) map[string]any {
	cfg := map[string]any{"repository": "my-blog", "accessKeyId": "AKID", "accessKeySecret": "secret"}
	for k, v := range extra {
		cfg[k] = v
	}
	return cfg
}

func TestESADeployCreatesProjectUploadsAndPublishes(t *testing.T) {
	site := writeSite(t, map[string]string{"index.html": "home", "404.html": "nf", "css/a.css": "x"})
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	f := &fakeESA{
		versionState: "available",
		versions: []map[string]string{
			{"CodeVersion": "v-live", "Status": "available", "CreateTime": "2026-12-10T00:00:00Z"},
			{"CodeVersion": "v-old1", "Status": "available", "CreateTime": "2026-12-09T00:00:00Z"},
			{"CodeVersion": "v-old2", "Status": "available", "CreateTime": "2026-12-08T00:00:00Z"},
			{"CodeVersion": "v-old3", "Status": "available", "CreateTime": "2026-12-07T00:00:00Z"},
			{"CodeVersion": "v-stuck", "Status": "init", "CreateTime": "2026-12-11T08:00:00Z"},
			{"CodeVersion": "v-busy", "Status": "init", "CreateTime": "2026-12-11T09:55:00Z"},
		},
		sites: map[string]string{"example.com": "42"},
	}
	p := newTestESA(t, f)
	p.now = func() time.Time { return now }

	setting := platformSetting("esa", esaSetting(map[string]any{"cname": "blog.example.com"}))
	if err := p.Deploy(context.Background(), site, setting, func(string) {}); err != nil {
		t.Fatalf("Deploy 失败: %v", err)
	}

	if f.params["CreateRoutine"] == nil || f.params["CreateRoutine"][0]["HasAssets"] != "true" {
		t.Errorf("项目不存在时应创建带静态资源的项目: %v", f.params["CreateRoutine"])
	}
	want := map[string]bool{"assets/index.html": true, "assets/404.html": true, "assets/css/a.css": true}
	if len(f.zipEntries) != 3 {
		t.Fatalf("zip 内容不对: %v", f.zipEntries)
	}
	for _, e := range f.zipEntries {
		if !want[e] {
			t.Errorf("zip 里的静态资源应放在 assets/ 下，实际 %s", e)
		}
	}
	if opt := f.params["CreateRoutineWithAssetsCodeVersion"][0]["ConfOptions"]; !strings.Contains(opt, "404Page") {
		t.Errorf("有 404.html 时应使用 404 页策略，实际 %q", opt)
	}
	dep := f.params["CreateRoutineCodeDeployment"][0]
	if dep["Env"] != "production" || !strings.Contains(dep["CodeVersions"], `"CodeVersion":"v-new"`) || !strings.Contains(dep["CodeVersions"], `"Percentage":100`) {
		t.Errorf("发布参数不对: %v", dep)
	}

	// 清理：正在用的 v-live、刚发布的 v-new、最近 2 个可回滚版本 v-old1/v-old2 保留；
	// v-old3 超出保留数删除；v-stuck 卡在 init 超过 30 分钟删除；v-busy 刚创建可能是别处在发布，保留。
	deleted := map[string]bool{}
	for _, d := range f.deleted {
		deleted[d] = true
	}
	for _, keep := range []string{"v-live", "v-new", "v-old1", "v-old2", "v-busy"} {
		if deleted[keep] {
			t.Errorf("不应删除 %s", keep)
		}
	}
	for _, drop := range []string{"v-old3", "v-stuck"} {
		if !deleted[drop] {
			t.Errorf("应删除 %s，实际删除 %v", drop, f.deleted)
		}
	}

	rec := f.params["CreateRoutineRelatedRecord"]
	if len(rec) != 1 || rec[0]["SiteId"] != "42" || rec[0]["RecordName"] != "blog.example.com" {
		t.Errorf("自定义域名绑定参数不对: %v", rec)
	}
}

func TestESADeployRemovesVersionWhenUploadFails(t *testing.T) {
	site := writeSite(t, map[string]string{"index.html": "home"})
	f := &fakeESA{routineExist: true, ossFail: true, versionState: "available"}
	p := newTestESA(t, f)
	err := p.Deploy(context.Background(), site, platformSetting("esa", esaSetting(nil)), func(string) {})
	if err == nil || !strings.Contains(err.Error(), "上传压缩包失败") {
		t.Fatalf("上传失败应报错，实际 %v", err)
	}
	found := false
	for _, d := range f.deleted {
		if d == "v-new" {
			found = true
		}
	}
	if !found {
		t.Errorf("上传失败后应回收刚创建的版本，否则会占用版本配额；实际删除 %v", f.deleted)
	}
	if f.params["CreateRoutineCodeDeployment"] != nil {
		t.Errorf("上传失败不应继续发布")
	}
}

func TestESADeployFailsWhenVersionBuildFails(t *testing.T) {
	site := writeSite(t, map[string]string{"index.html": "home"})
	f := &fakeESA{routineExist: true, versionState: "failed"}
	p := newTestESA(t, f)
	err := p.Deploy(context.Background(), site, platformSetting("esa", esaSetting(nil)), func(string) {})
	if err == nil || !strings.Contains(err.Error(), "failed") {
		t.Fatalf("版本处理失败应报错，实际 %v", err)
	}
}

func TestESACheckConnectionOnlyReturnsCustomDomain(t *testing.T) {
	f := &fakeESA{routineExist: true}
	p := newTestESA(t, f)
	info, err := p.CheckConnection(context.Background(), platformSetting("esa", esaSetting(nil)))
	if err != nil {
		t.Fatal(err)
	}
	if info.SiteURL != "" {
		t.Errorf("默认调试域名不能当站点网址，实际返回 %s", info.SiteURL)
	}
	info, err = p.CheckConnection(context.Background(), platformSetting("esa", esaSetting(map[string]any{"cname": "blog.example.com"})))
	if err != nil {
		t.Fatal(err)
	}
	if info.SiteURL != "https://blog.example.com" {
		t.Errorf("配置了自定义域名时应返回它，实际 %s", info.SiteURL)
	}
	for _, a := range f.actions {
		if strings.HasPrefix(a, "Create") || strings.HasPrefix(a, "Delete") {
			t.Errorf("测试连接不应修改任何东西，却调用了 %s", a)
		}
	}
}

func TestAliyunCanonicalQueryEncoding(t *testing.T) {
	got := aliyunCanonicalQuery(map[string]string{"b": "a b*~", "a": `[{"x":1}]`})
	want := "a=%5B%7B%22x%22%3A1%7D%5D&b=a%20b%2A~"
	if got != want {
		t.Errorf("规范化查询串 = %s，期望 %s", got, want)
	}
}
