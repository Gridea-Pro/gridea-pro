package facade

import (
	"context"
	"log/slog"
	"path/filepath"
	"sync/atomic"

	"gridea-pro/backend/internal/domain"
	"gridea-pro/backend/internal/service"
)

// ThemeFacade wraps ThemeService
type ThemeFacade struct {
	// internal 会被切站(UpdateAppDir)热替换，用原子指针避免与 Wails 并发调用的 data race。
	internal atomic.Pointer[service.ThemeService]
	renderer *RendererFacade // 切站不替换（指向同一个 RendererFacade，其内部 engine 自身热替换）
	logger   *slog.Logger
}

func NewThemeFacade(s *service.ThemeService) *ThemeFacade {
	f := &ThemeFacade{logger: slog.Default()}
	f.internal.Store(s)
	return f
}

func (f *ThemeFacade) svc() *service.ThemeService { return f.internal.Load() }

func (f *ThemeFacade) SetRenderer(renderer *RendererFacade) {
	f.renderer = renderer
}

func (f *ThemeFacade) LoadThemes() ([]domain.Theme, error) {
	ctx := WailsContext
	if ctx == nil {
		ctx = context.TODO()
	}
	return f.svc().LoadThemes(ctx)
}

func (f *ThemeFacade) LoadThemeConfig() (domain.ThemeConfig, error) {
	ctx := WailsContext
	if ctx == nil {
		ctx = context.TODO()
	}
	return f.svc().LoadThemeConfig(ctx)
}

func (f *ThemeFacade) SaveThemeConfig(config domain.ThemeConfig) error {
	ctx := WailsContext
	if ctx == nil {
		ctx = context.TODO()
	}
	return f.svc().SaveThemeConfig(ctx, config)
}

func (f *ThemeFacade) UploadThemeCustomConfigImage(sourcePath string) (string, error) {
	ctx := WailsContext
	if ctx == nil {
		ctx = context.TODO()
	}
	return f.svc().SaveThemeImage(ctx, sourcePath)
}

// SaveThemeConfigFromFrontend 保存主题选择、站点信息、个性化设置。
// siteDir 是表单装载时所属的站点目录：切站后仍停在旧表单上点保存，会把旧站点的内容写进当前站点（#146），
// 与当前站点不一致时拒绝保存。
// 不在这里直接触发渲染——前端会在保存成功后 emit app-site-reload，
// 由 RendererFacade 的事件监听器统一处理。避免重复渲染。
func (f *ThemeFacade) SaveThemeConfigFromFrontend(config domain.ThemeConfig, siteDir string) error {
	ctx := WailsContext
	if ctx == nil {
		ctx = context.TODO()
	}
	svc := f.svc()
	if !sameSiteDir(siteDir, svc.AppDir()) {
		return domain.ErrStaleSettingsForm
	}
	return svc.SaveThemeConfig(ctx, config)
}

// SaveThemeCustomConfigFromFrontend 保存当前主题的自定义设置。
// siteDir、themeName 是表单装载时所属的站点和主题，任一与当前不一致都拒绝保存，
// 保存只会作用于当前站点的当前主题，其他主题的设置存档不受影响。
// 同 SaveThemeConfigFromFrontend，不在这里直接触发渲染。
func (f *ThemeFacade) SaveThemeCustomConfigFromFrontend(customConfig map[string]interface{}, siteDir, themeName string) error {
	ctx := WailsContext
	if ctx == nil {
		ctx = context.TODO()
	}
	// 方法内缓存一次当前 service，避免中途切站导致校验和写入分属两个站点
	svc := f.svc()
	if !sameSiteDir(siteDir, svc.AppDir()) {
		return domain.ErrStaleSettingsForm
	}
	return svc.SaveThemeCustomConfig(ctx, themeName, customConfig)
}

func sameSiteDir(a, b string) bool {
	return a != "" && filepath.Clean(a) == filepath.Clean(b)
}
