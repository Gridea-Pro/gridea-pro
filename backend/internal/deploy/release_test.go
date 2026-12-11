package deploy

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSiteContentHashFollowsContentOnly(t *testing.T) {
	site := writeSite(t, map[string]string{"index.html": "home", "a/b.css": "x"})
	h1, err := SiteContentHash(site)
	if err != nil {
		t.Fatal(err)
	}
	// 修改时间、根目录 CNAME、.DS_Store 都不影响指纹
	later := time.Now().Add(time.Hour)
	_ = os.Chtimes(filepath.Join(site, "index.html"), later, later)
	_ = os.WriteFile(filepath.Join(site, "CNAME"), []byte("example.com"), 0o644)
	_ = os.WriteFile(filepath.Join(site, ".DS_Store"), []byte("junk"), 0o644)
	if h2, _ := SiteContentHash(site); h2 != h1 {
		t.Error("只改了修改时间、CNAME 或 .DS_Store，指纹不应变化")
	}
	_ = os.WriteFile(filepath.Join(site, "a/b.css"), []byte("y"), 0o644)
	if h3, _ := SiteContentHash(site); h3 == h1 {
		t.Error("文件内容变化后指纹应改变")
	}
	_ = os.WriteFile(filepath.Join(site, "a/b.css"), []byte("x"), 0o644)
	_ = os.Rename(filepath.Join(site, "a/b.css"), filepath.Join(site, "a/c.css"))
	if h4, _ := SiteContentHash(site); h4 == h1 {
		t.Error("文件改名后指纹应改变")
	}
}

func TestReleaseFingerprintIncludesCustomDomain(t *testing.T) {
	a := ReleaseFingerprint("h", platformSetting("esa", map[string]any{"cname": "a.example.com"}))
	b := ReleaseFingerprint("h", platformSetting("esa", map[string]any{"cname": "b.example.com"}))
	if a == b {
		t.Error("自定义域名不同，指纹应不同（换域名后要重新绑定，不能跳过）")
	}
}

func TestReleaseRecordRoundTripAndMatch(t *testing.T) {
	dir := t.TempDir()
	if r := LoadReleaseRecord(dir, "esa:x"); r.Matches("", "") || r.Matches("fp", "v1") {
		t.Error("没有记录时不应命中")
	}
	if err := SaveReleaseRecord(dir, ReleaseRecord{Target: "esa:x", Fingerprint: "fp", ReleaseID: "v1"}); err != nil {
		t.Fatal(err)
	}
	r := LoadReleaseRecord(dir, "esa:x")
	if !r.Matches("fp", "v1") {
		t.Error("指纹与线上版本都一致时应命中")
	}
	if r.Matches("fp", "v2") {
		t.Error("线上版本被别处更新过时不应命中")
	}
	if r.Matches("fp2", "v1") {
		t.Error("内容变化时不应命中")
	}
	if LoadReleaseRecord(dir, "edgeone:y").Matches("fp", "v1") {
		t.Error("不同目标的记录不能串用")
	}
}

func TestESALiveRelease(t *testing.T) {
	f := &fakeESA{}
	p := newTestESA(t, f)
	setting := platformSetting("esa", esaSetting(nil))
	target, id, err := p.LiveRelease(context.Background(), setting)
	if err != nil || target == "" || id != "" {
		t.Fatalf("项目不存在时应返回目标且线上编号为空，实际 %q %q %v", target, id, err)
	}
	f.routineExist = true
	target2, id, err := p.LiveRelease(context.Background(), setting)
	if err != nil || id != "v-live" || target2 != target {
		t.Fatalf("应返回生产环境版本 v-live，实际 %q %q %v", target2, id, err)
	}
	for _, a := range f.actions {
		if strings.HasPrefix(a, "Create") || strings.HasPrefix(a, "Delete") || strings.HasPrefix(a, "Update") {
			t.Errorf("LiveRelease 不应调用写接口 %s", a)
		}
	}
}

func TestEdgeOneLiveRelease(t *testing.T) {
	f := &fakeEdgeOne{}
	p := newTestEdgeOne(t, f)
	setting := platformSetting("edgeone", map[string]any{"token": "eo-token", "repository": "my-blog"})
	_, id, err := p.LiveRelease(context.Background(), setting)
	if err != nil || id != "" {
		t.Fatalf("项目不存在时线上编号应为空，实际 %q %v", id, err)
	}
	f.project = &edgeoneProject{ProjectID: "pid-1", Name: "my-blog", Provider: "Upload"}
	f.deployments = []map[string]any{
		{"DeploymentId": "preview-1", "Status": "Success", "Env": "Preview", "UsedInProd": false},
		{"DeploymentId": "failed-1", "Status": "Failed", "Env": "Production", "UsedInProd": false},
		{"DeploymentId": "dep-live", "Status": "Success", "Env": "Production", "UsedInProd": true},
	}
	_, id, err = p.LiveRelease(context.Background(), setting)
	if err != nil || id != "pid-1/dep-live" {
		t.Fatalf("应返回生产环境生效中的部署，实际 %q %v", id, err)
	}
	for _, r := range f.requests {
		if a, _ := r["Action"].(string); strings.HasPrefix(a, "Create") || strings.HasPrefix(a, "Modify") || strings.HasPrefix(a, "Delete") {
			t.Errorf("LiveRelease 不应调用写接口 %s", a)
		}
	}
}
