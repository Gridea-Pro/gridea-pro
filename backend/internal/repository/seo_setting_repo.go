package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"time"

	"github.com/gofrs/flock"
	"gridea-pro/backend/internal/domain"
)

type seoSettingRepository struct{ appDir string }

func NewSeoSettingRepository(appDir string) domain.SeoSettingRepository {
	return &seoSettingRepository{appDir: appDir}
}

func (r *seoSettingRepository) SiteDir() string { return r.appDir }

func (r *seoSettingRepository) path() string {
	return filepath.Join(r.appDir, "config", "seo_setting.json")
}

// 桌面端和 MCP 各自持有仓库实例，不能在进程内长期缓存这份配置。
func (r *seoSettingRepository) GetSeoSetting(ctx context.Context) (domain.SeoSetting, error) {
	if err := ctx.Err(); err != nil {
		return domain.SeoSetting{}, err
	}
	setting := domain.DefaultSeoSetting()
	if err := LoadJSONFile(r.path(), &setting); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return domain.SeoSetting{}, fmt.Errorf("load seo setting: %w", err)
	}
	return setting, nil
}

// 配置文件本身会被原子替换，必须锁定独立且稳定的文件，覆盖整个读、比较、合并和写入过程。
func (r *seoSettingRepository) PatchSeoSetting(ctx context.Context, original, patch map[string]any) (domain.SeoSetting, error) {
	var zero domain.SeoSetting
	if len(patch) == 0 {
		return r.GetSeoSetting(ctx)
	}
	if err := os.MkdirAll(filepath.Dir(r.path()), 0755); err != nil {
		return zero, err
	}
	lock := flock.New(filepath.Join(filepath.Dir(r.path()), ".seo_setting.lock"))
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	ok, err := lock.TryLockContext(ctx, 20*time.Millisecond)
	if err != nil {
		return zero, err
	}
	if !ok {
		return zero, errors.New("search settings busy")
	}
	defer func() { _ = lock.Unlock() }()
	current, err := r.GetSeoSetting(ctx)
	if err != nil {
		return zero, err
	}
	raw, err := json.Marshal(current)
	if err != nil {
		return zero, err
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		return zero, err
	}
	for name, value := range patch {
		previous, hasOriginal := original[name]
		disk, known := fields[name]
		if !known || !hasOriginal {
			return zero, fmt.Errorf("invalid search setting %q", name)
		}
		if !reflect.DeepEqual(previous, disk) && !reflect.DeepEqual(value, disk) {
			return zero, errors.New("search settings conflict")
		}
		if value == nil && name != "llmsTxtOptionalCategories" {
			return zero, fmt.Errorf("invalid null setting %q", name)
		}
		fields[name] = value
	}
	raw, err = json.Marshal(fields)
	if err != nil {
		return zero, err
	}
	var updated domain.SeoSetting
	if err := json.Unmarshal(raw, &updated); err != nil {
		return zero, err
	}
	updated.AgentSearchURL, err = domain.NormalizeAgentSearchURL(updated.AgentSearchURL)
	if err != nil {
		return zero, err
	}
	if err := SaveJSONFileIdempotent(r.path(), updated); err != nil {
		return zero, err
	}
	return updated, nil
}
