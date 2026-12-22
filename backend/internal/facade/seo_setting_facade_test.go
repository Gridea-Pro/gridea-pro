package facade

import (
	"gridea-pro/backend/internal/repository"
	"testing"
)

func TestSearchSettingsRejectPreviousSite(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	f := NewSeoSettingFacade(repository.NewSeoSettingRepository(a))
	if _, err := f.GetSeoSetting(a); err != nil {
		t.Fatal(err)
	}
	f.repo.Store(repository.NewSeoSettingRepository(b))
	if _, err := f.GetSeoSetting(a); err == nil {
		t.Error("read from wrong site")
	}
	if _, err := f.SaveSeoSettingFromFrontend(a, map[string]any{"homeTitle": ""}, map[string]any{"homeTitle": "draft A"}); err == nil {
		t.Fatal("stale save accepted")
	}
	got, err := f.GetSeoSetting(b)
	if err != nil || got.HomeTitle != "" {
		t.Fatalf("site B changed: %+v %v", got, err)
	}
}
