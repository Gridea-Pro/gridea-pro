package engine

import (
	"context"
	"errors"
	"fmt"
	"gridea-pro/backend/internal/domain"
	"gridea-pro/backend/internal/render"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sync/errgroup"
)

// shouldPreserveOnFullClean 判断首次渲染（无 manifest）逐项清理 output 时，某个顶层条目是否属于
// 「用户自定义、非引擎产物」而必须保留。除固定名单外，还覆盖搜索引擎站长验证文件、静态托管配置等
// 常见模式——这些文件一旦被误删，用户的域名验证/收录/CDN 规则就会失效且不易察觉。
func shouldPreserveOnFullClean(name string) bool {
	switch name {
	case "CNAME", ".nojekyll", ".well-known", "ads.txt", "robots.txt",
		"_headers", "_redirects", "favicon.ico", "security.txt",
		".htaccess", "_worker.js", "BingSiteAuth.xml":
		return true
	}
	lower := strings.ToLower(name)
	switch {
	// Google / 百度 / 站长平台的验证文件：google<token>.html、baidu_verify_<token>.html 等
	case strings.HasPrefix(lower, "google") && strings.HasSuffix(lower, ".html"),
		strings.HasPrefix(lower, "baidu_verify"),
		strings.HasPrefix(lower, "baiduverify"),
		strings.HasPrefix(lower, "yandex_") && strings.HasSuffix(lower, ".html"),
		strings.HasSuffix(lower, ".txt") && strings.Contains(lower, "verification"):
		return true
	}
	return false
}

// Engine 渲染协调器，组合各个独立的渲染子模块
type Engine struct {
	appDir string

	// 子模块
	dataBuilder   *TemplateDataBuilder
	pageRenderer  *PageRenderer
	seoGenerator  *SeoGenerator
	pwaGenerator  *PwaGenerator
	searchBuilder *SearchIndexBuilder
	assetManager  *AssetManager

	// 主题配置
	themeConfigService *ThemeConfigService

	// 仓库引用（仅用于 RenderAll 获取数据）
	postRepo       domain.PostRepository
	themeRepo      domain.ThemeRepository
	seoSettingRepo domain.SeoSettingRepository
	cdnSettingRepo domain.CdnSettingRepository
	pwaSettingRepo domain.PwaSettingRepository

	// 主题渲染器
	renderer     render.ThemeRenderer
	currentTheme string
	logger       *slog.Logger

	// 渲染串行化 + 请求合并（single-flight / coalesce pattern）：
	// - 同一时刻最多一个 renderAllImpl 在运行
	// - 渲染期间到达的新请求不启动新渲染，仅将 pending 置 1
	// - 当前渲染结束时若 pending=1，则再跑一次把累积请求一次性覆盖
	// - N 个并发请求最多产生 2 次实际渲染（当前 + 合并一次）
	// 调用方等待当前渲染（+合并渲染，如有）完成后返回，保证请求被覆盖
	renderMu sync.Mutex
	pending  atomic.Int32

	// 渲染产物跟踪器（单次渲染内共享）
	manifest *RenderManifest

	// onWarning 上报面向用户的渲染警告。用回调注入而不是直接 EventsEmit，
	// 是为了让 engine 包不依赖 wails runtime（与 deploy.LogFunc 同样的考虑）。
	onWarning func(string)
}

// SetWarningHandler 注入渲染警告的上报通道。
// 不注入时警告只留在日志里，渲染行为不受影响。
func (s *Engine) SetWarningHandler(fn func(string)) {
	s.onWarning = fn
}

// reportWarnings 把本次渲染累积的警告推给上层展示。
func (s *Engine) reportWarnings() {
	warnings := s.pageRenderer.TakeWarnings()
	if s.onWarning == nil {
		return
	}
	for _, w := range warnings {
		s.onWarning(w)
	}
}

func New(
	appDir string,
	postRepo domain.PostRepository,
	themeRepo domain.ThemeRepository,
	settingRepo domain.SettingRepository,
) *Engine {
	themeConfigService := NewThemeConfigService(appDir)
	dataBuilder := NewTemplateDataBuilder(postRepo, themeRepo, settingRepo, themeConfigService)
	pageRenderer := NewPageRenderer(appDir, dataBuilder)

	return &Engine{
		appDir:             appDir,
		postRepo:           postRepo,
		themeRepo:          themeRepo,
		dataBuilder:        dataBuilder,
		pageRenderer:       pageRenderer,
		seoGenerator:       NewSeoGenerator(),
		pwaGenerator:       NewPwaGenerator(appDir),
		searchBuilder:      NewSearchIndexBuilder(),
		assetManager:       NewAssetManager(appDir, themeConfigService),
		themeConfigService: themeConfigService,
		logger:             slog.Default(),
	}
}

// SetMenuRepo 设置菜单仓库
func (s *Engine) SetMenuRepo(menuRepo domain.MenuRepository) {
	s.dataBuilder.SetMenuRepo(menuRepo)
}

// SetCommentRepo 设置评论仓库
func (s *Engine) SetCommentRepo(commentRepo domain.CommentRepository) {
	s.dataBuilder.SetCommentRepo(commentRepo)
}

// SetLinkRepo 设置友链仓库
func (s *Engine) SetLinkRepo(linkRepo domain.LinkRepository) {
	s.dataBuilder.SetLinkRepo(linkRepo)
}

// SetTagRepo 设置标签仓库
func (s *Engine) SetTagRepo(tagRepo domain.TagRepository) {
	s.dataBuilder.SetTagRepo(tagRepo)
}

// SetMemoRepo 设置闪念仓库
func (s *Engine) SetMemoRepo(memoRepo domain.MemoRepository) {
	s.dataBuilder.SetMemoRepo(memoRepo)
}

// SetCategoryRepo 设置分类仓库
func (s *Engine) SetCategoryRepo(categoryRepo domain.CategoryRepository) {
	s.dataBuilder.SetCategoryRepo(categoryRepo)
}

// SetSeoSettingRepo 设置 SEO 设置仓库
func (s *Engine) SetSeoSettingRepo(repo domain.SeoSettingRepository) {
	s.seoSettingRepo = repo
}

// SetCdnSettingRepo 设置 CDN 设置仓库
func (s *Engine) SetCdnSettingRepo(repo domain.CdnSettingRepository) {
	s.cdnSettingRepo = repo
}

// SetPwaSettingRepo 设置 PWA 设置仓库
func (s *Engine) SetPwaSettingRepo(repo domain.PwaSettingRepository) {
	s.pwaSettingRepo = repo
}

// SetTheme 设置主题并初始化渲染器
func (s *Engine) SetTheme(themeName string) error {
	factory := render.NewRendererFactory(s.appDir, themeName)

	// 检测当前主题的引擎类型
	engineType, err := factory.GetEngineType()
	if err != nil {
		return fmt.Errorf("检测引擎类型失败: %w", err)
	}

	// 缓存检查：主题未变更 且 引擎类型一致时，清除缓存后返回
	if s.renderer != nil && s.currentTheme == themeName && s.renderer.GetEngineType() == engineType {
		s.renderer.ClearCache()
		return nil
	}

	renderer, err := factory.CreateRenderer()
	if err != nil {
		return fmt.Errorf("创建渲染器失败: %w", err)
	}
	s.renderer = renderer
	s.currentTheme = themeName
	s.pageRenderer.SetRenderer(renderer)
	s.logger.Info(fmt.Sprintf("✅ 使用 %s 引擎渲染主题: %s", renderer.GetEngineType(), themeName))
	return nil
}

// RenderAll 对外的渲染入口，提供 single-flight + coalesce 并发语义。
//
// 模式说明（经典的"pending 位 + Swap"合并模式）：
//  1. 进入时先把 pending 置 1，表示"我需要一次渲染覆盖我"
//  2. 拿到 renderMu 后 Swap(0)：
//     - 返回 1 → 说明还没人覆盖我的请求，由我来渲染
//     - 返回 0 → 说明前一个渲染者的 Swap(0) 之后我的 Store(1) 才到达，
//     且在我等锁时已经有别的渲染者看见并处理了，可以安全跳过
//  3. N 个并发请求最多产生 2 次实际渲染（首次 + 合并一次）
//
// 详见 Engine 结构体中 renderMu / pending 字段注释。
func (s *Engine) RenderAll(ctx context.Context) error {
	// 登记"我需要渲染"。这必须在 Lock 之前做，
	// 确保在锁持有者的 Swap(0) 与我自己的 Swap(0) 之间的任何时刻 pending 都是 1。
	s.pending.Store(1)

	s.renderMu.Lock()
	defer s.renderMu.Unlock()

	// 把 pending 取走（Swap）：
	// - 若拿到 1：需要实际渲染一次，这次渲染会覆盖所有在此之前 Store(1) 的请求
	// - 若拿到 0：前面的渲染者已经把我们的请求一起覆盖了，直接返回
	if s.pending.Swap(0) == 0 {
		s.logger.Info("渲染请求已被上一次渲染覆盖，跳过")
		return nil
	}

	return s.renderAllImpl(ctx)
}

// renderAllImpl 实际的渲染实现，由 RenderAll 在持有 renderMu 时调用
func (s *Engine) renderAllImpl(ctx context.Context) error {
	startTime := time.Now()
	// 获取数据
	posts, err := s.postRepo.GetAll(ctx)
	if err != nil {
		return fmt.Errorf("获取文章失败: %w", err)
	}

	themeConfig, err := s.themeRepo.GetConfig(ctx)
	if err != nil {
		return fmt.Errorf("获取主题配置失败: %w", err)
	}

	// 初始化渲染器
	if err := s.SetTheme(themeConfig.ThemeName); err != nil {
		return fmt.Errorf("初始化渲染器失败: %w", err)
	}

	// 在清理旧产物前检查公开地址，避免错误配置导致一次不完整的发布。
	var seoSetting domain.SeoSetting
	if s.seoSettingRepo != nil {
		seoSetting, err = s.seoSettingRepo.GetSeoSetting(ctx)
		if err != nil {
			return fmt.Errorf("读取 SEO/GEO 设置失败: %w", err)
		}
		seoSetting.AgentSearchURL, err = domain.NormalizeAgentSearchURL(seoSetting.AgentSearchURL)
		if err != nil {
			return err
		}
	}
	buildDir := filepath.Join(s.appDir, DirOutput)

	// 基于上次 manifest 的增量清理：
	// - 首次渲染（无 manifest）：使用一次 RemoveAll 兜底，保证从旧版本升级上来不残留
	// - 非首次：延后到渲染结束后按 manifest diff 精确清理孤儿，
	//   期间保留用户放在 output 里的自定义文件（CNAME、ads.txt 等）
	previousManifest, err := LoadPreviousManifest(s.appDir)
	if err != nil {
		s.logger.Warn("读取上次渲染 manifest 失败，降级为全量清理", "error", err)
		previousManifest = nil
	}
	if previousManifest == nil {
		// 首次渲染（或 manifest 丢失/损坏被当作首次）：不能 RemoveAll 整个 buildDir，
		// 否则会删掉用户放在 output 里的自定义文件（CNAME、ads.txt、.well-known 等静态托管必需文件、
		// 以及搜索引擎站长验证文件）。改为逐项清理，保留这些用户文件，兼顾"清旧产物"与"不误删用户文件"。
		if entries, derr := os.ReadDir(buildDir); derr == nil {
			for _, e := range entries {
				if shouldPreserveOnFullClean(e.Name()) {
					continue
				}
				_ = os.RemoveAll(filepath.Join(buildDir, e.Name()))
			}
		}
	}
	_ = os.MkdirAll(buildDir, 0755)

	// 初始化本次渲染的 tracker，注入到各子模块。
	// 带上上一轮清单：未变化的文件可直接复用已算好的 SHA，省去重复读盘。
	s.manifest = NewRenderManifestWithPrevious(buildDir, previousManifest)
	s.pageRenderer.SetManifest(s.manifest)
	s.assetManager.SetManifest(s.manifest)
	s.seoGenerator.SetManifest(s.manifest)
	s.pwaGenerator.SetManifest(s.manifest)
	s.searchBuilder.SetManifest(s.manifest)

	var errs error

	// 1. 复制主题资源
	if err := s.assetManager.CopyThemeAssets(buildDir, themeConfig.ThemeName); err != nil {
		errs = errors.Join(errs, fmt.Errorf("复制主题资源失败: %w", err))
		s.logger.Error(fmt.Sprintf("警告：复制主题资源失败: %v", err))
	}

	// 2. 复制站点静态资源（images、media 等）
	if err := s.assetManager.CopySiteAssets(buildDir); err != nil {
		errs = errors.Join(errs, fmt.Errorf("复制站点资源失败: %w", err))
		s.logger.Error(fmt.Sprintf("警告：复制站点资源失败: %v", err))
	}

	// 3. 构建模板数据
	templateData, err := s.dataBuilder.Build(ctx, posts, themeConfig)
	if err != nil {
		return fmt.Errorf("构建模板数据失败: %w", err)
	}
	templateData.ThemePages = s.pageRenderer.ThemePageSlugs(templateData.ThemeConfig)
	s.pageRenderer.PrepareRootPaths(templateData)

	// 4. 初始化 HTML 后处理器（SEO + CDN + PWA）
	var postProcessor *HtmlPostProcessor
	var pwaSetting domain.PwaSetting
	templateData.ThemeConfig.AgentSearchEndpoint = seoSetting.AgentSearchEndpoint(templateData.ThemeConfig.Domain)
	{
		var cdnSetting domain.CdnSetting
		if s.cdnSettingRepo != nil {
			cdnSetting, _ = s.cdnSettingRepo.GetCdnSetting(ctx)
		}
		if s.pwaSettingRepo != nil {
			pwaSetting, _ = s.pwaSettingRepo.GetPwaSetting(ctx)
		}
		avatar, _ := templateData.Site.CustomConfig["avatar"].(string)
		themeVersion := ""
		if themes, err := s.themeRepo.GetAll(ctx); err == nil {
			for _, t := range themes {
				if t.Folder == themeConfig.ThemeName || t.Name == themeConfig.ThemeName {
					themeVersion = t.Version
					break
				}
			}
		}
		postProcessor = NewHtmlPostProcessor(
			&seoSetting, &cdnSetting, &pwaSetting,
			templateData.ThemeConfig.Domain,
			templateData.ThemeConfig.SiteName,
			templateData.ThemeConfig.SiteDescription,
			templateData.ThemeConfig.Language,
			avatar,
			templateData.ThemeConfig.ThemeName,
			themeVersion,
			themeConfig.KatexEnabled,
		)
		postProcessor.SetAuthor(themeConfig.SiteAuthor)
		s.pageRenderer.SetPostProcessor(postProcessor)
	}

	type renderTask struct {
		name string
		fn   func() error
	}

	// 核心业务：列表类页面渲染
	tasks := []renderTask{
		{"首页", func() error { return s.pageRenderer.RenderIndex(ctx, buildDir, templateData) }},
		{"博客列表页", func() error { return s.pageRenderer.RenderBlog(ctx, buildDir, templateData) }},
		{"标签页", func() error { return s.pageRenderer.RenderTags(ctx, buildDir, templateData, themeConfig) }},
		{"分类总览页", func() error { return s.pageRenderer.RenderCategories(ctx, buildDir, templateData) }},
		{"归档页", func() error { return s.pageRenderer.RenderArchives(ctx, buildDir, templateData) }},
		{"标签文章页", func() error { return s.pageRenderer.RenderTagPages(ctx, buildDir, templateData, themeConfig) }},
		{"分类文章页", func() error { return s.pageRenderer.RenderCategoryPages(ctx, buildDir, templateData) }},
	}

	for _, task := range tasks {
		if err := task.fn(); err != nil {
			errs = errors.Join(errs, fmt.Errorf("%s失败: %w", task.name, err))
			s.logger.Error(fmt.Sprintf("警告：%s失败: %v", task.name, err))
		}
	}

	// 渲染文章详情页 (并发)。
	// 用派生 gCtx：任一篇渲染返回 error 时 errgroup 会自动 cancel gCtx，
	// 让其他在跑的 goroutine 在 RenderPost 的 ctx.Err() 检查处尽早退出；
	// 外层 ctx 被取消（"取消发布"）时同样能传导进每个 goroutine。
	g, gCtx := errgroup.WithContext(ctx)
	g.SetLimit(runtime.NumCPU())

	// 推荐阅读依赖全站文章，渲染各篇前一次算好
	s.pageRenderer.SetRelatedPosts(computeRelatedPosts(templateData.Posts))

	for _, post := range posts {
		if !post.Published || s.pageRenderer.SkipPost(post.FileName) {
			continue
		}
		p := post
		g.Go(func() error {
			if err := s.pageRenderer.RenderPost(gCtx, buildDir, p, templateData); err != nil {
				s.logger.Error(fmt.Sprintf("rendering post %s: %v", p.Title, err))
				return fmt.Errorf("rendering post %s: %w", p.Title, err)
			}
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		errs = errors.Join(errs, err)
	}

	// 完全独立、无依赖的页面与元数据生成
	asyncTasks := []renderTask{
		{"友链页", func() error { return s.pageRenderer.RenderFriends(ctx, buildDir, templateData) }},
		// 闪念页与搜索数据串行：search.json 只在闪念页真正生成后才收录闪念，避免搜索结果指向不存在的页面
		{"闪念页与搜索数据(search.json)", func() error {
			memosWritten, memosErr := s.pageRenderer.RenderMemosPage(ctx, buildDir, templateData)
			searchErr := s.searchBuilder.RenderSearchJSON(buildDir, templateData, memosWritten)
			return errors.Join(memosErr, searchErr)
		}},
		{"主题页面", func() error { return s.pageRenderer.RenderThemePages(ctx, buildDir, templateData) }},
		{"404页面", func() error { return s.pageRenderer.Render404(buildDir, templateData) }},
		{"RSS订阅(feed.xml)", func() error {
			if !templateData.ThemeConfig.FeedEnabled {
				return nil
			}
			return s.seoGenerator.RenderRSS(buildDir, templateData)
		}},
		{"站点地图(sitemap.xml)", func() error {
			if !seoSetting.SitemapEnabled {
				return nil
			}
			return s.seoGenerator.RenderSitemap(buildDir, templateData)
		}},
		{"Robots(robots.txt)", func() error {
			if !seoSetting.RobotsEnabled {
				return nil
			}
			return s.seoGenerator.RenderRobotsTxt(buildDir, templateData, seoSetting.RobotsCustom)
		}},
		{"Agent 搜索端点(/.well-known/search)", func() error {
			if !seoSetting.AgentSearchEnabled {
				return nil
			}
			return s.seoGenerator.RenderAgentSearch(buildDir, templateData, themeConfig.SiteAuthor)
		}},
		{"Google 站长验证文件", func() error {
			return s.seoGenerator.RenderGoogleVerificationFile(buildDir, seoSetting.GoogleSearchConsoleCode)
		}},
		{"llms.txt", func() error {
			if !seoSetting.LlmsTxtEnabled {
				return nil
			}
			// 用户在 static/ 里放了自己写的 llms.txt：以用户的为准（CopySiteAssets 已发布）
			if _, err := os.Stat(filepath.Join(s.appDir, DirStatic, LlmsTxtFileName)); err == nil {
				s.logger.Info("static/llms.txt 已存在，使用自定义文件，跳过自动生成")
				return nil
			}
			summary := strings.TrimSpace(seoSetting.MetaDescription)
			if summary == "" {
				summary = templateData.ThemeConfig.SiteDescription
			}
			return s.seoGenerator.RenderLlmsTxt(buildDir, templateData, LlmsTxtOptions{
				Summary:            summary,
				Extra:              seoSetting.LlmsTxtExtra,
				OptionalCategories: seoSetting.LlmsTxtOptionalCategories,
			})
		}},
		{"PWA Manifest(manifest.json)", func() error {
			if pwaSetting.Enabled {
				return s.pwaGenerator.RenderManifest(buildDir, &pwaSetting, templateData.ThemeConfig.SiteName, templateData.ThemeConfig.Language)
			}
			return nil
		}},
		{"PWA iOS 启动图", func() error {
			if pwaSetting.Enabled {
				return s.pwaGenerator.RenderAppleSplash(buildDir, &pwaSetting)
			}
			return nil
		}},
		{"PWA OfflinePage(offline.html)", func() error {
			if pwaSetting.Enabled {
				// sw.js 的 install 事件会执行 cache.add('/offline.html')，浏览器对 404 会 reject，
				// 导致整个 Service Worker 安装失败、永不激活。因此开启 PWA 时必须一并生成离线页。
				return s.pwaGenerator.RenderOfflinePage(buildDir, templateData.ThemeConfig.SiteName, pwaSetting.ThemeColor)
			}
			return nil
		}},
	}

	// 并发跑独立任务：刻意不使用 errgroup，避免单个任务失败通过 errgroup.WithContext
	// 取消其他任务（asyncTasks 里任一任务失败不影响其余的渲染产物）。
	// 限流 10 并发，错误各自聚合后一次性加入 errs。
	const asyncConcurrency = 10
	var (
		asyncWG sync.WaitGroup
		asyncMu sync.Mutex
		sem     = make(chan struct{}, asyncConcurrency)
	)

	for _, task := range asyncTasks {
		t := task
		asyncWG.Go(func() {
			select {
			case <-ctx.Done():
				asyncMu.Lock()
				errs = errors.Join(errs, ctx.Err())
				asyncMu.Unlock()
				return
			case sem <- struct{}{}:
			}
			defer func() { <-sem }()

			if err := t.fn(); err != nil {
				s.logger.Error(fmt.Sprintf("警告：%s并发生成失败: %v", t.name, err))
				asyncMu.Lock()
				errs = errors.Join(errs, fmt.Errorf("%s失败: %w", t.name, err))
				asyncMu.Unlock()
			}
		})
	}
	asyncWG.Wait()

	// CSS 合并压缩（后处理）
	themePath := filepath.Join(s.appDir, DirThemes, themeConfig.ThemeName)
	if err := s.assetManager.BundleCSS(buildDir, themePath); err != nil {
		s.logger.Warn("CSS bundle 失败，使用原始文件", "error", err)
	}

	// sw.js 最后生成：缓存版本号取自本次全部产物的指纹，必须等其他文件都写完。
	if pwaSetting.Enabled {
		if err := s.pwaGenerator.RenderServiceWorker(buildDir, s.manifest.ContentVersion(serviceWorkerFile)); err != nil {
			s.logger.Error(fmt.Sprintf("警告：PWA ServiceWorker(sw.js)生成失败: %v", err))
			errs = errors.Join(errs, fmt.Errorf("PWA ServiceWorker(sw.js)失败: %w", err))
		}
	}

	// 基于 manifest diff 精确清理上次有、本次没的孤儿文件
	// （用户放在 output 里的自定义文件不在 manifest 中，永远不会被触碰）
	if previousManifest != nil {
		if removed := CleanOrphans(buildDir, previousManifest, s.manifest); removed > 0 {
			s.logger.Info(fmt.Sprintf("已清理 %d 个不再需要的旧渲染产物", removed))
		}
	}

	// 保存本次 manifest，下次渲染开始时据此做 diff
	if err := s.manifest.Save(s.appDir); err != nil {
		s.logger.Warn("保存渲染 manifest 失败", "error", err)
	}

	s.reportWarnings()

	totalDuration := time.Since(startTime)
	s.logger.Info(fmt.Sprintf("渲染完成，共 %d 篇文章，耗时: %v", len(posts), totalDuration))
	return errs
}
