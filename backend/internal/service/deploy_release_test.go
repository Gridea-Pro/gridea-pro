package service

import (
	"context"
	"errors"
	"testing"

	"gridea-pro/backend/internal/domain"
)

type fakeLiveReader struct {
	target, id string
	err        error
}

func (f *fakeLiveReader) LiveRelease(context.Context, *domain.Setting) (string, string, error) {
	return f.target, f.id, f.err
}

func TestReleaseCheckSkipsOnlyWhenContentAndLiveVersionMatch(t *testing.T) {
	s := &DeployService{appDir: t.TempDir()}
	ctx := context.Background()
	setting := &domain.Setting{Platform: "esa", PlatformConfigs: map[string]map[string]any{"esa": {}}}
	hashA := func() (string, error) { return "content-a", nil }
	hashB := func() (string, error) { return "content-b", nil }
	reader := &fakeLiveReader{target: "esa:t", id: "v1"}

	// 第一次：没有记录，照常发布；发布后平台线上版本变为 v2 并记下
	c := s.checkRelease(ctx, reader, setting, hashA)
	if c.unchanged {
		t.Fatal("没有发布记录时不应跳过")
	}
	reader.id = "v2"
	s.recordRelease(ctx, c)

	if !s.checkRelease(ctx, reader, setting, hashA).unchanged {
		t.Error("内容与线上版本都没变时应跳过")
	}
	if s.checkRelease(ctx, reader, setting, hashB).unchanged {
		t.Error("内容变了不应跳过")
	}
	reader.id = "v3" // 别处发布过
	if s.checkRelease(ctx, reader, setting, hashA).unchanged {
		t.Error("线上版本被别处更新过时不应跳过")
	}
	reader.id, reader.err = "v2", errors.New("network")
	if s.checkRelease(ctx, reader, setting, hashA).unchanged {
		t.Error("读不到线上版本时应照常发布")
	}
	reader.err = nil
	if s.checkRelease(ctx, reader, setting, func() (string, error) { return "", errors.New("io") }).unchanged {
		t.Error("算不出内容指纹时应照常发布")
	}
}
