package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"gridea-pro/backend/internal/config"
	"gridea-pro/backend/internal/service/oauth"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// emitEvent 通知前端；测试里替换掉，避免依赖 Wails 运行时
var emitEvent = runtime.EventsEmit

// startEdgeOneLogin 走腾讯云浏览器登录拿 EdgeOne Pages 发布令牌，流程说明见 oauth/edgeone_login.go。
// 成功、失败与 OAuth 平台一样通过 oauth:success / oauth:error 事件通知前端。
func (s *OAuthService) startEdgeOneLogin(ctx context.Context, lang string) error {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("无法启动本地回调服务器: %w", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	state, err := generateOAuthState()
	if err != nil {
		_ = listener.Close()
		return err
	}
	site := oauth.EdgeOneSiteForLang(lang)

	h := &edgeoneLoginHandler{
		svc:      s,
		ctx:      ctx,
		lang:     lang,
		site:     site,
		port:     port,
		state:    state,
		exchange: oauth.ExchangeEdgeOneToken,
	}
	server := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second}
	h.server = server

	s.mu.Lock()
	if s.activeServer != nil {
		_ = s.activeServer.Close()
	}
	s.activeServer = server
	s.mu.Unlock()

	go func() {
		select {
		case <-time.After(5 * time.Minute):
		case <-ctx.Done():
		}
		_ = server.Close()
	}()
	go func() { _ = server.Serve(listener) }()

	runtime.BrowserOpenURL(ctx, oauth.EdgeOneLoginURL(site, port, state))
	return nil
}

type edgeoneLoginHandler struct {
	svc    *OAuthService
	ctx    context.Context
	server *http.Server
	lang   string
	site   string
	port   int
	state  string
	// exchange 临时令牌换发布令牌，测试里替换成假实现
	exchange func(ctx context.Context, client *http.Client, site, tempToken string) (oauth.EdgeOneCredential, error)

	mu   sync.Mutex
	done bool
	// notifyDone 成功通知发出后关闭，测试用来等待后台推导结束
	notifyDone chan struct{}
}

func (h *edgeoneLoginHandler) allowedOrigin(origin string) bool {
	return oauth.EdgeOneAllowedOrigins[origin] ||
		origin == fmt.Sprintf("http://127.0.0.1:%d", h.port) ||
		origin == fmt.Sprintf("http://localhost:%d", h.port)
}

func (h *edgeoneLoginHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != oauth.EdgeOneCallbackPath {
		http.NotFound(w, r)
		return
	}
	origin := r.Header.Get("Origin")
	switch r.Method {
	case http.MethodOptions:
		// 登录页（公网 https）向本机发请求，浏览器会先做 CORS 与「私有网络访问」预检
		if origin == "" || !h.allowedOrigin(origin) {
			http.Error(w, "Origin is not allowed", http.StatusForbidden)
			return
		}
		h.setCORS(w, r, origin)
		w.WriteHeader(http.StatusNoContent)
	case http.MethodPost:
		if origin != "" && !h.allowedOrigin(origin) {
			writeJSON(w, http.StatusForbidden, map[string]any{"code": 403, "success": false, "message": "Origin is not allowed"})
			return
		}
		if origin != "" {
			h.setCORS(w, r, origin)
		}
		if !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
			writeJSON(w, http.StatusUnsupportedMediaType, map[string]any{"code": 415, "success": false, "message": "Content-Type must be application/json"})
			return
		}
		var cb oauth.EdgeOneCallback
		if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&cb); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"code": 400, "success": false, "message": "Invalid request body"})
			return
		}
		if err := h.complete(cb); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"code": 400, "success": false, "message": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"code": 0, "success": true, "message": "Login success"})
	case http.MethodGet:
		if r.URL.RawQuery == "" {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = w.Write([]byte("Gridea Pro is waiting for EdgeOne login."))
			return
		}
		cb := oauth.ParseEdgeOneCallbackQuery(r.URL.Query())
		if err := h.complete(cb); err != nil {
			writeOAuthResult(w, false, oauth.EdgeOneProviderID, h.lang, err.Error(), "", "")
			return
		}
		meta := h.svc.configMgr.GetPlatformMeta(oauth.EdgeOneProviderID)
		writeOAuthResult(w, true, oauth.EdgeOneProviderID, h.lang, "", meta.Username, "")
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (h *edgeoneLoginHandler) setCORS(w http.ResponseWriter, r *http.Request, origin string) {
	w.Header().Set("Access-Control-Allow-Origin", origin)
	w.Header().Set("Vary", "Origin")
	w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	w.Header().Set("Access-Control-Max-Age", "600")
	if r.Header.Get("Access-Control-Request-Private-Network") == "true" {
		w.Header().Set("Access-Control-Allow-Private-Network", "true")
	}
}

// complete 处理回传：校验 → 换长期令牌 → 存凭证 → 通知前端。只处理第一次有效回传。
func (h *edgeoneLoginHandler) complete(cb oauth.EdgeOneCallback) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.done {
		return nil
	}
	if err := cb.Validate(h.state); err != nil {
		return err
	}
	h.done = true
	// 换完令牌后关闭回调服务；延迟一会儿，让当前响应先发回浏览器
	defer func() {
		go func() {
			time.Sleep(3 * time.Second)
			if h.server != nil {
				_ = h.server.Close()
			}
		}()
	}()

	site := oauth.NormalizeEdgeOneSite(cb.Region, h.site)
	ctx, cancel := context.WithTimeout(h.ctx, 60*time.Second)
	defer cancel()
	cred, err := h.exchange(ctx, newHTTPClient(h.svc.currentProxyURL()), site, cb.Token)
	if err != nil {
		slog.Warn("EdgeOne 登录换取发布令牌失败", "error", err)
		emitEvent(h.ctx, "oauth:error", map[string]string{"provider": oauth.EdgeOneProviderID, "error": err.Error()})
		return err
	}
	if err := h.svc.credService.Set(oauth.EdgeOneProviderID+":"+primaryCredField(oauth.EdgeOneProviderID), cred.Token); err != nil {
		msg := "存储凭证失败: " + err.Error()
		emitEvent(h.ctx, "oauth:error", map[string]string{"provider": oauth.EdgeOneProviderID, "error": msg})
		return fmt.Errorf("%s", msg)
	}
	_ = h.svc.configMgr.SavePlatformMeta(oauth.EdgeOneProviderID, config.PlatformMeta{
		ConnectedVia: "oauth",
		Username:     cred.ZoneName,
	})
	// 推导配置可能要等新项目建好（十几秒），登录页在等这次回传的响应，所以放到后台做完再通知前端；
	// 前端在收到成功事件前一直显示「等待授权」。
	h.notifyDone = make(chan struct{})
	go func() {
		defer close(h.notifyDone)
		extra := h.svc.suggestPlatformConfig(h.ctx, oauth.EdgeOneProviderID)
		if extra == nil {
			extra = map[string]string{}
		}
		emitEvent(h.ctx, "oauth:success", map[string]any{
			"provider":    oauth.EdgeOneProviderID,
			"username":    cred.ZoneName,
			"avatarUrl":   "",
			"email":       "",
			"extraConfig": extra,
		})
	}()
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
