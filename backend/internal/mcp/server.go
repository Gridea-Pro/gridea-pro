package mcp

import (
	"gridea-pro/backend/internal/config"
	"gridea-pro/backend/internal/domain"
	"gridea-pro/backend/internal/engine"
	"gridea-pro/backend/internal/repository"
	"gridea-pro/backend/internal/service"
	"gridea-pro/backend/internal/service/credential"
	"gridea-pro/backend/internal/version"
	"os"
	"path/filepath"
	"sync"

	"github.com/mark3labs/mcp-go/server"
)

type Server struct {
	mcpServer *server.MCPServer
	services  *Services
}

type Services struct {
	Post         *service.PostService
	Memo         *service.MemoService
	Tag          *service.TagService
	Category     *service.CategoryService
	Link         *service.LinkService
	Menu         *service.MenuService
	Theme        *service.ThemeService
	Setting      *service.SettingService
	Renderer     *engine.Engine
	Comment      *service.CommentService
	Deploy       *service.DeployService
	ImageHosting *service.ImageHostingService

	SeoSetting           domain.SeoSettingRepository
	CdnSetting           domain.CdnSettingRepository
	PwaSetting           domain.PwaSettingRepository
	ImageOptimizeSetting domain.ImageOptimizeSettingRepository

	// warnings 收集渲染中的非致命问题（如主题缺模板走了回退），随 render_site / deploy_site 的结果返回。
	warnings *warningCollector
}

func NewServer() *Server {
	s := server.NewMCPServer(
		"Gridea Pro MCP",
		version.Version,
		server.WithLogging(),
	)

	srv := &Server{
		mcpServer: s,
		services:  initServices(GetAppDir()),
	}

	srv.registerTools()
	srv.registerResources()
	srv.registerPrompts()

	return srv
}

func (s *Server) Start() error {
	// Stdio transport by default
	return server.ServeStdio(s.mcpServer)
}

// GetAppDir 返回要操作的站点目录：环境变量 SOURCE_DIR 优先，否则跟随应用里当前打开的站点。
// 不能只认默认的「文稿/Gridea Pro」：用户在应用里换过站点目录或建了多个站点时，
// AI 改的会是另一个站点，应用里看不到任何变化。
func GetAppDir() string {
	if envDir := os.Getenv("SOURCE_DIR"); envDir != "" {
		return envDir
	}
	// 兼容旧环境变量名
	if envDir := os.Getenv("GRIDEA_SOURCE_DIR"); envDir != "" {
		return envDir
	}
	if cm, err := config.NewConfigManager(); err == nil {
		if dir := activeSiteDir(cm); dir != "" {
			return dir
		}
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Documents", "Gridea Pro")
}

// activeSiteDir 应用里当前打开的站点目录；读不到或目录已不存在时返回空串。
func activeSiteDir(cm *config.ConfigManager) string {
	site, err := cm.GetActiveSite()
	if err != nil || site == nil || site.Path == "" {
		return ""
	}
	if _, err := os.Stat(site.Path); err != nil {
		return ""
	}
	return site.Path
}

func IsDeployEnabled() bool {
	return os.Getenv("DEPLOY_ENABLED") == "true"
}

// initServices 按桌面端（facade.NewAppServices）的方式组装服务。
// 两边用的是同一个站点目录和同一份钥匙串，组装不一致就会出现「应用里能做、AI 做不了」或结果不同。
func initServices(appDir string) *Services {
	cm, _ := config.NewConfigManager()

	imageOptimizeSettingRepo := repository.NewImageOptimizeSettingRepository(appDir)
	postRepo := repository.NewPostRepository(appDir, imageOptimizeSettingRepo)
	categoryRepo := repository.NewCategoryRepository(appDir)
	tagRepo := repository.NewTagRepository(appDir)
	menuRepo := repository.NewMenuRepository(appDir)
	linkRepo := repository.NewLinkRepository(appDir)
	themeRepo := repository.NewThemeRepository(appDir)
	settingRepo := repository.NewSettingRepository(appDir)
	mediaRepo := repository.NewMediaRepository(appDir, imageOptimizeSettingRepo)
	memoRepo := repository.NewMemoRepository(appDir)
	commentRepo := repository.NewCommentRepository(appDir)
	seoSettingRepo := repository.NewSeoSettingRepository(appDir)
	cdnSettingRepo := repository.NewCdnSettingRepository(appDir)
	pwaSettingRepo := repository.NewPwaSettingRepository(appDir)
	imageHostingRepo := repository.NewImageHostingRepository(appDir)

	tagService := service.NewTagService(tagRepo, postRepo)
	categoryService := service.NewCategoryService(categoryRepo, postRepo)
	postService := service.NewPostService(postRepo, tagRepo, tagService, categoryService, mediaRepo)

	renderer := engine.NewForSite(appDir, engine.SiteRepos{
		Post: postRepo, Theme: themeRepo, Setting: settingRepo, Menu: menuRepo, Link: linkRepo,
		Tag: tagRepo, Memo: memoRepo, Category: categoryRepo, Comment: commentRepo,
		SeoSetting: seoSettingRepo, CdnSetting: cdnSettingRepo, PwaSetting: pwaSettingRepo,
	})
	warnings := &warningCollector{}
	renderer.SetWarningHandler(warnings.add)

	// 发布与桌面端走同一条流程：平台凭证从系统钥匙串补全，CDN 上传、内容未变跳过都一致。
	deployService := service.NewDeployService(settingRepo, appDir)
	deployService.SetRenderer(renderer)
	deployService.SetCdnUploadService(service.NewCdnUploadService(cdnSettingRepo, settingRepo, appDir))
	deployService.SetOAuthService(service.NewOAuthService(credential.New(cm.AppConfigDir()), cm, settingRepo))
	deployService.SetKnownHostsPath(cm.KnownHostsPath())

	settingService := service.NewSettingService(appDir, settingRepo)
	settingService.SetKnownHostsPath(cm.KnownHostsPath())

	return &Services{
		Post:         postService,
		Memo:         service.NewMemoService(memoRepo),
		Tag:          tagService,
		Category:     categoryService,
		Link:         service.NewLinkService(linkRepo),
		Menu:         service.NewMenuService(menuRepo),
		Theme:        service.NewThemeService(themeRepo, appDir),
		Setting:      settingService,
		Renderer:     renderer,
		Comment:      service.NewCommentService(appDir, commentRepo, postRepo, themeRepo, settingRepo),
		Deploy:       deployService,
		ImageHosting: service.NewImageHostingService(imageHostingRepo),

		SeoSetting:           seoSettingRepo,
		CdnSetting:           cdnSettingRepo,
		PwaSetting:           pwaSettingRepo,
		ImageOptimizeSetting: imageOptimizeSettingRepo,

		warnings: warnings,
	}
}

// warningCollector 暂存渲染警告，每次渲染前清空、渲染后取走。
type warningCollector struct {
	mu   sync.Mutex
	msgs []string
}

func (w *warningCollector) add(msg string) {
	w.mu.Lock()
	w.msgs = append(w.msgs, msg)
	w.mu.Unlock()
}

func (w *warningCollector) reset() {
	w.mu.Lock()
	w.msgs = nil
	w.mu.Unlock()
}

func (w *warningCollector) take() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	msgs := w.msgs
	w.msgs = nil
	return msgs
}

func (s *Server) registerTools() {
	// Core Tools
	s.mcpServer.AddTool(listPostsTool(), listPostsHandler(s.services.Post))
	s.mcpServer.AddTool(getPostTool(), getPostHandler(s.services.Post))
	s.mcpServer.AddTool(createPostTool(), createPostHandler(s.services.Post))
	s.mcpServer.AddTool(updatePostTool(), updatePostHandler(s.services.Post))
	s.mcpServer.AddTool(deletePostTool(), deletePostHandler(s.services.Post))

	s.mcpServer.AddTool(listMemosTool(), listMemosHandler(s.services.Memo))
	s.mcpServer.AddTool(createMemoTool(), createMemoHandler(s.services.Memo))
	s.mcpServer.AddTool(updateMemoTool(), updateMemoHandler(s.services.Memo))
	s.mcpServer.AddTool(deleteMemoTool(), deleteMemoHandler(s.services.Memo))
	s.mcpServer.AddTool(getMemoStatsTool(), getMemoStatsHandler(s.services.Memo))

	// Secondary Tools
	s.mcpServer.AddTool(listTagsTool(), listTagsHandler(s.services.Tag))
	s.mcpServer.AddTool(createTagTool(), createTagHandler(s.services.Tag))
	s.mcpServer.AddTool(updateTagTool(), updateTagHandler(s.services.Tag))
	s.mcpServer.AddTool(deleteTagTool(), deleteTagHandler(s.services.Tag))

	s.mcpServer.AddTool(listCategoriesTool(), listCategoriesHandler(s.services.Category))
	s.mcpServer.AddTool(createCategoryTool(), createCategoryHandler(s.services.Category))
	s.mcpServer.AddTool(updateCategoryTool(), updateCategoryHandler(s.services.Category))
	s.mcpServer.AddTool(deleteCategoryTool(), deleteCategoryHandler(s.services.Category))

	s.mcpServer.AddTool(listLinksTool(), listLinksHandler(s.services.Link))
	s.mcpServer.AddTool(createLinkTool(), createLinkHandler(s.services.Link))
	s.mcpServer.AddTool(updateLinkTool(), updateLinkHandler(s.services.Link))
	s.mcpServer.AddTool(deleteLinkTool(), deleteLinkHandler(s.services.Link))

	s.mcpServer.AddTool(listMenusTool(), listMenusHandler(s.services.Menu))
	s.mcpServer.AddTool(createMenuTool(), createMenuHandler(s.services.Menu))
	s.mcpServer.AddTool(updateMenuTool(), updateMenuHandler(s.services.Menu))
	s.mcpServer.AddTool(deleteMenuTool(), deleteMenuHandler(s.services.Menu))

	// Config Tools
	s.mcpServer.AddTool(listThemesTool(), listThemesHandler(s.services.Theme))
	s.mcpServer.AddTool(getThemeConfigTool(), getThemeConfigHandler(s.services.Theme))
	s.mcpServer.AddTool(updateThemeConfigTool(), updateThemeConfigHandler(s.services.Theme))

	s.mcpServer.AddTool(getSettingsTool(), getSettingsHandler(s.services.Setting))
	s.mcpServer.AddTool(updateSettingsTool(), updateSettingsHandler(s.services.Setting))

	// Comment Tools
	s.mcpServer.AddTool(listCommentsTool(), listCommentsHandler(s.services.Comment))
	s.mcpServer.AddTool(replyCommentTool(), replyCommentHandler(s.services.Comment))
	s.mcpServer.AddTool(deleteCommentTool(), deleteCommentHandler(s.services.Comment))

	s.mcpServer.AddTool(renameMemoTagTool(), renameMemoTagHandler(s.services.Memo))
	s.mcpServer.AddTool(deleteMemoTagTool(), deleteMemoTagHandler(s.services.Memo))
	s.mcpServer.AddTool(uploadImageTool(), uploadImageHandler(s.services.Post, s.services.ImageHosting))
	s.mcpServer.AddTool(updateThemeCustomConfigTool(), updateThemeCustomConfigHandler(s.services.Theme))

	sections := settingsSections(s.services)
	s.mcpServer.AddTool(getSettingsSectionTool(sections), getSettingsSectionHandler(sections))
	s.mcpServer.AddTool(updateSettingsSectionTool(sections), updateSettingsSectionHandler(sections))

	// Advanced Tools
	s.mcpServer.AddTool(renderSiteTool(), renderSiteHandler(s.services.Renderer, s.services.warnings))

	// Deploy Tool (opt-in via DEPLOY_ENABLED=true)
	if IsDeployEnabled() {
		s.mcpServer.AddTool(deploySiteTool(), deploySiteHandler(s.services.Setting, s.services.Deploy, s.services.warnings))
	}
}
