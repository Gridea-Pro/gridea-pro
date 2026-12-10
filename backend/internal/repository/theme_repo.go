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
	currentModTime := themeSettingModTime(r.appDir)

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

	config, _, found, err := domain.ReadThemeSetting(r.appDir)
	if err != nil {
		return err
	}
	if !found {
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

	data, err := domain.MarshalThemeSetting(config)
	if err != nil {
		return err
	}
	if err := WriteFileAtomic(domain.ThemeSettingPath(r.appDir), data, 0644); err != nil {
		return err
	}

	r.configCache = &config
	r.configLoaded = true
	return nil
}

// themeSettingModTime 返回当前生效的主题设置文件（新文件，没有时为升级前的 config.json）的修改时间，
// 两个都不存在时为 0。用于判断缓存是否过期。
func themeSettingModTime(appDir string) int64 {
	for _, p := range []string{domain.ThemeSettingPath(appDir), domain.LegacyThemeConfigPath(appDir)} {
		if info, err := os.Stat(p); err == nil {
			return info.ModTime().UnixNano()
		}
	}
	return 0
}

// EnsureThemeSettingFile 站点还没有 theme_setting.json、但有升级前的 config.json 时，
// 把老文件的内容转换成新格式写出来；老文件原样保留。已有新文件或两个都没有时什么都不做。
//
// 站点启动时要在补默认文件之前调用：否则默认的 theme_setting.json 会先被补上，
// 读取时优先读新文件，老文件里的设置就被默认值盖住了。
func EnsureThemeSettingFile(appDir string) error {
	if _, err := os.Stat(domain.ThemeSettingPath(appDir)); err == nil {
		return nil
	}
	cfg, source, found, err := domain.ReadThemeSetting(appDir)
	if err != nil || !found || source != domain.LegacyThemeConfigPath(appDir) {
		return err
	}
	data, err := domain.MarshalThemeSetting(cfg)
	if err != nil {
		return err
	}
	return WriteFileAtomic(domain.ThemeSettingPath(appDir), data, 0644)
}
