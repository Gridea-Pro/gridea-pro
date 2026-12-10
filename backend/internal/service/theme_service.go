package service

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

	"gridea-pro/backend/internal/domain"
)

type ThemeService struct {
	repo   domain.ThemeRepository
	appDir string
	mu     sync.RWMutex
}

func NewThemeService(repo domain.ThemeRepository, appDir string) *ThemeService {
	return &ThemeService{repo: repo, appDir: appDir}
}

func (s *ThemeService) LoadThemes(ctx context.Context) ([]domain.Theme, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.repo.GetAll(ctx)
}

func (s *ThemeService) LoadThemeConfig(ctx context.Context) (domain.ThemeConfig, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.repo.GetConfig(ctx)
}

// SaveThemeConfig 保存站点与主题配置（主题选择、站点信息、个性化、MCP 都走这里）。
//
// 这里只改公共配置。各主题的自定义设置只以磁盘为准、忽略传入值：调用方带来的往往是界面缓存里的旧副本，
// 照单全收会把过期或别的站点的设置写回来（#146）。自定义设置只由 SaveThemeCustomConfig 修改；
// 换主题时只切换「当前主题」，各主题的设置原地不动，新主题第一次使用时按 switchThemeSettings 预填。
func (s *ThemeService) SaveThemeConfig(ctx context.Context, config domain.ThemeConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	current, err := s.repo.GetConfig(ctx)
	if err != nil {
		return err
	}
	config.CustomConfig = current.CustomConfig
	config.ThemeCustomConfigs = current.ThemeCustomConfigs

	if current.ThemeName != "" && config.ThemeName != current.ThemeName {
		var schema []interface{}
		if themes, err := s.repo.GetAll(ctx); err == nil {
			for _, t := range themes {
				if t.Folder == config.ThemeName {
					schema = t.CustomConfig
					break
				}
			}
		}
		switchThemeSettings(&config, current.ThemeName, schema)
	}
	return s.repo.SaveConfig(ctx, config)
}

// SaveThemeCustomConfig 保存当前主题的自定义设置，其他主题的设置不动。
// themeName 是表单装载时所属的主题，与当前主题不一致说明表单已过期（期间换过主题），拒绝保存。
func (s *ThemeService) SaveThemeCustomConfig(ctx context.Context, themeName string, custom map[string]interface{}) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	current, err := s.repo.GetConfig(ctx)
	if err != nil {
		return err
	}
	if themeName != current.ThemeName {
		return domain.ErrStaleSettingsForm
	}
	current.CustomConfig = custom
	return s.repo.SaveConfig(ctx, current)
}

// AppDir 本服务所属站点的目录，用于校验前端表单是否属于当前站点。
func (s *ThemeService) AppDir() string { return s.appDir }

func (s *ThemeService) SaveThemeImage(ctx context.Context, sourcePath string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	sourceFileStat, err := os.Stat(sourcePath)
	if err != nil {
		return "", err
	}
	if !sourceFileStat.Mode().IsRegular() {
		return "", fmt.Errorf("%s is not a regular file", sourcePath)
	}

	fileName := filepath.Base(sourcePath)
	destRelativePath := filepath.Join("images", "theme", fileName)
	destPath := filepath.Join(s.appDir, destRelativePath)

	if err := os.MkdirAll(filepath.Dir(destPath), 0755); err != nil {
		return "", err
	}

	source, err := os.Open(sourcePath)
	if err != nil {
		return "", err
	}
	defer source.Close()

	destination, err := os.Create(destPath)
	if err != nil {
		return "", err
	}
	defer destination.Close()

	if _, err := io.Copy(destination, source); err != nil {
		return "", err
	}

	return "/" + filepath.ToSlash(destRelativePath), nil
}
