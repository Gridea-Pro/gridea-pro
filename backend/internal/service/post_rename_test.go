package service_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gridea-pro/backend/internal/domain"
	"gridea-pro/backend/internal/repository"
	"gridea-pro/backend/internal/service"
)

func TestRenamePostPreservesOriginalAndAssets(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	repo := repository.NewPostRepository(dir, nil)
	svc := service.NewPostService(repo, nil, nil, nil, nil)
	path := func(name string) string { return filepath.Join(dir, "posts", name+".md") }
	read := func(file string) string {
		t.Helper()
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	post := domain.Post{Title: "first", CreatedAt: time.Now(), FileName: "first", Content: "![shared](/post-images/shared.png)"}
	cover := filepath.Join(dir, "post-images", "first.png")
	if err := os.MkdirAll(filepath.Dir(cover), 0755); err != nil {
		t.Fatal(err)
	}
	shared := filepath.Join(dir, "post-images", "shared.png")
	for _, file := range []string{shared, cover} {
		if err := os.WriteFile(file, []byte("original"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	post.FeatureImage = domain.FileInfo{Name: "first.png", Path: cover}
	other := domain.Post{Title: "other", FileName: "other", CreatedAt: post.CreatedAt, Content: post.Content}
	for _, p := range []*domain.Post{&post, &other} {
		if err := svc.SavePost(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	original, untouched := read(path("first")), read(path("other"))
	for _, tc := range []struct{ src, dst, id string }{
		{"first", "invalid..name", post.ID}, {"first", "other", post.ID}, {"missing", "next", post.ID}, {"first", "next", "stale"}, {"first", strings.Repeat("x", 300), post.ID},
	} {
		p := post
		p.DeleteFileName = tc.src
		p.FileName = tc.dst
		p.ID = tc.id
		if err := svc.SavePost(ctx, &p); err == nil {
			t.Fatalf("unexpected successful rename: %v", tc)
		}
		if read(path("first")) != original || read(path("other")) != untouched || read(cover) != "original" || read(shared) != "original" {
			t.Fatal("failed rename changed data")
		}
	}
	for _, name := range []string{"second", "third"} {
		old := post.FileName
		post.DeleteFileName = old
		post.FileName = name
		if err := svc.SavePost(ctx, &post); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(path(old)); !os.IsNotExist(err) {
			t.Fatalf("old path still present: %v", err)
		}
		for _, r := range []domain.PostRepository{repo, repository.NewPostRepository(dir, nil)} {
			got, err := r.GetByFileName(ctx, name)
			if err != nil || got.ID != post.ID || got.DeleteFileName != "" || got.Feature != "/post-images/first.png" || got.Content != post.Content {
				t.Fatalf("rename: %+v %v", got, err)
			}
			if _, err := r.GetByFileName(ctx, old); err == nil {
				t.Fatal("stale cache entry")
			}
		}
		if read(cover) != "original" || read(shared) != "original" || read(path("other")) != untouched {
			t.Fatal("lost shared assets")
		}
	}
}
