package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"gridea-pro/backend/internal/domain"
)

type fakeCommentRepo struct {
	domain.CommentRepository
	settings domain.CommentSettings
}

func (f fakeCommentRepo) GetSettings(context.Context) (*domain.CommentSettings, error) {
	s := f.settings
	return &s, nil
}

type fakePostRepo struct{ domain.PostRepository }

func (fakePostRepo) GetAll(context.Context) ([]domain.Post, error) {
	return []domain.Post{{ID: "YMUeC1", FileName: "hello", Title: "Hello"}}, nil
}

type fakeThemeRepo struct{ domain.ThemeRepository }

func (fakeThemeRepo) GetConfig(context.Context) (domain.ThemeConfig, error) {
	return domain.ThemeConfig{SiteAuthor: "me"}, nil
}

type postedComment struct {
	body    map[string]any
	referer string
}

// newWalineStub 模拟 Waline 1.43：一页一条，共两页三条；根评论 7 下有回复 8。
func newWalineStub(t *testing.T, posted *postedComment) (*httptest.Server, *CommentService) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Referer") == "" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		item := func(id int, pid, rid any) map[string]any {
			return map[string]any{"objectId": id, "nick": "a", "comment": "<p>hi</p>", "url": "/post/hello/",
				"pid": pid, "rid": rid, "time": int64(1795426273000)}
		}
		var data any
		switch {
		case r.Method == http.MethodPost:
			posted.referer = r.Header.Get("Referer")
			_ = json.NewDecoder(r.Body).Decode(&posted.body)
		case r.URL.Query().Get("type") == "list":
			page := r.URL.Query().Get("page")
			rows := []any{item(7, nil, nil), item(8, 7, 7)}
			if page == "2" {
				rows = []any{item(6, nil, nil)}
			}
			data = map[string]any{"page": 1, "totalPages": 2, "pageSize": 2, "data": rows}
		default:
			root := item(7, nil, nil)
			root["children"] = []any{item(8, 7, 7)}
			data = map[string]any{"page": 1, "totalPages": 1, "data": []any{root}}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"errno": 0, "data": data})
	}))
	t.Cleanup(srv.Close)

	settings := domain.CommentSettings{
		Enable:   true,
		Platform: domain.CommentPlatformWaline,
		PlatformConfigs: map[domain.CommentPlatform]map[string]any{
			domain.CommentPlatformWaline: {"serverURLs": srv.URL, "masterKey": "token"},
		},
	}
	return srv, NewCommentService(t.TempDir(), fakeCommentRepo{settings: settings}, fakePostRepo{}, fakeThemeRepo{}, nil)
}

func TestFetchCommentsKeepsProviderPageKey(t *testing.T) {
	_, svc := newWalineStub(t, &postedComment{})

	got, err := svc.FetchComments(context.Background(), 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	c := got.Comments[0]
	if c.ArticleID != "/post/hello/" || c.ArticleURL != "/post/hello/" || c.ArticleTitle != "Hello" {
		t.Errorf("article fields = %q / %q / %q", c.ArticleID, c.ArticleURL, c.ArticleTitle)
	}
	if c.CreatedAt.IsZero() {
		t.Error("CreatedAt is zero")
	}
	if got.Total != 3 || got.TotalPages != 2 {
		t.Errorf("total = %d, totalPages = %d, want 3 and 2", got.Total, got.TotalPages)
	}
}

func TestWalineReplyCarriesRootAndPageKey(t *testing.T) {
	for _, tc := range []struct{ name, parent string }{{"reply to root", "7"}, {"reply to child", "8"}} {
		t.Run(tc.name, func(t *testing.T) {
			posted := &postedComment{}
			srv, svc := newWalineStub(t, posted)

			if err := svc.ReplyComment(context.Background(), tc.parent, "ok", "/post/hello/"); err != nil {
				t.Fatal(err)
			}
			if posted.body["url"] != "/post/hello/" || posted.body["pid"] != tc.parent || posted.body["rid"] != "7" {
				t.Errorf("payload url=%v pid=%v rid=%v", posted.body["url"], posted.body["pid"], posted.body["rid"])
			}
			if _, ok := posted.body["mail"]; !ok {
				t.Error("payload has no mail field")
			}
			if posted.referer != srv.URL+"/ui/" {
				t.Errorf("referer = %q", posted.referer)
			}
		})
	}
}
