package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gridea-pro/backend/internal/config"
	"gridea-pro/backend/internal/service/credential"
	"gridea-pro/backend/internal/service/oauth"

	"github.com/zalando/go-keyring"
)

// newTestOAuthService 用内存 Keychain 和临时 HOME 下的应用配置，不碰真实凭证
func newTestOAuthService(t *testing.T) (*OAuthService, *credential.Service, *config.ConfigManager) {
	t.Helper()
	keyring.MockInit()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	cm, err := config.NewConfigManager()
	if err != nil {
		t.Fatal(err)
	}
	cred := credential.New(home)
	return NewOAuthService(cred, cm, nil), cred, cm
}

// withCloudflareTokenURL 把 Cloudflare 的令牌接口指向假服务
func withCloudflareTokenURL(t *testing.T, h http.HandlerFunc) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	p := oauth.Providers["cloudflare"]
	old := p.TokenURL
	p.TokenURL = srv.URL
	t.Cleanup(func() { p.TokenURL = old })
}

func TestCloudflareTokenRefreshedBeforeExpiry(t *testing.T) {
	svc, cred, cm := newTestOAuthService(t)
	var calls atomic.Int32
	withCloudflareTokenURL(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_ = r.ParseForm()
		if r.PostForm.Get("refresh_token") != "r1" {
			t.Errorf("应使用已保存的刷新令牌，实际 %q", r.PostForm.Get("refresh_token"))
		}
		_, _ = w.Write([]byte(`{"access_token":"a2","refresh_token":"r2","expires_in":3600}`))
	})
	mustOK(t, cred.Set("cloudflare:token", "a1"))
	mustOK(t, cred.Set("cloudflare:"+oauthRefreshField, "r1"))
	mustOK(t, cm.SavePlatformMeta("cloudflare", config.PlatformMeta{ConnectedVia: "oauth", Username: "u", TokenExpiresAt: time.Now().Add(2 * time.Minute).Unix()}))

	if got := svc.GetCredential("cloudflare", "token"); got != "a2" {
		t.Fatalf("快过期时应先续期，拿到 %q", got)
	}
	if cred.Get("cloudflare:"+oauthRefreshField) != "r2" {
		t.Fatal("轮换后的刷新令牌没保存")
	}
	meta := cm.GetPlatformMeta("cloudflare")
	if meta.Username != "u" || time.Until(time.Unix(meta.TokenExpiresAt, 0)) < 50*time.Minute {
		t.Fatalf("续期后元信息不对: %+v", meta)
	}
	// 还很新鲜时不再续期
	if creds := svc.GetAllCredentials(); creds["cloudflare:token"] != "a2" || calls.Load() != 1 {
		t.Fatalf("不该重复续期: calls=%d creds=%v", calls.Load(), creds["cloudflare:token"])
	}
}

func TestCloudflareRefreshInvalidGrantStopsRetrying(t *testing.T) {
	svc, cred, cm := newTestOAuthService(t)
	var calls atomic.Int32
	withCloudflareTokenURL(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
	})
	mustOK(t, cred.Set("cloudflare:token", "a1"))
	mustOK(t, cred.Set("cloudflare:"+oauthRefreshField, "r1"))
	mustOK(t, cm.SavePlatformMeta("cloudflare", config.PlatformMeta{ConnectedVia: "oauth", TokenExpiresAt: time.Now().Add(-time.Minute).Unix()}))

	if got := svc.GetCredential("cloudflare", "token"); got != "a1" {
		t.Fatalf("续期失败应保留旧令牌，拿到 %q", got)
	}
	svc.GetCredential("cloudflare", "token")
	if calls.Load() != 1 {
		t.Fatalf("刷新令牌失效后不应反复重试，调用了 %d 次", calls.Load())
	}
	if cred.Has("cloudflare:" + oauthRefreshField) {
		t.Fatal("失效的刷新令牌应清除")
	}
	if meta := cm.GetPlatformMeta("cloudflare"); meta.ConnectedVia != "oauth" {
		t.Fatalf("续期失败不应改变连接方式: %+v", meta)
	}
}

func TestManualTokenOverridesOAuth(t *testing.T) {
	svc, cred, cm := newTestOAuthService(t)
	mustOK(t, cred.Set("cloudflare:token", "a1"))
	mustOK(t, cred.Set("cloudflare:"+oauthRefreshField, "r1"))
	mustOK(t, cm.SavePlatformMeta("cloudflare", config.PlatformMeta{ConnectedVia: "oauth", TokenExpiresAt: time.Now().Add(time.Hour).Unix()}))

	// 回传同一个令牌（保存其他字段时）不改变授权连接
	mustOK(t, svc.SaveManualCredentials(context.Background(), "cloudflare", map[string]string{"token": "a1"}))
	if cm.GetPlatformMeta("cloudflare").ConnectedVia != "oauth" || !cred.Has("cloudflare:"+oauthRefreshField) {
		t.Fatal("同一令牌不应降级为手动配置")
	}

	// 手填新令牌：改为手动配置并停掉续期，避免续期覆盖手填的令牌
	mustOK(t, svc.SaveManualCredentials(context.Background(), "cloudflare", map[string]string{"token": "manual"}))
	meta := cm.GetPlatformMeta("cloudflare")
	if meta.ConnectedVia != "manual" || meta.TokenExpiresAt != 0 {
		t.Fatalf("手填新令牌后应为手动配置: %+v", meta)
	}
	if cred.Has("cloudflare:"+oauthRefreshField) || cred.Get("cloudflare:token") != "manual" {
		t.Fatal("手填新令牌后应清掉刷新令牌并保存新令牌")
	}
}

func TestRevokeClearsRefreshToken(t *testing.T) {
	svc, cred, cm := newTestOAuthService(t)
	var revoked atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		revoked.Store(r.PostForm.Get("token"))
	}))
	defer srv.Close()
	p := oauth.Providers["cloudflare"]
	old := p.RevokeURL
	p.RevokeURL = srv.URL
	defer func() { p.RevokeURL = old }()

	mustOK(t, cred.Set("cloudflare:token", "a1"))
	mustOK(t, cred.Set("cloudflare:"+oauthRefreshField, "r1"))
	mustOK(t, cm.SavePlatformMeta("cloudflare", config.PlatformMeta{ConnectedVia: "oauth"}))

	if err := svc.RevokeToken(context.Background(), "cloudflare"); err != nil {
		t.Fatal(err)
	}
	if revoked.Load() != "r1" {
		t.Fatalf("应通知平台作废刷新令牌，实际 %v", revoked.Load())
	}
	if cred.Has("cloudflare:token") || cred.Has("cloudflare:"+oauthRefreshField) || cm.GetPlatformMeta("cloudflare").ConnectedVia != "" {
		t.Fatal("断开后本地凭证与元信息应全部清除")
	}
}

func TestEdgeOneLoginHandler(t *testing.T) {
	svc, cred, cm := newTestOAuthService(t)
	var events []string
	oldEmit := emitEvent
	emitEvent = func(_ context.Context, name string, _ ...interface{}) { events = append(events, name) }
	defer func() { emitEvent = oldEmit }()

	var exchangedSite string
	h := &edgeoneLoginHandler{
		svc: svc, ctx: context.Background(), lang: "zh-CN", site: oauth.EdgeOneSiteChina, port: 5555, state: "st",
		exchange: func(_ context.Context, _ *http.Client, site, temp string) (oauth.EdgeOneCredential, error) {
			exchangedSite = site
			if temp != "temp" {
				t.Errorf("临时令牌不对: %q", temp)
			}
			return oauth.EdgeOneCredential{Token: "long", ZoneID: "zone-a", ZoneName: "ws"}, nil
		},
	}
	do := func(method, origin, body string, hdr map[string]string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "http://127.0.0.1:5555"+oauth.EdgeOneCallbackPath, strings.NewReader(body))
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	if rec := do(http.MethodOptions, "https://evil.example", "", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("陌生来源预检应拒绝，实际 %d", rec.Code)
	}
	rec := do(http.MethodOptions, "https://edgeone.cloud.tencent.com", "", map[string]string{"Access-Control-Request-Private-Network": "true"})
	if rec.Code != http.StatusNoContent || rec.Header().Get("Access-Control-Allow-Private-Network") != "true" ||
		rec.Header().Get("Access-Control-Allow-Origin") != "https://edgeone.cloud.tencent.com" {
		t.Fatalf("登录页预检应放行并允许私有网络访问: %d %v", rec.Code, rec.Header())
	}
	if rec := do(http.MethodPost, "https://evil.example", `{"token":"temp","state":"st"}`, map[string]string{"Content-Type": "application/json"}); rec.Code != http.StatusForbidden {
		t.Fatalf("陌生来源回传应拒绝，实际 %d", rec.Code)
	}
	if rec := do(http.MethodPost, "https://edgeone.cloud.tencent.com", `{"token":"temp","state":"wrong"}`, map[string]string{"Content-Type": "application/json"}); rec.Code != http.StatusBadRequest {
		t.Fatalf("state 不对应拒绝，实际 %d", rec.Code)
	}
	if cred.Has("edgeone:token") {
		t.Fatal("校验失败不应保存任何凭证")
	}

	rec = do(http.MethodPost, "https://edgeone.cloud.tencent.com", `{"token":"temp","state":"st","region":"global","loginType":"tencent"}`, map[string]string{"Content-Type": "application/json"})
	var resp map[string]any
	mustOK(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	if rec.Code != http.StatusOK || resp["success"] != true {
		t.Fatalf("正常回传应成功: %d %s", rec.Code, rec.Body.String())
	}
	if exchangedSite != oauth.EdgeOneSiteGlobal {
		t.Fatalf("应按登录页回传的站点换令牌，实际 %q", exchangedSite)
	}
	if cred.Get("edgeone:token") != "long" {
		t.Fatal("发布令牌没有保存")
	}
	if meta := cm.GetPlatformMeta("edgeone"); meta.ConnectedVia != "oauth" || meta.Username != "ws" {
		t.Fatalf("元信息不对: %+v", meta)
	}
	<-h.notifyDone
	if len(events) != 1 || events[0] != "oauth:success" {
		t.Fatalf("应通知前端一次成功，实际 %v", events)
	}

	// 页面重复回传只处理第一次
	do(http.MethodPost, "https://edgeone.cloud.tencent.com", `{"token":"temp2","state":"st"}`, map[string]string{"Content-Type": "application/json"})
	if len(events) != 1 {
		t.Fatalf("重复回传不应再次处理: %v", events)
	}
}

// mustOK 准备测试数据的步骤失败时直接终止，免得后面的断言在错误前提下误报。
func mustOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
