package repository

import (
	"context"
	"errors"
	"fmt"
	"gridea-pro/backend/internal/domain"
	"io/fs"
	"log"
	"path/filepath"
	"sync"
)

type seoSettingRepository struct {
	mu     sync.RWMutex
	appDir string
	cache  *domain.SeoSetting
	loaded bool
}

func NewSeoSettingRepository(appDir string) domain.SeoSettingRepository {
	return &seoSettingRepository{
		appDir: appDir,
		cache:  nil,
		loaded: false,
	}
}

func (r *seoSettingRepository) loadIfNeeded() error {
	r.mu.RLock()
	if r.loaded {
		r.mu.RUnlock()
		return nil
	}
	r.mu.RUnlock()

	r.mu.Lock()
	defer r.mu.Unlock()

	if r.loaded {
		return nil
	}

	settingPath := filepath.Join(r.appDir, "config", "seo_setting.json")
	// 先填默认值再覆盖：旧版本保存的配置里没有的新字段，按默认值生效（如 llms.txt 默认开启）
	setting := domain.DefaultSeoSetting()
	if err := LoadJSONFile(settingPath, &setting); err != nil {
		// 文件不存在：合法初始状态，锁进 cache。
		if errors.Is(err, fs.ErrNotExist) {
			def := domain.DefaultSeoSetting()
			r.cache = &def
			r.loaded = true
			return nil
		}
		// 其他错误（JSON 损坏/权限/IO）：绝不能把默认值锁进 cache，
		// 否则用户在设置页保存时会用空配置整体覆盖磁盘真实配置——必须向上抛，让下次访问重试。
		log.Printf("[repo] seoSettingRepo load %s failed: %v", settingPath, err)
		return fmt.Errorf("load seo setting: %w", err)
	}

	r.cache = &setting
	r.loaded = true
	return nil
}

func (r *seoSettingRepository) GetSeoSetting(ctx context.Context) (domain.SeoSetting, error) {
	if err := r.loadIfNeeded(); err != nil {
		return domain.SeoSetting{}, err
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	if r.cache == nil {
		return domain.SeoSetting{}, nil
	}
	return *r.cache, nil
}

func (r *seoSettingRepository) SaveSeoSetting(ctx context.Context, setting domain.SeoSetting) error {
	endpoint, err := domain.NormalizeAgentSearchURL(setting.AgentSearchURL)
	if err != nil {
		return err
	}
	setting.AgentSearchURL = endpoint
	r.mu.Lock()
	defer r.mu.Unlock()

	settingPath := filepath.Join(r.appDir, "config", "seo_setting.json")
	if err := SaveJSONFile(settingPath, setting); err != nil {
		return err
	}

	r.cache = &setting
	r.loaded = true
	return nil
}
