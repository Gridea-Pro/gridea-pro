package service

import (
	"context"
	"testing"

	"gridea-pro/backend/internal/config"
)

// TestStatusWithoutMetaIsManual 有凭证但没有连接记录（如旧版本保存的配置）时应显示为手动配置，而不是未连接。
func TestStatusWithoutMetaIsManual(t *testing.T) {
	s, cred, cm := newTestOAuthService(t)
	if st := s.GetAllStatuses(context.Background())["esa"]; st.Connected {
		t.Fatal("没有凭证时不应显示已连接")
	}
	if err := cred.Set("esa:accessKeySecret", "secret"); err != nil {
		t.Fatal(err)
	}
	st := s.GetAllStatuses(context.Background())["esa"]
	if !st.Connected || st.ConnectedVia != "manual" {
		t.Errorf("有凭证、无连接记录时应为手动配置，实际 %+v", st)
	}
	_ = cm.SavePlatformMeta("esa", config.PlatformMeta{ConnectedVia: "oauth"})
	if st := s.GetAllStatuses(context.Background())["esa"]; st.ConnectedVia != "oauth" {
		t.Errorf("已有连接记录时应沿用记录，实际 %+v", st)
	}
}
