package deploy

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gridea-pro/backend/internal/agentsearch"
)

func searchSite(t *testing.T) string {
	t.Helper()
	return writeSite(t, map[string]string{"index.html": "home", "CNAME": "example.org", agentsearch.Index: `{"documents":[]}`, agentsearch.Function: agentsearch.Source()})
}

func TestSearchDeployments(t *testing.T) {
	site := searchSite(t)
	logger := func(string) {}
	cf := &fakeCloudflare{uploaded: map[string]string{}}
	worker := newTestCloudflare(t, cf)
	cfg := platformSetting("cloudflare", map[string]any{"accountId": "acc1", "repository": "my-blog", "token": "tok"})
	if err := worker.Deploy(t.Context(), site, cfg, logger); err != nil {
		t.Fatal(err)
	}
	if cf.metadata["main_module"] != "worker.js" || cf.module != agentsearch.Worker() || len(cf.manifest) != 2 || cf.manifest["/"+agentsearch.Index] == nil {
		t.Fatal("Worker 应包含模块、索引和首页")
	}
	config := cf.metadata["assets"].(map[string]any)["config"].(map[string]any)
	if !slices.Equal(config["run_worker_first"].([]any), []any{"/.well-known/search", "/.well-known/search/"}) {
		t.Fatal("导航请求必须优先交给搜索函数")
	}
	binding := cf.metadata["bindings"].([]any)[0].(map[string]any)
	if binding["type"] != "assets" || binding["name"] != "ASSETS" {
		t.Fatalf("静态绑定 %v", binding)
	}
	eo := &fakeEdgeOne{deployStatus: []string{"Success"}}
	edge := newTestEdgeOne(t, eo)
	cfg = platformSetting("edgeone", map[string]any{"repository": "my-blog", "token": "eo-token"})
	if err := edge.Deploy(t.Context(), site, cfg, logger); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(eo.zipEntries, agentsearch.EdgeFunction) || slices.Contains(eo.zipEntries, agentsearch.Function) || !slices.Contains(eo.zipEntries, agentsearch.Index) {
		t.Fatalf("EdgeOne 压缩包不正确 %v", eo.zipEntries)
	}
	for _, tc := range []struct{ target, fn string }{{"cloudflare-pages", agentsearch.Function}, {"edgeone", agentsearch.EdgeFunction}, {"cloudflare-workers", "worker.js"}} {
		t.Run(tc.target, func(t *testing.T) {
			dst := filepath.Join(t.TempDir(), "project")
			if err := ExportPages(t.Context(), site, dst, tc.target); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(filepath.Join(dst, tc.fn))
			if err != nil || !strings.Contains(string(data), agentsearch.Source()) {
				t.Fatalf("缺少函数 %v", err)
			}
			if _, err := os.Stat(filepath.Join(dst, "public", agentsearch.Index)); err != nil {
				t.Fatal(err)
			}
			for _, f := range []string{"CNAME", agentsearch.Function, agentsearch.EdgeFunction} {
				if _, err := os.Stat(filepath.Join(dst, "public", f)); !os.IsNotExist(err) {
					t.Errorf("静态资源不应包含 %s", f)
				}
			}
			if err := ExportPages(t.Context(), site, dst, tc.target); err == nil {
				t.Fatal("不能覆盖已有目录")
			}
		})
	}
	if _, err := os.Stat(filepath.Join(site, agentsearch.Function)); err != nil {
		t.Fatal("共享渲染目录被改写")
	}
}

func TestSearchDeploymentGuards(t *testing.T) {
	for _, tc := range []map[string]string{
		{agentsearch.Function: "custom", agentsearch.Index: "{}"},
		{agentsearch.Function: agentsearch.Source()},
		{agentsearch.Function: agentsearch.Source(), agentsearch.Index: "{}", agentsearch.EdgeFunction: "custom"},
	} {
		if _, err := edgeOneSiteFiles(writeSite(t, tc)); err == nil {
			t.Fatal("不应覆盖自定义函数或漏发索引")
		}
	}
}

func TestExportStaticSite(t *testing.T) {
	site := writeSite(t, map[string]string{"index.html": "home"})
	for _, target := range []string{"cloudflare-pages", "cloudflare-workers", "edgeone"} {
		t.Run(target, func(t *testing.T) {
			if err := ExportPages(t.Context(), site, filepath.Join(site, "nested"), target); err == nil {
				t.Fatal("不能把站点导出到自身目录内")
			}
			dst := filepath.Join(t.TempDir(), "new")
			if err := ExportPages(t.Context(), site, dst, target); err != nil {
				t.Fatal(err)
			}
			for _, f := range []string{agentsearch.Function, agentsearch.EdgeFunction, "worker.js"} {
				if _, err := os.Stat(filepath.Join(dst, f)); !os.IsNotExist(err) {
					t.Errorf("关闭搜索时不应该生成 %s", f)
				}
			}
		})
	}
}

func TestEdgeOneSearchWithCustomData(t *testing.T) {
	const data = "edge-functions/blog-data/[[path]].js"
	site := writeSite(t, map[string]string{agentsearch.Function: agentsearch.Source(), agentsearch.Index: "{}", data: "export function onRequest() {}"})
	files, err := edgeOneSiteFiles(site)
	if err != nil || !hasSiteFile(files, data) || !hasSiteFile(files, agentsearch.EdgeFunction) {
		t.Fatalf("独立数据函数与搜索应当共存 %v", err)
	}
}
