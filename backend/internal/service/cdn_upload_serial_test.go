package service

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gridea-pro/backend/internal/domain"
)

// TestUploadToGitHub_WritesAreSerialized 复现 GitHub Contents API 的约束：
// 同一分支上的 PUT/DELETE 并发时，后到的请求会因分支 ref 已前移而返回 409。
// UploadMediaForDeploy 以 5 并发调用 uploadToGitHub，写请求必须在服务内部串行化，
// 否则一次新增多张图片的部署会有一批文件 409 失败，进而触发"失败率过高"中止部署。
func TestUploadToGitHub_WritesAreSerialized(t *testing.T) {
	var inFlight, conflicts, puts int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
		case http.MethodPut:
			if atomic.AddInt32(&inFlight, 1) > 1 {
				atomic.AddInt32(&inFlight, -1)
				atomic.AddInt32(&conflicts, 1)
				http.Error(w, `{"message":"is at abc but expected def"}`, http.StatusConflict)
				return
			}
			time.Sleep(15 * time.Millisecond) // 模拟 GitHub 写提交、前移分支 ref 的耗时
			atomic.AddInt32(&puts, 1)
			atomic.AddInt32(&inFlight, -1)
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()

	svc := newSHATestService(srv.URL)
	setting := domain.CdnSetting{GithubUser: "u", GithubRepo: "r", GithubToken: "t", GithubBranch: "main"}
	dir := t.TempDir()

	const n = 12
	var wg sync.WaitGroup
	errs := make(chan error, n)
	sem := make(chan struct{}, 5) // 与 UploadMediaForDeploy 相同的并发度
	for i := 0; i < n; i++ {
		p := filepath.Join(dir, fmt.Sprintf("img-%d.webp", i))
		if err := os.WriteFile(p, []byte(fmt.Sprintf("image-%d", i)), 0644); err != nil {
			t.Fatal(err)
		}
		wg.Add(1)
		go func(i int, p string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if err := svc.uploadToGitHub(context.Background(), setting, p, fmt.Sprintf("post-images/img-%d.webp", i), nil); err != nil {
				errs <- err
			}
		}(i, p)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("upload failed: %v", err)
	}
	if conflicts != 0 || puts != n {
		t.Fatalf("conflicts=%d puts=%d, want 0 conflicts and %d puts", conflicts, puts, n)
	}
}

// TestPurgeCdnCache 只对 jsDelivr 发 purge，且地址与图片的 CDN 地址一一对应。
func TestPurgeCdnCache(t *testing.T) {
	var mu sync.Mutex
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		got = append(got, r.URL.Path)
		mu.Unlock()
		_, _ = w.Write([]byte(`{"status":"finished"}`))
	}))
	defer srv.Close()
	svc := newSHATestService(srv.URL)
	logs := []string{}
	logger := func(s string) { logs = append(logs, s) }

	jsd := domain.CdnSetting{Provider: "jsdelivr", GithubUser: "u", GithubRepo: "r", GithubBranch: "main"}
	svc.purgeCdnCache(context.Background(), jsd, []string{"post-images/a.webp", "media/b.png"}, logger)
	if len(got) != 2 || got[0] != "/gh/u/r@main/post-images/a.webp" {
		t.Fatalf("purge requests = %v", got)
	}
	if len(logs) != 1 || !strings.Contains(logs[0], "2 / 2") {
		t.Fatalf("logs = %v", logs)
	}

	got = nil
	svc.purgeCdnCache(context.Background(), domain.CdnSetting{Provider: "custom", BaseURL: "https://img.example.com"}, []string{"a.webp"}, logger)
	svc.purgeCdnCache(context.Background(), jsd, nil, logger)
	if len(got) != 0 {
		t.Fatalf("unexpected purge requests: %v", got)
	}
}
