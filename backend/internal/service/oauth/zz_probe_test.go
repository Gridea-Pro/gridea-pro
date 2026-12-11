//go:build oauthprobe

package oauth

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"testing"
	"time"
)

const probeDir = "/tmp/gridea-oauth-probe/"

func TestProbeCloudflare(t *testing.T) {
	p := Providers["cloudflare"]
	ln, err := net.Listen("tcp", "127.0.0.1:53685")
	if err != nil {
		t.Fatal(err)
	}
	verifier, _ := NewPKCEVerifier()
	state := "probe-state-123"
	redirect := "http://127.0.0.1:53685/oauth/callback"
	os.WriteFile(probeDir+"cf-auth-url.txt", []byte(p.BuildAuthURL(redirect, state, verifier)), 0600)
	codeCh := make(chan string, 1)
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("error") != "" {
			t.Logf("授权返回错误: %s %s", q.Get("error"), q.Get("error_description"))
			codeCh <- ""
		} else if q.Get("state") == state {
			codeCh <- q.Get("code")
		}
		w.Write([]byte("probe ok"))
	})}
	go srv.Serve(ln)
	defer srv.Close()
	var code string
	select {
	case code = <-codeCh:
	case <-time.After(5 * time.Minute):
		t.Fatal("等待授权超时")
	}
	if code == "" {
		t.Fatal("没有拿到 code")
	}
	client := &http.Client{Timeout: 30 * time.Second}
	tr, err := p.ExchangeCode(client, code, redirect, verifier)
	if err != nil {
		t.Fatal("换令牌失败: ", err)
	}
	t.Logf("access=%d字符 refresh=%d字符 expires_in=%d scope=%q type=%s", len(tr.AccessToken), len(tr.RefreshToken), tr.ExpiresIn, tr.Scope, tr.TokenType)
	ui := p.GetUserInfo(client, tr.AccessToken)
	t.Logf("用户: name=%q email长度=%d", ui.Username, len(ui.Email))
	tr2, err := p.Refresh(client, tr.RefreshToken)
	if err != nil {
		t.Fatal("续期失败: ", err)
	}
	t.Logf("续期成功 access=%d字符 refresh变化=%v expires_in=%d", len(tr2.AccessToken), tr2.RefreshToken != tr.RefreshToken, tr2.ExpiresIn)
	b, _ := json.Marshal(tr2)
	os.WriteFile(probeDir+"cf-token.json", b, 0600)
	_ = context.Background
	fmt.Println("done")
}

func TestProbeEdgeOne(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:"+os.Getenv("PROBE_PORT"))
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	state := "probe-eo-state-456"
	os.WriteFile(probeDir+"eo-login-url.txt", []byte(EdgeOneLoginURL(EdgeOneSiteChina, port, state)), 0600)
	cbCh := make(chan EdgeOneCallback, 1)
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		keys := []string{}
		for k := range r.URL.Query() {
			keys = append(keys, k)
		}
		t.Logf("请求 %s %s origin=%q pna=%q ct=%q querykeys=%v", r.Method, r.URL.Path, origin, r.Header.Get("Access-Control-Request-Private-Network"), r.Header.Get("Content-Type"), keys)
		if origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			if r.Header.Get("Access-Control-Request-Private-Network") == "true" {
				w.Header().Set("Access-Control-Allow-Private-Network", "true")
			}
		}
		switch r.Method {
		case http.MethodOptions:
			w.WriteHeader(204)
		case http.MethodPost:
			var raw map[string]any
			json.NewDecoder(r.Body).Decode(&raw)
			ks := []string{}
			for k := range raw {
				ks = append(ks, k)
			}
			t.Logf("POST 字段: %v region=%v loginType=%v", ks, raw["region"], raw["loginType"])
			var cb EdgeOneCallback
			b, _ := json.Marshal(raw)
			json.Unmarshal(b, &cb)
			select {
			case cbCh <- cb:
			default:
			}
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"code":0,"success":true,"message":"Login success"}`))
		case http.MethodGet:
			if r.URL.RawQuery != "" {
				cb := ParseEdgeOneCallbackQuery(r.URL.Query())
				t.Logf("GET region=%q loginType=%q", cb.Region, cb.LoginType)
				select {
				case cbCh <- cb:
				default:
				}
			}
			w.Write([]byte("probe ok"))
		}
	})}
	go srv.Serve(ln)
	defer srv.Close()
	var cb EdgeOneCallback
	select {
	case cb = <-cbCh:
	case <-time.After(25 * time.Minute):
		t.Fatal("等待登录超时")
	}
	if err := cb.Validate(state); err != nil {
		t.Fatal(err)
	}
	t.Logf("临时令牌 %d 字符", len(cb.Token))
	site := NormalizeEdgeOneSite(cb.Region, EdgeOneSiteChina)
	cred, err := ExchangeEdgeOneToken(context.Background(), &http.Client{Timeout: 30 * time.Second}, site, cb.Token)
	if err != nil {
		t.Fatal("换令牌失败: ", err)
	}
	t.Logf("站点=%s 工作空间=%s(%s) 发布令牌 %d 字符", cred.Site, cred.ZoneName, cred.ZoneID, len(cred.Token))
	os.WriteFile(probeDir+"eo-token.txt", []byte(cred.Token), 0600)
	time.Sleep(2 * time.Second)
}
