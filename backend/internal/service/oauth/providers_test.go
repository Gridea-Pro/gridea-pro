package oauth

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestPKCEAuthURLAndExchange(t *testing.T) {
	verifier, err := NewPKCEVerifier()
	if err != nil {
		t.Fatal(err)
	}
	if len(verifier) < 43 {
		t.Fatalf("verifier 太短: %d", len(verifier))
	}

	var got url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		got = r.PostForm
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"a1","refresh_token":"r1","expires_in":3599,"token_type":"bearer"}`))
	}))
	defer srv.Close()

	p := &Provider{ID: "cf", AuthURL: "https://auth.example/oauth2/auth", TokenURL: srv.URL, ClientID: "cid", PKCE: true,
		Scopes: []string{"a.read", "offline_access"}}
	authURL, _ := url.Parse(p.BuildAuthURL("http://127.0.0.1:1/cb", "st", verifier))
	q := authURL.Query()
	sum := sha256.Sum256([]byte(verifier))
	if q.Get("code_challenge") != base64.RawURLEncoding.EncodeToString(sum[:]) || q.Get("code_challenge_method") != "S256" {
		t.Fatalf("PKCE 参数不对: %v", q)
	}
	if q.Get("scope") != "a.read offline_access" || q.Get("client_id") != "cid" || q.Get("state") != "st" {
		t.Fatalf("授权参数不对: %v", q)
	}

	tr, err := p.ExchangeCode(http.DefaultClient, "code1", "http://127.0.0.1:1/cb", verifier)
	if err != nil {
		t.Fatal(err)
	}
	if got.Get("code_verifier") != verifier || got.Has("client_secret") {
		t.Fatalf("PKCE 换令牌不应带 client_secret，且必须带 code_verifier: %v", got)
	}
	if tr.AccessToken != "a1" || tr.RefreshToken != "r1" || tr.ExpiresIn != 3599 {
		t.Fatalf("解析令牌响应不对: %+v", tr)
	}
}

func TestNonPKCEExchangeKeepsClientSecret(t *testing.T) {
	var got url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		got = r.PostForm
		_, _ = w.Write([]byte(`access_token=gh1&token_type=bearer`))
	}))
	defer srv.Close()
	p := &Provider{TokenURL: srv.URL, ClientID: "cid", ClientSecret: "sec"}
	if !strings.Contains(p.BuildAuthURL("http://x/cb", "s", ""), "client_id=cid") {
		t.Fatal("授权地址缺 client_id")
	}
	if strings.Contains(p.BuildAuthURL("http://x/cb", "s", ""), "code_challenge") {
		t.Fatal("非 PKCE 平台不应带 code_challenge")
	}
	tr, err := p.ExchangeCode(http.DefaultClient, "c", "http://x/cb", "")
	if err != nil || tr.AccessToken != "gh1" {
		t.Fatalf("form 格式响应解析失败: %v %+v", err, tr)
	}
	if got.Get("client_secret") != "sec" || got.Has("code_verifier") {
		t.Fatalf("非 PKCE 应带 client_secret: %v", got)
	}
}

func TestRefreshInvalidGrantIsTokenError(t *testing.T) {
	var got url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		got = r.PostForm
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"token revoked"}`))
	}))
	defer srv.Close()
	p := &Provider{TokenURL: srv.URL, ClientID: "cid", PKCE: true}
	_, err := p.Refresh(http.DefaultClient, "r-old")
	var te *TokenError
	if !errors.As(err, &te) || te.Code != "invalid_grant" {
		t.Fatalf("应返回 invalid_grant 的 TokenError，实际 %v", err)
	}
	if got.Get("grant_type") != "refresh_token" || got.Get("refresh_token") != "r-old" || got.Has("client_secret") {
		t.Fatalf("续期请求参数不对: %v", got)
	}
}

func TestIsOAuthConfigured(t *testing.T) {
	if !IsOAuthConfigured(EdgeOneProviderID) || !IsOAuthSupported(EdgeOneProviderID) {
		t.Fatal("EdgeOne 走浏览器登录，应始终可用")
	}
	// Cloudflare 走 PKCE，只要有 client ID 就可用
	if !IsOAuthConfigured("cloudflare") {
		t.Fatal("Cloudflare 有内置 client ID，应可用")
	}
	if IsOAuthConfigured("esa") {
		t.Fatal("ESA 不支持授权登录")
	}
}
