package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gridea-pro/backend/internal/domain"
)

type ownerThemeRepo struct{ domain.ThemeRepository }

func (ownerThemeRepo) GetConfig(context.Context) (domain.ThemeConfig, error) {
	return domain.ThemeConfig{SiteAuthor: "me", SiteEmail: "Owner@Example.com"}, nil
}

// 博主本人的评论换成基础配置里上传的头像，其他人保留评论平台给的头像。
func TestFetchCommentsOwnerUsesUploadedAvatar(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		row := func(id int, mail string) map[string]any {
			return map[string]any{"objectId": id, "nick": "n", "mail": mail, "comment": "<p>hi</p>",
				"url": "/post/hello/", "time": int64(1795426273000)}
		}
		data := map[string]any{"page": 1, "totalPages": 1, "pageSize": 10,
			"data": []any{row(1, " owner@example.com "), row(2, "guest@example.com")}}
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
	dir := t.TempDir()
	svc := NewCommentService(dir, fakeCommentRepo{settings: settings}, fakePostRepo{}, ownerThemeRepo{}, nil)

	fetch := func() []domain.Comment {
		t.Helper()
		got, err := svc.FetchComments(context.Background(), 1, 10)
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Comments) != 2 {
			t.Fatalf("got %d comments", len(got.Comments))
		}
		return got.Comments
	}

	// 没上传头像：博主评论保留平台头像，而不是被清空
	if c := fetch(); c[0].Avatar == "" || strings.Contains(c[0].Avatar, "/local-file") {
		t.Fatalf("未上传头像时应保留平台头像，got %q", c[0].Avatar)
	}

	if err := os.MkdirAll(filepath.Join(dir, "images"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "images", "avatar.png"), []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := fetch()
	if !strings.HasPrefix(c[0].Avatar, "/local-file?path=") || !strings.Contains(c[0].Avatar, "avatar.png") {
		t.Errorf("博主评论应使用上传的头像，got %q", c[0].Avatar)
	}
	if strings.Contains(c[1].Avatar, "/local-file") || c[1].Avatar == "" {
		t.Errorf("访客评论不应被替换，got %q", c[1].Avatar)
	}
}
