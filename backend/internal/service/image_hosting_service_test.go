package service

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gridea-pro/backend/internal/domain"
)

type memImageHostingRepo struct{ setting domain.ImageHostingSetting }

func (r *memImageHostingRepo) GetSetting() (*domain.ImageHostingSetting, error) {
	s := r.setting
	return &s, nil
}
func (r *memImageHostingRepo) SaveSetting(s *domain.ImageHostingSetting) error {
	r.setting = *s
	return nil
}

// fakeImageHost 起一个本地假图床，按给定状态码和响应体回应上传请求，并记下收到的文件内容。
func fakeImageHost(t *testing.T, status int, body string) (*ImageHostingService, *string) {
	t.Helper()
	var received string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "test-key" {
			t.Errorf("应带上 API 密钥，实际 %q", r.Header.Get("Authorization"))
		}
		if f, _, err := r.FormFile("file"); err == nil {
			b, _ := io.ReadAll(f)
			received = string(b)
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	repo := &memImageHostingRepo{setting: domain.ImageHostingSetting{Enabled: true, APIKey: "test-key"}}
	return &ImageHostingService{repo: repo, baseURL: srv.URL}, &received
}

func TestImageHostingUpload_Success(t *testing.T) {
	s, received := fakeImageHost(t, 200, `{"code":200,"success":true,"data":{"url":"https://i.s.ee/a.png"}}`)
	file, err := s.UploadReader("a.png", strings.NewReader("PNGDATA"))
	if err != nil {
		t.Fatal(err)
	}
	if file.URL != "https://i.s.ee/a.png" || *received != "PNGDATA" {
		t.Fatalf("应上传原始数据并返回网址，实际 url=%q 收到=%q", file.URL, *received)
	}
}

// 各种异常返回都必须报错并带上原因，绝不能返回空网址。
func TestImageHostingUpload_Failures(t *testing.T) {
	cases := []struct {
		name, body string
		status     int
		wantMsg    string
	}{
		{"HTTP 错误带消息", `{"code":401,"message":"Invalid API key"}`, 401, "Invalid API key"},
		{"HTTP 错误无响应体", `<html>Bad Gateway</html>`, 502, "HTTP 502"},
		{"接口错误码", `{"code":400,"message":"文件过大"}`, 200, "文件过大"},
		{"成功但没有网址", `{"code":200,"success":true,"data":{}}`, 200, "没有返回图片网址"},
		{"什么都没有", `{}`, 200, "上传失败"},
		{"不是 JSON", `oops`, 200, "无法解析"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, _ := fakeImageHost(t, c.status, c.body)
			file, err := s.UploadReader("a.png", strings.NewReader("x"))
			if err == nil {
				t.Fatalf("应报错，实际返回 %+v", file)
			}
			if !strings.Contains(err.Error(), c.wantMsg) {
				t.Fatalf("错误应包含 %q，实际 %q", c.wantMsg, err.Error())
			}
		})
	}
}

func TestImageHostingEnabled(t *testing.T) {
	cases := []struct {
		setting domain.ImageHostingSetting
		want    bool
	}{
		{domain.ImageHostingSetting{Enabled: true, APIKey: "k"}, true},
		{domain.ImageHostingSetting{Enabled: true}, false},
		{domain.ImageHostingSetting{APIKey: "k"}, false},
	}
	for _, c := range cases {
		s := NewImageHostingService(&memImageHostingRepo{setting: c.setting})
		if got := s.Enabled(); got != c.want {
			t.Errorf("%+v：应为 %v，实际 %v", c.setting, c.want, got)
		}
	}
}

func TestImageHostingUpload_MissingKey(t *testing.T) {
	s := NewImageHostingService(&memImageHostingRepo{})
	if _, err := s.UploadReader("a.png", strings.NewReader("x")); err == nil || !strings.Contains(err.Error(), "API 密钥未配置") {
		t.Fatalf("没有密钥应明确报错，实际 %v", err)
	}
}
