//go:build livedeploy

package deploy

// 真实平台发布测试：会在你的账号里创建 / 更新项目，默认不编译。
// 用法（只设置要测的平台）：
//
//	GRIDEA_LIVE_CF_TOKEN=... [GRIDEA_LIVE_CF_ACCOUNT=...] \
//	GRIDEA_LIVE_ESA_AK=... GRIDEA_LIVE_ESA_SK=... \
//	GRIDEA_LIVE_EDGEONE_TOKEN=... \
//	GRIDEA_LIVE_PROJECT=gridea-live-test \
//	go test -tags livedeploy -run Live -v ./backend/internal/deploy/
//
// 每个平台先测连接、再发布一个两页的小站点、最后用 HTTP 访问默认网址核对内容。

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"strings"
	"testing"
	"time"
)

func liveProject(t *testing.T) string {
	if p := os.Getenv("GRIDEA_LIVE_PROJECT"); p != "" {
		return p
	}
	return "gridea-live-test"
}

func liveSite(t *testing.T, marker string) string {
	return writeSite(t, map[string]string{
		"index.html":            "<!doctype html><title>Gridea live</title><p>" + marker + "</p>",
		"post/hello/index.html": "<!doctype html><p>hello " + marker + "</p>",
		"404.html":              "<!doctype html><p>not found " + marker + "</p>",
		"assets/site.css":       "body{margin:0}", // 内容固定：再次发布时应跳过上传
	})
}

// liveClient 保存 Cookie：ESA 预览链接靠首次访问写入的 Cookie 授权后续请求。
var liveClient = func() *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar, Timeout: 30 * time.Second}
}()

func liveFetchUntil(t *testing.T, url, want string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Minute)
	var last string
	for time.Now().Before(deadline) {
		resp, err := liveClient.Get(url)
		if err == nil {
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			last = fmt.Sprintf("HTTP %d %s", resp.StatusCode, strings.TrimSpace(string(body)))
			if strings.Contains(string(body), want) {
				t.Logf("✅ %s → %s", url, last)
				return
			}
		} else {
			last = err.Error()
		}
		time.Sleep(10 * time.Second)
	}
	t.Errorf("%s 三分钟内没有出现 %q，最后一次：%s", url, want, last)
}

func runLive(t *testing.T, p interface {
	Provider
	ConnectionChecker
}, platform string, cfg map[string]any) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	setting := platformSetting(platform, cfg)
	logger := func(m string) { t.Log(m) }

	info, err := p.CheckConnection(ctx, setting)
	if err != nil {
		t.Fatalf("测试连接失败: %v", err)
	}
	t.Logf("测试连接成功，默认网址: %q", info.SiteURL)

	marker := fmt.Sprintf("live-%d", time.Now().Unix())
	if err := p.Deploy(ctx, liveSite(t, marker), setting, logger); err != nil {
		t.Fatalf("发布失败: %v", err)
	}
	info, err = p.CheckConnection(ctx, setting)
	if err != nil {
		t.Fatalf("发布后测试连接失败: %v", err)
	}
	base, query := info.SiteURL, ""
	if esa, ok := p.(*ESAProvider); ok && base == "" {
		// ESA 默认域名只能带临时令牌访问，用预览链接核对内容
		cfg, _ := esa.configFrom(setting)
		ep, _ := esa.resolveEndpoint(ctx, cfg)
		r, _ := esa.getRoutine(ctx, cfg, ep)
		preview := esa.previewURL(ctx, cfg, ep, r)
		if i := strings.Index(preview, "/?"); i > 0 {
			base, query = preview[:i], preview[i+1:]
		}
	}
	if base == "" {
		t.Logf("平台没有可直接访问的网址，跳过访问核对")
		return
	}
	// 带令牌的预览链接只需访问一次，之后靠 Cookie
	liveFetchUntil(t, base+"/"+query, marker)
	liveFetchUntil(t, base+"/post/hello/", "hello "+marker)
	liveFetchUntil(t, base+"/no-such-page", "not found "+marker)
}

func TestLiveCloudflare(t *testing.T) {
	token := os.Getenv("GRIDEA_LIVE_CF_TOKEN")
	if token == "" {
		t.Skip("未设置 GRIDEA_LIVE_CF_TOKEN")
	}
	runLive(t, NewCloudflareProvider(""), "cloudflare", map[string]any{
		"token": token, "accountId": os.Getenv("GRIDEA_LIVE_CF_ACCOUNT"), "repository": liveProject(t),
	})
}

func TestLiveESA(t *testing.T) {
	ak, sk := os.Getenv("GRIDEA_LIVE_ESA_AK"), os.Getenv("GRIDEA_LIVE_ESA_SK")
	if ak == "" || sk == "" {
		t.Skip("未设置 GRIDEA_LIVE_ESA_AK / GRIDEA_LIVE_ESA_SK")
	}
	cfgMap := map[string]any{"accessKeyId": ak, "accessKeySecret": sk, "repository": liveProject(t)}
	p := NewESAProvider("")
	runLive(t, p, "esa", cfgMap)

	// 旧版本清理依赖 CreateTime 的格式，核对真实接口返回的时间能被解析
	cfg, _ := p.configFrom(platformSetting("esa", cfgMap))
	ep, _ := p.resolveEndpoint(context.Background(), cfg)
	var list struct {
		CodeVersions []struct {
			CodeVersion string `json:"CodeVersion"`
			Status      string `json:"Status"`
			CreateTime  string `json:"CreateTime"`
		} `json:"CodeVersions"`
	}
	if err := cfg.client.call(context.Background(), ep, "ListRoutineCodeVersions", map[string]string{"Name": cfg.name, "PageNumber": "1", "PageSize": "100"}, &list); err != nil {
		t.Fatalf("列出版本失败: %v", err)
	}
	for _, v := range list.CodeVersions {
		if _, err := time.Parse(time.RFC3339, v.CreateTime); err != nil {
			t.Errorf("版本 %s 的 CreateTime %q 无法按 RFC3339 解析", v.CodeVersion, v.CreateTime)
		}
		t.Logf("版本 %s 状态 %s 创建于 %s", v.CodeVersion, v.Status, v.CreateTime)
	}
}

func TestLiveEdgeOne(t *testing.T) {
	token := os.Getenv("GRIDEA_LIVE_EDGEONE_TOKEN")
	if token == "" {
		t.Skip("未设置 GRIDEA_LIVE_EDGEONE_TOKEN")
	}
	runLive(t, NewEdgeOneProvider(""), "edgeone", map[string]any{
		"token": token, "repository": liveProject(t), "area": os.Getenv("GRIDEA_LIVE_EDGEONE_AREA"),
	})
}

// TestLiveDeployDir 把一个已生成好的整站目录发布到平台（用于用真实博客做验收），只发布不核对。
// GRIDEA_LIVE_DIR_CLOUDFLARE / GRIDEA_LIVE_DIR_ESA / GRIDEA_LIVE_DIR_EDGEONE 指定各平台要发布的目录。
func TestLiveDeployDir(t *testing.T) {
	type target struct {
		dirEnv   string
		platform string
		provider Provider
		cfg      map[string]any
	}
	targets := []target{
		{"GRIDEA_LIVE_DIR_CLOUDFLARE", "cloudflare", NewCloudflareProvider(""), map[string]any{
			"token": os.Getenv("GRIDEA_LIVE_CF_TOKEN"), "accountId": os.Getenv("GRIDEA_LIVE_CF_ACCOUNT"), "repository": liveProject(t)}},
		{"GRIDEA_LIVE_DIR_ESA", "esa", NewESAProvider(""), map[string]any{
			"accessKeyId": os.Getenv("GRIDEA_LIVE_ESA_AK"), "accessKeySecret": os.Getenv("GRIDEA_LIVE_ESA_SK"), "repository": liveProject(t)}},
		{"GRIDEA_LIVE_DIR_EDGEONE", "edgeone", NewEdgeOneProvider(""), map[string]any{
			"token": os.Getenv("GRIDEA_LIVE_EDGEONE_TOKEN"), "repository": liveProject(t)}},
	}
	for _, tg := range targets {
		dir := os.Getenv(tg.dirEnv)
		if dir == "" {
			continue
		}
		t.Run(tg.platform, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
			defer cancel()
			start := time.Now()
			if err := tg.provider.Deploy(ctx, dir, platformSetting(tg.platform, tg.cfg), func(m string) { t.Log(m) }); err != nil {
				t.Fatalf("发布失败: %v", err)
			}
			t.Logf("用时 %s", time.Since(start).Round(time.Second))
		})
	}
}
