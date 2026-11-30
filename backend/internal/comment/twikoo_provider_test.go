package comment

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gridea-pro/backend/internal/domain"
)

// twikooStub 模拟 Twikoo 云函数：只认大写事件名，记录收到的请求体。
func twikooStub(t *testing.T, got *[]map[string]any) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req map[string]any
		if err := json.Unmarshal(body, &req); err != nil {
			t.Fatalf("请求体不是 JSON：%s", body)
		}
		*got = append(*got, req)
		w.Header().Set("Content-Type", "application/json")
		switch req["event"] {
		case "GET_RECENT_COMMENTS":
			_, _ = io.WriteString(w, `{"data":[{"id":"c1","nick":"访客","comment":"<p>你好</p>","url":"/post/a/","created":1700000000000}]}`)
		case "COMMENT_SUBMIT":
			_, _ = io.WriteString(w, `{"code":0,"id":"c2"}`)
		default:
			_, _ = io.WriteString(w, `{"code":1001,"message":"请更新 Twikoo 云函数至最新版本"}`)
		}
	}))
}

func TestTwikooProvider_EventsAndPayload(t *testing.T) {
	var got []map[string]any
	srv := twikooStub(t, &got)
	defer srv.Close()
	p := NewTwikooProvider(&TwikooConfig{EnvID: srv.URL}, "", slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx := context.Background()

	comments, err := p.GetRecentComments(ctx, 10)
	if err != nil {
		t.Fatalf("GetRecentComments: %v", err)
	}
	if len(comments) != 1 || comments[0].Content != "<p>你好</p>" || comments[0].ArticleID != "/post/a/" {
		t.Fatalf("评论解析不符：%+v", comments)
	}

	if err := p.PostComment(ctx, &domain.Comment{Nickname: "站长", Content: "**谢谢**", ArticleID: "/post/a/", ParentID: "c1"}); err != nil {
		t.Fatalf("PostComment: %v", err)
	}

	if len(got) != 2 {
		t.Fatalf("应发出 2 个请求，实际 %d", len(got))
	}
	for _, req := range got {
		if req["envId"] != srv.URL {
			t.Errorf("请求缺少 envId：%v", req)
		}
	}
	if c, _ := got[1]["comment"].(string); !strings.Contains(c, "<strong>谢谢</strong>") {
		t.Errorf("回复内容应转为 HTML，实际 %q", got[1]["comment"])
	}
}

func TestTwikooProvider_ServerErrorMessage(t *testing.T) {
	var got []map[string]any
	srv := twikooStub(t, &got)
	defer srv.Close()
	p := NewTwikooProvider(&TwikooConfig{EnvID: srv.URL}, "", slog.New(slog.NewTextHandler(io.Discard, nil)))

	_, err := p.callAPI(context.Background(), twikooRequest{Event: "UNKNOWN_EVENT"})
	if !errors.Is(err, ErrProviderError) || !strings.Contains(err.Error(), "请更新 Twikoo 云函数") {
		t.Fatalf("应带出服务端 message，实际 %v", err)
	}
}
