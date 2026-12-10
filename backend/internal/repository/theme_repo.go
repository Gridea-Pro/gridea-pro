package repository

import (
	"context"
	"gridea-pro/backend/internal/domain"
	"os"
	"path/filepath"
	"sync"
)

type themeRepository struct {
	mu            sync.RWMutex
	appDir        string
	configCache   *domain.ThemeConfig
	configLoaded  bool
	configModTime int64
}

func NewThemeRepository(appDir string) domain.ThemeRepository {
	return &themeRepository{
		appDir:        appDir,
		configCache:   nil,
		configLoaded:  false,
		configModTime: 0,
	}
}

func (r *themeRepository) GetAll(ctx context.Context) ([]domain.Theme, error) {
	// ... existing GetAll code ...
	r.mu.RLock()
	defer r.mu.RUnlock()

	themesDir := filepath.Join(r.appDir, "themes")
	entries, err := os.ReadDir(themesDir)
	if err != nil {
		return []domain.Theme{}, nil
	}

	var themes []domain.Theme
	for _, entry := range entries {
		if entry.IsDir() {
			themePath := filepath.Join(themesDir, entry.Name(), "config.json")
			var theme domain.Theme
			if err := LoadJSONFile(themePath, &theme); err == nil {
				theme.Folder = entry.Name()
				assetsDir := filepath.Join(themesDir, entry.Name(), "assets", "media")
				exts := []string{".png", ".jpg", ".jpeg", ".webp"}
				for _, ext := range exts {
					if _, err := os.Stat(filepath.Join(assetsDir, "preview"+ext)); err == nil {
						theme.PreviewImage = filepath.Join("assets", "media", "preview"+ext)
						break
					}
				}
				themes = append(themes, theme)
			}
		}
	}
	return themes, nil
}

func (r *themeRepository) loadConfigIfNeeded() error {
	configPath := filepath.Join(r.appDir, "config", "config.json")
	var currentModTime int64 = 0
	if info, err := os.Stat(configPath); err == nil {
		currentModTime = info.ModTime().UnixNano()
	}

	r.mu.RLock()
	if r.configLoaded && r.configModTime == currentModTime && currentModTime != 0 {
		r.mu.RUnlock()
		return nil
	}
	r.mu.RUnlock()

	r.mu.Lock()
	defer r.mu.Unlock()

	if r.configLoaded && r.configModTime == currentModTime && currentModTime != 0 {
		return nil
	}

	var config domain.ThemeConfig

	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		r.configCache = &domain.ThemeConfig{
			ThemeName:        "default",
			PostPageSize:     10,
			ArchivesPageSize: 50,
			SiteName:         "My Site",
			SiteAuthor:       "Gridea",
			SiteDescription:  "Welcome to my site",
			FooterInfo:       "Powered by Gridea Pro",
			Domain:           "http://localhost",
			PostUrlFormat:    "SLUG",
			TagUrlFormat:     "SLUG",
			DateFormat:       "YYYY-MM-DD",
			FeedEnabled:      true,
			FeedFullText:     true,
			FeedCount:        20,
			PostPath:         "post",
			TagPath:          "tag",
			LinkPath:         "links",
			KatexEnabled:     true,
		}
		r.configLoaded = true
		r.configModTime = currentModTime
		return nil
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		return err
	}
	if config, err = domain.ParseThemeConfigFile(data); err != nil {
		return err
	}

	r.configCache = &config
	r.configLoaded = true
	r.configModTime = currentModTime
	return nil
}

func (r *themeRepository) GetConfig(ctx context.Context) (domain.ThemeConfig, error) {
	if err := r.loadConfigIfNeeded(); err != nil {
		return domain.ThemeConfig{}, err
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	if r.configCache == nil {
		return domain.ThemeConfig{}, nil
	}
	return *r.configCache, nil
}

func (r *themeRepository) SaveConfig(ctx context.Context, config domain.ThemeConfig) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	configPath := filepath.Join(r.appDir, "config", "config.json")
	if err := backupLegacyThemeConfig(configPath); err != nil {
		return err
	}
	data, err := domain.MarshalThemeConfigFile(config)
	if err != nil {
		return err
	}
	if err := WriteFileAtomic(configPath, data, 0644); err != nil {
		return err
	}

	r.configCache = &config
	r.configLoaded = true
	return nil
}

// legacyThemeConfigBackupName 升级前格式的配置文件在第一次改写成新格式前留的原样副本。
// 退回旧版本时，把它改回 config.json 即可恢复旧版本能读的配置。
const legacyThemeConfigBackupName = "config.legacy-backup.json"

// backupLegacyThemeConfig 在老格式的配置文件第一次被改写前原样留一份副本；已有副本时不覆盖，
// 保证副本始终是升级前的原始内容。文件不存在或已是新格式时什么都不做。
func backupLegacyThemeConfig(configPath string) error {
	data, err := os.ReadFile(configPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if !domain.IsLegacyThemeConfigFile(data) {
		return nil
	}
	backupPath := filepath.Join(filepath.Dir(configPath), legacyThemeConfigBackupName)
	if _, err := os.Stat(backupPath); err == nil {
		return nil
	}
	return WriteFileAtomic(backupPath, data, 0644)
}
