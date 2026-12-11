package deploy

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeEdgeOne 模拟 pages-api 与 COS 上传。validToken 决定令牌属于哪个站点。
type fakeEdgeOne struct {
	mu            sync.Mutex
	project       *edgeoneProject
	requests      []map[string]any
	cosKey        string
	cosAuth       string
	cosToken      string
	zipEntries    []string
	zipUTF8Flags  int
	deployStatus  []string // 依次返回的部署状态
	createdParams map[string]any
	deployments   []map[string]any // 设置后 DescribePagesDeployments 直接返回它
}

func (f *fakeEdgeOne) apiHandler(t *testing.T, accept bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		reply := func(resp any) {
			_ = json.NewEncoder(w).Encode(map[string]any{"Code": 0, "Message": "ok", "Data": map[string]any{"Response": resp}})
		}
		if !accept || r.Header.Get("Authorization") != "Bearer eo-token" {
			_ = json.NewEncoder(w).Encode(map[string]any{"Code": 401, "Message": "invalid token", "Data": map[string]any{}})
			return
		}
		f.requests = append(f.requests, body)
		switch body["Action"] {
		case "DescribePagesProjects":
			var ps []any
			if f.project != nil {
				ps = append(ps, f.project)
			}
			reply(map[string]any{"Projects": ps})
		case "CreatePagesProject":
			f.createdParams = body
			f.project = &edgeoneProject{ProjectID: "pid-1", Name: body["Name"].(string), Provider: "Upload", Area: body["Area"].(string), PresetDomain: "my-blog-abc.edgeone.app"}
			reply(map[string]any{"ProjectId": "pid-1"})
		case "DescribePagesCosTempToken":
			reply(map[string]any{"Bucket": "bkt-1250000000", "Region": "ap-guangzhou", "TargetPath": "upload/pid-1/123",
				"Credentials": map[string]string{"TmpSecretId": "sid", "TmpSecretKey": "skey", "Token": "sts"}})
		case "CreatePagesDeployment":
			reply(map[string]any{"DeploymentId": "dep-1"})
		case "DescribePagesDeployments":
			if f.deployments != nil {
				reply(map[string]any{"Deployments": f.deployments})
				return
			}
			st := f.deployStatus[0]
			if len(f.deployStatus) > 1 {
				f.deployStatus = f.deployStatus[1:]
			}
			reply(map[string]any{"Deployments": []map[string]string{{"DeploymentId": "other", "Status": "Failed"}, {"DeploymentId": "dep-1", "Status": st}}})
		default:
			t.Errorf("意外的接口 %v", body["Action"])
		}
	}
}

func (f *fakeEdgeOne) cosHandler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.Method != http.MethodPut {
			t.Errorf("COS 应使用 PUT 上传，实际 %s", r.Method)
		}
		f.cosKey = r.URL.Path
		f.cosAuth = r.Header.Get("Authorization")
		f.cosToken = r.Header.Get("x-cos-security-token")
		raw, _ := io.ReadAll(r.Body)
		zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
		if err != nil {
			t.Errorf("上传的不是有效 zip: %v", err)
			return
		}
		for _, zf := range zr.File {
			f.zipEntries = append(f.zipEntries, zf.Name)
			if zf.Flags&0x800 != 0 {
				f.zipUTF8Flags++
			}
		}
	}
}

// newTestEdgeOne 中国站拒绝令牌、国际站接受（验证按站点自动切换）。
func newTestEdgeOne(t *testing.T, f *fakeEdgeOne) *EdgeOneProvider {
	china := httptest.NewServer(f.apiHandler(t, false))
	intl := httptest.NewServer(f.apiHandler(t, true))
	cos := httptest.NewServer(f.cosHandler(t))
	t.Cleanup(func() { china.Close(); intl.Close(); cos.Close() })
	p := NewEdgeOneProvider("")
	p.apiBases = []string{china.URL + "/v1", intl.URL + "/v1"}
	p.cosHost = func(string, string) string { return cos.URL }
	p.pollEvery = time.Millisecond
	return p
}

func TestEdgeOneDeployCreatesProjectAndDeploysZip(t *testing.T) {
	site := writeSite(t, map[string]string{"index.html": "home", "post/a/index.html": "a", "images/图层 2.png": "png"})
	f := &fakeEdgeOne{deployStatus: []string{"Pending", "Process", "Success"}}
	p := newTestEdgeOne(t, f)

	var logs []string
	setting := platformSetting("edgeone", map[string]any{"repository": "my-blog", "token": "eo-token"})
	if err := p.Deploy(context.Background(), site, setting, func(m string) { logs = append(logs, m) }); err != nil {
		t.Fatalf("Deploy 失败: %v", err)
	}

	if f.createdParams["Provider"] != "Upload" || f.createdParams["Area"] != EdgeOneAreaOverseas || f.createdParams["Source"] != edgeoneSource {
		t.Errorf("创建项目参数不对（默认应为不含中国大陆的直接上传项目）: %v", f.createdParams)
	}
	if f.cosKey != "/upload/pid-1/123/site.zip" {
		t.Errorf("COS 对象路径不对: %s", f.cosKey)
	}
	if f.cosToken != "sts" || !strings.HasPrefix(f.cosAuth, "q-sign-algorithm=sha1&q-ak=sid&") {
		t.Errorf("COS 签名或临时令牌缺失: auth=%q token=%q", f.cosAuth, f.cosToken)
	}
	if len(f.zipEntries) != 3 || !slices.Contains(f.zipEntries, "images/图层 2.png") {
		t.Errorf("zip 内容不对: %v", f.zipEntries)
	}
	if f.zipUTF8Flags != 0 {
		t.Errorf("EdgeOne 的 zip 不能带 UTF-8 文件名标记（会被它解坏），实际 %d 个条目带了", f.zipUTF8Flags)
	}
	var dep map[string]any
	for _, r := range f.requests {
		if r["Action"] == "CreatePagesDeployment" {
			dep = r
		}
	}
	if dep["DistType"] != "Zip" || dep["TempBucketPath"] != "upload/pid-1/123/site.zip" || dep["Env"] != "Production" || dep["ProjectId"] != "pid-1" {
		t.Errorf("创建部署参数不对: %v", dep)
	}
	if !strings.Contains(strings.Join(logs, "\n"), "https://my-blog-abc.edgeone.app") {
		t.Errorf("日志应给出可访问网址: %v", logs)
	}
}

func TestEdgeOneDeployReportsFailedStatus(t *testing.T) {
	site := writeSite(t, map[string]string{"index.html": "home"})
	f := &fakeEdgeOne{project: &edgeoneProject{ProjectID: "pid-1", Name: "my-blog", Provider: "Upload"}, deployStatus: []string{"Failed"}}
	p := newTestEdgeOne(t, f)
	err := p.Deploy(context.Background(), site, platformSetting("edgeone", map[string]any{"repository": "my-blog", "token": "eo-token"}), func(string) {})
	if err == nil || !strings.Contains(err.Error(), "Failed") {
		t.Fatalf("部署失败状态应报错，实际 %v", err)
	}
}

func TestEdgeOneRejectsGitProject(t *testing.T) {
	site := writeSite(t, map[string]string{"index.html": "home"})
	f := &fakeEdgeOne{project: &edgeoneProject{ProjectID: "pid-1", Name: "my-blog", Provider: "Github"}}
	p := newTestEdgeOne(t, f)
	err := p.Deploy(context.Background(), site, platformSetting("edgeone", map[string]any{"repository": "my-blog", "token": "eo-token"}), func(string) {})
	if err == nil || !strings.Contains(err.Error(), "Git") {
		t.Fatalf("同名 Git 项目应提示换名，实际 %v", err)
	}
}

func TestEdgeOneInvalidToken(t *testing.T) {
	f := &fakeEdgeOne{}
	p := newTestEdgeOne(t, f)
	_, err := p.CheckConnection(context.Background(), platformSetting("edgeone", map[string]any{"repository": "my-blog", "token": "wrong"}))
	if err == nil || !strings.Contains(err.Error(), "令牌无效") {
		t.Fatalf("两个站点都拒绝时应提示令牌无效，实际 %v", err)
	}
}

func TestEdgeOneSiteURL(t *testing.T) {
	china := "https://pages-api.cloud.tencent.com/v1"
	intl := "https://pages-api.edgeone.ai/v1"
	cases := []struct {
		name string
		pr   edgeoneProject
		base string
		want string
	}{
		{"已生效的自定义域名优先", edgeoneProject{PresetDomain: "p.edgeone.app", Area: "global", CustomDomains: []struct {
			Domain string `json:"Domain"`
			Status string `json:"Status"`
		}{{"blog.example.com", "Pass"}}}, china, "https://blog.example.com"},
		{"中国站含大陆区域的默认域名不可直接访问", edgeoneProject{PresetDomain: "p.edgeone.app", Area: "global"}, china, ""},
		{"中国站不含大陆区域可直接访问", edgeoneProject{PresetDomain: "p.edgeone.app", Area: "overseas"}, china, "https://p.edgeone.app"},
		{"国际站可直接访问", edgeoneProject{PresetDomain: "p.edgeone.app", Area: "global"}, intl, "https://p.edgeone.app"},
	}
	for _, c := range cases {
		if got := c.pr.siteURL(c.base); got != c.want {
			t.Errorf("%s: 得到 %q，期望 %q", c.name, got, c.want)
		}
	}
}

func TestCOSAuthorizationShape(t *testing.T) {
	now := time.Unix(1_700_000_060, 0)
	auth := cosAuthorization("PUT", "/a/b.zip", "bkt.cos.accelerate.myqcloud.com", 10, "sid", "skey", now)
	for _, part := range []string{"q-sign-algorithm=sha1", "q-ak=sid", "q-sign-time=1700000000;1700003600", "q-header-list=content-length;host", "q-url-param-list=&"} {
		if !strings.Contains(auth, part) {
			t.Errorf("签名缺少 %s：%s", part, auth)
		}
	}
	// 签名是确定性的：同样输入得到同样结果
	if auth != cosAuthorization("PUT", "/a/b.zip", "bkt.cos.accelerate.myqcloud.com", 10, "sid", "skey", now) {
		t.Errorf("同样输入的签名应一致")
	}
}

// 接口连不上时不能报「登录已失效」：用户会去重新授权，而真正的问题是网络。
func TestEdgeOneUnreachableIsNotReportedAsLoginExpired(t *testing.T) {
	f := &fakeEdgeOne{}
	china := httptest.NewServer(f.apiHandler(t, false))
	t.Cleanup(china.Close)
	dead := httptest.NewServer(nil)
	deadURL := dead.URL
	dead.Close()

	p := NewEdgeOneProvider("")
	p.apiBases = []string{china.URL + "/v1", deadURL + "/v1"}
	_, err := p.resolveBase(context.Background(), "eo-token")
	if err == nil || strings.Contains(err.Error(), "登录已失效") || !strings.Contains(err.Error(), "网络") {
		t.Fatalf("网络故障应报网络问题，实际: %v", err)
	}

	// 两个站点都明确拒绝令牌时才是登录失效
	intlReject := httptest.NewServer(f.apiHandler(t, false))
	t.Cleanup(intlReject.Close)
	p.apiBases = []string{china.URL + "/v1", intlReject.URL + "/v1"}
	if _, err := p.resolveBase(context.Background(), "eo-token"); err == nil || !strings.Contains(err.Error(), "登录已失效") {
		t.Fatalf("令牌被拒应报登录失效，实际: %v", err)
	}
}
