package engine

import (
	"bytes"
	"context"
	"fmt"
	"gridea-pro/backend/internal/domain"
	"gridea-pro/backend/internal/render"
	"gridea-pro/backend/internal/template"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"golang.org/x/sync/errgroup"
)

// PageRenderer 负责将模板数据渲染为 HTML 页面并写入文件
type PageRenderer struct {
	renderer      render.ThemeRenderer
	dataBuilder   *TemplateDataBuilder
	appDir        string
	logger        *slog.Logger
	postProcessor *HtmlPostProcessor
	manifest      *RenderManifest

	// 推荐阅读：每次构建前由 SetRelatedPosts 整体替换，渲染文章时只读
	related map[string][]template.SimplePostView

	// 精简模式下因网址冲突不渲染的文章与标签，由 PrepareRootPaths 在每次构建前整体替换，渲染时只读
	skipPosts map[string]bool
	skipTags  map[string]bool

	// 面向用户的渲染警告。渲染子任务之间是并发的，累积时需要加锁。
	warnMu   sync.Mutex
	warnings []string
}

// addWarning 记录一条需要让用户看见的渲染警告。
// 与 logger 的区别在于：这些会被上层取走并推到界面上，而不是只留在日志里。
func (r *PageRenderer) addWarning(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	r.warnMu.Lock()
	r.warnings = append(r.warnings, msg)
	r.warnMu.Unlock()
	r.logger.Warn(msg)
}

// TakeWarnings 取走本次渲染累积的警告并清空，供上层上报给用户。
func (r *PageRenderer) TakeWarnings() []string {
	r.warnMu.Lock()
	defer r.warnMu.Unlock()
	w := r.warnings
	r.warnings = nil
	return w
}

// hasTemplate 判断当前主题是否提供了某个模板（覆盖三种模板引擎的扩展名）。
func (r *PageRenderer) hasTemplate(themeName, name string) bool {
	// 扩展名必须覆盖 jinja2_renderer 的解析列表（.html/.jinja2/.j2）与另外两种引擎，
	// 漏一个就会把「主题其实有这个模板」误判成缺失，进而错误回退。
	for _, ext := range []string{".html", ".ejs", ".gohtml", ".jinja2", ".j2"} {
		if _, err := os.Stat(filepath.Join(r.appDir, DirThemes, themeName, DirTemplates, name+ext)); err == nil {
			return true
		}
	}
	return false
}

// resolveTemplate 选择实际可用的模板名：preferred 缺失时回退到 fallback。
// 两者都缺失时仍返回 preferred，让渲染报出「模板不存在」这个真正的原因。
func (r *PageRenderer) resolveTemplate(themeName, preferred, fallback string) (name string, fellBack bool) {
	if r.hasTemplate(themeName, preferred) {
		return preferred, false
	}
	if r.hasTemplate(themeName, fallback) {
		return fallback, true
	}
	return preferred, false
}

// categoriesAsTags 把分类列表转成 TagView。
// 仅用于回退到标签模板时——标签模板读的是 tags 变量，不转换的话页面会是空的。
func categoriesAsTags(cats []template.CategoryView) []template.TagView {
	out := make([]template.TagView, 0, len(cats))
	for _, c := range cats {
		out = append(out, template.TagView{
			Name:  c.Name,
			Slug:  c.Slug,
			Link:  c.Link,
			Count: c.Count,
		})
	}
	return out
}

// NewPageRenderer 创建 PageRenderer
func NewPageRenderer(appDir string, dataBuilder *TemplateDataBuilder) *PageRenderer {
	return &PageRenderer{
		appDir:      appDir,
		dataBuilder: dataBuilder,
		logger:      slog.Default(),
	}
}

// SetRenderer 设置模板渲染器
func (r *PageRenderer) SetRenderer(renderer render.ThemeRenderer) {
	r.renderer = renderer
}

// SetPostProcessor 设置 HTML 后处理器
func (r *PageRenderer) SetPostProcessor(pp *HtmlPostProcessor) {
	r.postProcessor = pp
}

// SetManifest 设置渲染产物跟踪器
// SetRelatedPosts 设置本次构建的推荐阅读结果（fileName → 推荐列表）。须在并发渲染文章前调用。
func (r *PageRenderer) SetRelatedPosts(related map[string][]template.SimplePostView) {
	r.related = related
}

func (r *PageRenderer) SetManifest(m *RenderManifest) {
	r.manifest = m
}

// postProcess 对渲染后的 HTML 进行后处理
// desc 为该页的 meta description，传空则文章页用文章摘要、其余页用站点描述。
func (r *PageRenderer) postProcess(html, pageType, pageURL string, post *template.PostView, desc string) string {
	if r.postProcessor == nil {
		return html
	}
	return r.postProcessor.ProcessPage(html, pageType, pageURL, post, desc)
}

// bufferPool optimizes memory usage for large strings
var bufferPool = sync.Pool{
	New: func() interface{} {
		return new(bytes.Buffer)
	},
}

// ─── 分页辅助函数 ─────────────────────────────────────────────────────────────

// buildPagination 构建分页信息对象
// baseURL 是第 1 页的 URL（如 "/"、"/archives/"、"/tag/Go/"），以 / 结尾
func buildPagination(currentPage, totalPages, totalPosts int, baseURL string) template.PaginationView {
	pv := template.PaginationView{
		CurrentPage: currentPage,
		TotalPages:  totalPages,
		TotalPosts:  totalPosts,
		HasPrev:     currentPage > 1,
		HasNext:     currentPage < totalPages,
	}
	if pv.HasPrev {
		if currentPage == 2 {
			pv.PrevURL = baseURL // 第 2 页的上一页是首页(baseURL)
		} else {
			pv.PrevURL = fmt.Sprintf("%spage/%d/", baseURL, currentPage-1)
		}
		pv.Prev = pv.PrevURL
	}
	if pv.HasNext {
		pv.NextURL = fmt.Sprintf("%spage/%d/", baseURL, currentPage+1)
		pv.Next = pv.NextURL
	}
	return pv
}

// pageSize 返回有效的分页大小，0 或负数时使用 defaultSize
func pageSize(configured, defaultSize int) int {
	if configured <= 0 {
		return defaultSize
	}
	return configured
}

// ─── 通用分页渲染 ─────────────────────────────────────────────────────────────

// paginatedRenderConfig 定义分页渲染的参数
type paginatedRenderConfig struct {
	// templateName 模板名称（如 "index"、"blog"、"archives"）
	templateName string
	// baseURL 第1页的规范 URL（如 "/"、"/post/"），用于构建分页链接
	baseURL string
	// firstPageDir 第1页输出的目录（已包含 buildDir 前缀）
	firstPageDir string
	// pageBaseDir 次页输出的目录前缀（page/2/ 等相对于此路径）
	pageBaseDir string
	// pageSize 每页文章数
	pageSize int
	// items 要分页的文章列表
	items []template.PostView
	// baseData 渲染基础数据（会被 copy，不修改原始数据）
	baseData *template.TemplateData
	// description 各页共用的 meta description；空则用站点描述（首页）
	description string
}

// renderPaginated 通用分页渲染逻辑
func (r *PageRenderer) renderPaginated(ctx context.Context, cfg paginatedRenderConfig) error {
	total := len(cfg.items)
	totalPages := (total + cfg.pageSize - 1) / cfg.pageSize
	if totalPages < 1 {
		totalPages = 1
	}

	// 第1页目录在循环外预先创建
	if err := os.MkdirAll(cfg.firstPageDir, 0755); err != nil {
		return err
	}

	for page := 1; page <= totalPages; page++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		start := (page - 1) * cfg.pageSize
		end := start + cfg.pageSize
		if end > total {
			end = total
		}

		pageData := *cfg.baseData
		if total > 0 {
			pageData.Posts = cfg.items[start:end]
		} else {
			pageData.Posts = nil
		}
		// 如果 baseData 预置了按年归档（仅归档页）则按当前页的 posts 重建，避免每页都吐出全量
		if len(cfg.baseData.Archives) > 0 {
			pageData.Archives = buildArchivesByYear(pageData.Posts)
		}
		pageData.Pagination = buildPagination(page, totalPages, total, cfg.baseURL)

		html, err := r.renderer.Render(cfg.templateName, &pageData)
		if err != nil {
			return fmt.Errorf("%s 第 %d 页渲染失败: %w", cfg.templateName, page, err)
		}

		// 后处理：SEO 注入 + CDN URL 重写
		pageURL := cfg.baseURL
		if page > 1 {
			pageURL = fmt.Sprintf("%spage/%d/", cfg.baseURL, page)
		}
		html = r.postProcess(html, cfg.templateName, pageURL, nil, cfg.description)

		var outDir string
		if page == 1 {
			outDir = cfg.firstPageDir
		} else {
			outDir = filepath.Join(cfg.pageBaseDir, "page", fmt.Sprintf("%d", page))
			if err := os.MkdirAll(outDir, 0755); err != nil {
				return err
			}
		}

		// 用 IIFE 限定 buf 的作用域，让 defer bufferPool.Put 在每一页写完后立即触发，
		// panic 安全且与 RenderPost/RenderTags/RenderFriends 等其他位置风格一致。
		if writeErr := func() error {
			buf := bufferPool.Get().(*bytes.Buffer)
			defer bufferPool.Put(buf)
			buf.Reset()
			buf.WriteString(html)
			return r.manifest.WriteFile(filepath.Join(outDir, FileIndexHTML), buf.Bytes(), 0644)
		}(); writeErr != nil {
			return writeErr
		}
	}
	return nil
}

// ─── 页面渲染函数 ─────────────────────────────────────────────────────────────

// RenderIndex 渲染首页（支持分页）
func (r *PageRenderer) RenderIndex(ctx context.Context, buildDir string, data *template.TemplateData) error {
	listPosts := getVisiblePosts(data.Posts)

	err := r.renderPaginated(ctx, paginatedRenderConfig{
		templateName: "index",
		baseURL:      "/",
		firstPageDir: buildDir,
		pageBaseDir:  buildDir,
		pageSize:     pageSize(data.ThemeConfig.PostPageSize, 10),
		items:        listPosts,
		baseData:     data,
	})
	if err != nil {
		r.logger.Error(fmt.Sprintf("❌ 首页渲染失败: %v，使用简单模板", err))
		return r.renderSimpleIndex(buildDir, data)
	}

	total := len(listPosts)
	totalPages := (total + pageSize(data.ThemeConfig.PostPageSize, 10) - 1) / pageSize(data.ThemeConfig.PostPageSize, 10)
	if totalPages < 1 {
		totalPages = 1
	}
	r.logger.Info(fmt.Sprintf("✅ 首页渲染成功（共 %d 页）", totalPages))
	return nil
}

// RenderPost 渲染文章详情页。
// ctx 用于配合外层并发 errgroup 的取消语义：用户在"取消发布"按下后，
// 后续 goroutine 进来直接短路，不浪费 CPU 把整批文章渲染完。
func (r *PageRenderer) RenderPost(ctx context.Context, buildDir string, post domain.Post, baseData *template.TemplateData) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	// 创建文章专属数据
	postData := *baseData
	postData.Post = r.dataBuilder.ConvertPost(post, domain.ThemeConfig{
		PostPath:     baseData.ThemeConfig.PostPath,
		TagPath:      baseData.ThemeConfig.TagPath,
		CategoryPath: baseData.ThemeConfig.CategoryPath,
		DateFormat:   baseData.ThemeConfig.DateFormat,
	}, nil) // categoryByID 传 nil，ConvertPost 自动使用 Build() 阶段缓存的映射
	postData.SiteTitle = postData.Post.Title + " | " + baseData.ThemeConfig.SiteName

	// 检查主题是否有与文章同名的专属模板（如 about.html、privacy.html）
	// 有则使用专属模板渲染，且不显示上一篇/下一篇
	// 排除通用模板名（post、index、blog 等），避免误匹配
	templateName := "post"
	isSpecialPage := false
	commonTemplates := map[string]bool{
		"post": true, "index": true, "blog": true, "tag": true, "tags": true,
		"category": true, "categories": true, "archives": true, "links": true, "memos": true,
		"404": true, "base": true,
	}
	if !commonTemplates[post.FileName] {
		themeName := baseData.ThemeConfig.ThemeName
		for _, ext := range []string{".html", ".ejs", ".gohtml"} {
			tmplPath := filepath.Join(r.appDir, DirThemes, themeName, DirTemplates, post.FileName+ext)
			if _, err := os.Stat(tmplPath); err == nil {
				templateName = post.FileName
				isSpecialPage = true
				break
			}
		}
	}

	// 仅普通文章计算上一篇/下一篇与推荐阅读
	if !isSpecialPage {
		postData.Post.RelatedPosts = r.related[post.FileName]
		visiblePosts := getVisiblePosts(baseData.Posts)
		for i, pv := range visiblePosts {
			if pv.FileName == post.FileName {
				if i > 0 {
					prev := visiblePosts[i-1]
					postData.Post.PrevPost = &template.SimplePostView{
						Title:    prev.Title,
						Link:     prev.Link,
						FileName: prev.FileName,
						Feature:  prev.Feature,
					}
				}
				if i < len(visiblePosts)-1 {
					next := visiblePosts[i+1]
					postData.Post.NextPost = &template.SimplePostView{
						Title:    next.Title,
						Link:     next.Link,
						FileName: next.FileName,
						Feature:  next.Feature,
					}
				}
				break
			}
		}
	}

	// 创建目录
	postPath := baseData.ThemeConfig.PostPath
	postDir := filepath.Join(buildDir, postPath, post.FileName)
	if err := os.MkdirAll(postDir, 0755); err != nil {
		return err
	}

	buf := bufferPool.Get().(*bytes.Buffer)
	buf.Reset()
	defer bufferPool.Put(buf)

	html, err := r.renderer.Render(templateName, &postData)
	if err != nil {
		r.logger.Error(fmt.Sprintf("文章模板渲染失败: %v，使用简单模板", err))
		return r.renderSimplePost(postDir, &postData, isSpecialPage)
	}

	// 后处理：SEO 注入 + CDN URL 重写
	postURL := sectionURL(postPath, post.FileName)
	html = r.postProcess(html, "post", postURL, &postData.Post, "")

	buf.WriteString(html)
	indexPath := filepath.Join(postDir, FileIndexHTML)
	if err := r.manifest.WriteFile(indexPath, buf.Bytes(), 0644); err != nil {
		return err
	}

	// 精简模式：旧网址 /post/xxx/ 跳到新网址。名为 page 的文章跳过，/post/page/ 是博客列表的分页目录。
	if postPath == "" && post.FileName != "page" {
		oldDir := filepath.Join(buildDir, DefaultPostPath, post.FileName)
		if err := r.writeRedirect(oldDir, postURL, baseData.ThemeConfig.Domain); err != nil {
			return err
		}
	}

	return nil
}

// RenderBlog 渲染博客列表页（支持分页）
func (r *PageRenderer) RenderBlog(ctx context.Context, buildDir string, data *template.TemplateData) error {
	// 先用空数据测试模板是否存在
	_, err := r.renderer.Render("blog", data)
	if err != nil {
		r.logger.Error(fmt.Sprintf("博客列表页模板不存在或渲染失败: %v，跳过", err))
		return nil
	}

	postPath := blogListPath(data.ThemeConfig.PostPath)

	listPosts := getVisiblePosts(data.Posts)

	blogDir := filepath.Join(buildDir, postPath)
	err = r.renderPaginated(ctx, paginatedRenderConfig{
		templateName: "blog",
		baseURL:      "/" + postPath + "/",
		firstPageDir: blogDir,
		pageBaseDir:  blogDir,
		pageSize:     pageSize(data.ThemeConfig.PostPageSize, 10),
		items:        listPosts,
		baseData:     data,
		description:  blogPageDesc(data, listPosts),
	})
	if err != nil {
		r.logger.Error(fmt.Sprintf("博客列表页渲染失败: %v，跳过", err))
		return nil
	}

	total := len(listPosts)
	size := pageSize(data.ThemeConfig.PostPageSize, 10)
	totalPages := (total + size - 1) / size
	if totalPages < 1 {
		totalPages = 1
	}
	r.logger.Info(fmt.Sprintf("✅ 博客列表页渲染成功（共 %d 页）", totalPages))
	return nil
}

// RenderTags 渲染标签列表页
func (r *PageRenderer) RenderTags(ctx context.Context, buildDir string, data *template.TemplateData, _ domain.ThemeConfig) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}

	html, err := r.renderer.Render("tags", data)
	if err != nil {
		r.logger.Error(fmt.Sprintf("标签列表页模板不存在或渲染失败: %v，跳过", err))
		return nil
	}

	tagsPath := data.ThemeConfig.TagsPath
	if tagsPath == "" {
		tagsPath = DefaultTagsPath
	}
	html = r.postProcess(html, "tags", "/"+tagsPath+"/", nil, tagsPageDesc(data, data.Tags))

	buf := bufferPool.Get().(*bytes.Buffer)
	buf.Reset()
	defer bufferPool.Put(buf)
	buf.WriteString(html)

	tagsDir := filepath.Join(buildDir, tagsPath)
	if err := os.MkdirAll(tagsDir, 0755); err != nil {
		return err
	}

	r.logger.Info("✅ 标签列表页渲染成功")
	return r.manifest.WriteFile(filepath.Join(tagsDir, FileIndexHTML), buf.Bytes(), 0644)
}

// RenderTagPages 渲染每个标签的文章列表页（支持分页）
func (r *PageRenderer) RenderTagPages(ctx context.Context, buildDir string, data *template.TemplateData, config domain.ThemeConfig) error {
	tagPath := config.TagPath

	size := pageSize(data.ThemeConfig.PostPageSize, 10)

	g, tagCtx := errgroup.WithContext(ctx)
	g.SetLimit(10)

	for _, tag := range data.Tags {
		tg := tag
		if r.skipTags[tg.Slug] {
			continue
		}
		g.Go(func() error {
			select {
			case <-tagCtx.Done():
				return tagCtx.Err()
			default:
			}

			// 按 Slug 匹配（与 RenderCategoryPages 对齐）。Slug 唯一性由数据层约束（#66）
			// 保证，重名 Name 也不会导致错误的文章分组。
			var tagPosts []template.PostView
			for _, post := range data.Posts {
				// 过滤草稿与"不在列表显示"的文章，避免设为 HideInList 的直链分享文章
				// 通过标签页泄露（与首页/归档/RSS/sitemap 一致）。
				if post.HideInList || !post.Published {
					continue
				}
				for _, pt := range post.Tags {
					if pt.Slug == tg.Slug {
						tagPosts = append(tagPosts, post)
						break
					}
				}
			}

			tagBaseData := *data
			tagBaseData.Tag = tg
			tagBaseData.SiteTitle = tg.Name + " | " + data.ThemeConfig.SiteName

			tagDir := filepath.Join(buildDir, tagPath, tg.Slug)
			tagURL := sectionURL(tagPath, tg.Slug)
			err := r.renderPaginated(tagCtx, paginatedRenderConfig{
				templateName: "tag",
				baseURL:      tagURL,
				firstPageDir: tagDir,
				pageBaseDir:  tagDir,
				pageSize:     size,
				items:        tagPosts,
				baseData:     &tagBaseData,
				description:  tagPageDesc(data, tg, tagPosts),
			})
			if err != nil {
				r.logger.Error(fmt.Sprintf("标签 %s 页渲染失败: %v，跳过", tg.Name, err))
				return nil
			}
			// 精简模式：旧网址 /tag/xxx/ 跳到新网址
			if tagPath == "" {
				oldDir := filepath.Join(buildDir, DefaultTagPath, tg.Slug)
				if err := r.writeRedirect(oldDir, tagURL, data.ThemeConfig.Domain); err != nil {
					r.logger.Error(fmt.Sprintf("标签 %s 旧网址跳转页写入失败: %v", tg.Name, err))
				}
			}
			return nil
		})
	}

	if err := g.Wait(); err != nil {
		return err
	}

	if len(data.Tags) > 0 {
		r.logger.Info(fmt.Sprintf("✅ 标签页渲染成功（共 %d 个）", len(data.Tags)))
	}
	return nil
}

// RenderCategories 渲染分类总览页（列出全站分类），与标签总览页对等。
//
// 主题没有 categories 模板时回退用 tags 模板渲染，回退规则与分类落地页一致，
// 见 RenderCategoryPages 的说明。
func (r *PageRenderer) RenderCategories(ctx context.Context, buildDir string, data *template.TemplateData) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}

	// 没有任何分类时不产出空页面（与分类落地页的处理一致）
	if len(data.Categories) == 0 {
		return nil
	}

	tmplName, fellBack := r.resolveTemplate(data.ThemeConfig.ThemeName, "categories", "tags")

	pageData := *data
	if fellBack {
		// 标签模板读的是 tags 变量，把分类填进去，页面才有内容且链接指向分类页。
		pageData.Tags = categoriesAsTags(data.Categories)
		r.addWarning("当前主题没有分类总览页模板（categories），已改用标签总览页模板渲染；页面上的措辞可能仍写着“标签”，建议联系主题作者补充分类模板")
	}

	html, err := r.renderer.Render(tmplName, &pageData)
	if err != nil {
		r.addWarning("分类总览页渲染失败，已跳过：%v", err)
		return nil
	}

	categoriesPath := categoriesPathOf(data.ThemeConfig.CategoriesPath)
	html = r.postProcess(html, "categories", "/"+categoriesPath+"/", nil, categoriesPageDesc(data, data.Categories))

	buf := bufferPool.Get().(*bytes.Buffer)
	buf.Reset()
	defer bufferPool.Put(buf)
	buf.WriteString(html)

	categoriesDir := filepath.Join(buildDir, categoriesPath)
	if err := os.MkdirAll(categoriesDir, 0755); err != nil {
		return err
	}

	r.logger.Info("✅ 分类总览页渲染成功")
	return r.manifest.WriteFile(filepath.Join(categoriesDir, FileIndexHTML), buf.Bytes(), 0644)
}

// RenderCategoryPages 渲染每个分类的文章列表页（支持分页）。
//
// 主题没有 category 模板时回退用 tag 模板渲染。两者结构一致（标题 + 文章列表 + 分页），
// 借用同主题的 tag 模板能让分类页的布局和样式与站点其余部分保持统一；代价是模板里
// 写死的标签措辞（"#" 前缀、"所有标签" 返回链接等）会出现在分类页上。
//
// 这是安全网而不是正常路径：没有它，任何缺 category 模板的主题都会让分类功能整体
// 静默失效——用户建了分类、给文章挂了分类，前台却没有任何页面，界面上也没有提示。
func (r *PageRenderer) RenderCategoryPages(ctx context.Context, buildDir string, data *template.TemplateData) error {
	// 收集所有分类
	categoryPosts := make(map[string][]template.PostView)
	categoryNames := make(map[string]string)  // slug -> name
	categoryCovers := make(map[string]string) // slug -> 封面
	categoryDescs := make(map[string]string)  // slug -> 描述
	for _, post := range data.Posts {
		// 过滤草稿与"不在列表显示"的文章，避免通过分类页泄露（与首页/归档/RSS/sitemap 一致）。
		if post.HideInList || !post.Published {
			continue
		}
		for _, cat := range post.Categories {
			categoryPosts[cat.Slug] = append(categoryPosts[cat.Slug], post)
			categoryNames[cat.Slug] = cat.Name
			if cat.Cover != "" {
				categoryCovers[cat.Slug] = cat.Cover
			}
			if cat.Description != "" {
				categoryDescs[cat.Slug] = cat.Description
			}
		}
	}

	if len(categoryPosts) == 0 {
		return nil
	}

	catPath := categoryPathOf(data.ThemeConfig.CategoryPath)
	tmplName, fellBack := r.resolveTemplate(data.ThemeConfig.ThemeName, "category", "tag")
	if fellBack {
		r.addWarning("当前主题没有分类页模板（category），已改用标签页模板渲染分类页；页面上的措辞可能仍写着“标签”，建议联系主题作者补充分类模板")
	}

	size := pageSize(data.ThemeConfig.PostPageSize, 10)

	// 渲染失败先攒着，等全部跑完聚合成一条警告：逐个分类弹 toast 会在
	// 「模板本身有语法错误」时按分类数量刷屏。
	var (
		failMu     sync.Mutex
		failedCats []string
		firstErr   error
	)

	g, catCtx := errgroup.WithContext(ctx)
	g.SetLimit(10)

	for slug, posts := range categoryPosts {
		catSlug := slug
		catName := categoryNames[slug]
		catPosts := posts
		g.Go(func() error {
			select {
			case <-catCtx.Done():
				return catCtx.Err()
			default:
			}

			catLink := "/" + catPath + "/" + catSlug + "/"
			catBaseData := *data
			catBaseData.Category = template.CategoryView{
				Name:        catName,
				Slug:        catSlug,
				Link:        catLink,
				Count:       len(catPosts),
				Cover:       categoryCovers[catSlug],
				Description: categoryDescs[catSlug],
			}
			if fellBack {
				// 标签模板读的是 tag 变量：填上当前分类，至少让标题和链接显示的是
				// 分类本身而不是空值。模板里写死的标签字样改不掉。
				catBaseData.Tag = template.TagView{
					Name:  catName,
					Slug:  catSlug,
					Link:  catLink,
					Count: len(catPosts),
				}
			}
			catBaseData.SiteTitle = catName + " | " + data.ThemeConfig.SiteName

			catDir := filepath.Join(buildDir, catPath, catSlug)
			err := r.renderPaginated(catCtx, paginatedRenderConfig{
				templateName: tmplName,
				baseURL:      catLink,
				firstPageDir: catDir,
				pageBaseDir:  catDir,
				pageSize:     size,
				items:        catPosts,
				baseData:     &catBaseData,
				description:  categoryPageDesc(data, catBaseData.Category, catPosts),
			})
			if err != nil {
				failMu.Lock()
				failedCats = append(failedCats, catName)
				if firstErr == nil {
					firstErr = err
				}
				failMu.Unlock()
			}
			return nil
		})
	}

	if err := g.Wait(); err != nil {
		return err
	}

	if len(failedCats) > 0 {
		// 不预设原因：模板缺失、语法错误、include 找不到都会走到这里，
		// 直接把真实 error 交给用户，比断言「模板缺失」更有助于排查。
		r.addWarning("有 %d 个分类页渲染失败，已跳过（%s）：%v",
			len(failedCats), strings.Join(summarizeNames(failedCats, 3), "、"), firstErr)
	}

	r.logger.Info(fmt.Sprintf("✅ 分类页渲染成功（共 %d 个）", len(categoryPosts)-len(failedCats)))
	return nil
}

// summarizeNames 取前 max 个名称，超出部分折叠成「等 N 个」，避免警告文案过长。
func summarizeNames(names []string, max int) []string {
	if len(names) <= max {
		return names
	}
	out := append([]string{}, names[:max]...)
	return append(out, fmt.Sprintf("等 %d 个", len(names)))
}

// sortPostsByDateDesc 按发布时间倒序原地排序并返回同一切片；同一时间保持原有相对顺序。
// 调用方须传入自己持有的切片（getVisiblePosts 每次返回新切片）。
func sortPostsByDateDesc(posts []template.PostView) []template.PostView {
	sort.SliceStable(posts, func(i, j int) bool { return posts[i].Date.After(posts[j].Date) })
	return posts
}

// buildArchivesByYear 将文章列表按年份分组
func buildArchivesByYear(posts []template.PostView) []template.ArchiveYearView {
	yearIndex := make(map[int]int)
	var archives []template.ArchiveYearView
	for _, p := range posts {
		y := p.Date.Year()
		if idx, ok := yearIndex[y]; ok {
			archives[idx].Posts = append(archives[idx].Posts, p)
		} else {
			yearIndex[y] = len(archives)
			archives = append(archives, template.ArchiveYearView{Year: y, Posts: []template.PostView{p}})
		}
	}
	return archives
}

// RenderArchives 渲染归档页（支持分页）
func (r *PageRenderer) RenderArchives(ctx context.Context, buildDir string, data *template.TemplateData) error {
	archivesPath := DefaultArchivesPath

	// 归档是时间线：置顶只影响首页和博客列表页，这里按发布时间重排。
	// 必须在分页之前排——直接读 posts 的主题（EJS / Jinja2）和读年份分组的主题拿到的是同一份顺序。
	listPosts := sortPostsByDateDesc(getVisiblePosts(data.Posts))

	// 构建按年份分组的归档数据（供 Go 模板主题使用）
	archivesData := *data
	archivesData.Archives = buildArchivesByYear(listPosts)

	archivesDir := filepath.Join(buildDir, archivesPath)
	err := r.renderPaginated(ctx, paginatedRenderConfig{
		templateName: "archives",
		baseURL:      "/" + archivesPath + "/",
		firstPageDir: archivesDir,
		pageBaseDir:  archivesDir,
		pageSize:     pageSize(data.ThemeConfig.ArchivesPageSize, 10),
		items:        listPosts,
		baseData:     &archivesData,
		description:  archivesPageDesc(data, listPosts),
	})
	if err != nil {
		r.logger.Error(fmt.Sprintf("归档页模板不存在或渲染失败: %v，跳过", err))
		return nil
	}

	total := len(listPosts)
	size := pageSize(data.ThemeConfig.ArchivesPageSize, 10)
	totalPages := (total + size - 1) / size
	if totalPages < 1 {
		totalPages = 1
	}
	r.logger.Info(fmt.Sprintf("✅ 归档页渲染成功（共 %d 页）", totalPages))
	return nil
}

// RenderFriends 渲染友链页
func (r *PageRenderer) RenderFriends(ctx context.Context, buildDir string, data *template.TemplateData) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}

	linkPath := data.ThemeConfig.LinkPath
	if linkPath == "" {
		linkPath = DefaultLinksPath
	}
	if !r.hasTemplate(data.ThemeConfig.ThemeName, "links") {
		r.warnMissingPageTemplate(data, "友链", linkPath)
		return nil
	}

	html, err := r.renderer.Render("links", data)
	if err != nil {
		r.addWarning("友链页渲染失败，已跳过：%v", err)
		return nil
	}
	html = r.postProcess(html, "links", "/"+linkPath+"/", nil, linksPageDesc(data))

	buf := bufferPool.Get().(*bytes.Buffer)
	buf.Reset()
	defer bufferPool.Put(buf)
	buf.WriteString(html)

	friendsDir := filepath.Join(buildDir, linkPath)
	if err := os.MkdirAll(friendsDir, 0755); err != nil {
		return err
	}

	r.logger.Info("✅ 友链页渲染成功")
	return r.manifest.WriteFile(filepath.Join(friendsDir, FileIndexHTML), buf.Bytes(), 0644)
}

// RenderMemos 渲染闪念页
func (r *PageRenderer) RenderMemos(ctx context.Context, buildDir string, data *template.TemplateData) error {
	_, err := r.RenderMemosPage(ctx, buildDir, data)
	return err
}

// RenderMemosPage 渲染闪念页，并返回页面是否真正写出。
// 主题缺少闪念模板或模板渲染失败时只记警告、返回 false，调用方据此避免生成指向闪念页的链接（如搜索数据）。
func (r *PageRenderer) RenderMemosPage(ctx context.Context, buildDir string, data *template.TemplateData) (bool, error) {
	select {
	case <-ctx.Done():
		return false, ctx.Err()
	default:
	}

	memosPath := data.ThemeConfig.MemosPath
	if memosPath == "" {
		memosPath = DefaultMemosPath
	}
	if !r.hasTemplate(data.ThemeConfig.ThemeName, "memos") {
		r.warnMissingPageTemplate(data, "闪念", memosPath)
		return false, nil
	}

	html, err := r.renderer.Render("memos", data)
	if err != nil {
		r.addWarning("闪念页渲染失败，已跳过：%v", err)
		return false, nil
	}
	html = r.postProcess(html, "memos", "/"+memosPath+"/", nil, memosPageDesc(data))

	buf := bufferPool.Get().(*bytes.Buffer)
	buf.Reset()
	defer bufferPool.Put(buf)
	buf.WriteString(html)

	memosDir := filepath.Join(buildDir, memosPath)
	if err := os.MkdirAll(memosDir, 0755); err != nil {
		return false, err
	}

	if err := r.manifest.WriteFile(filepath.Join(memosDir, FileIndexHTML), buf.Bytes(), 0644); err != nil {
		return false, err
	}
	r.logger.Info("✅ 闪念页渲染成功")
	return true, nil
}

// Render404 渲染 404 页面
func (r *PageRenderer) Render404(buildDir string, data *template.TemplateData) error {
	html, err := r.renderer.Render("404", data)
	if err != nil {
		r.logger.Error(fmt.Sprintf("404 页模板不存在或渲染失败: %v，跳过", err))
		return nil
	}

	html = r.postProcess(html, "404", "/404.html", nil, "")

	buf := bufferPool.Get().(*bytes.Buffer)
	buf.Reset()
	defer bufferPool.Put(buf)
	buf.WriteString(html)

	r.logger.Info("✅ 404 页面渲染成功")
	return r.manifest.WriteFile(filepath.Join(buildDir, "404.html"), buf.Bytes(), 0644)
}

// fallbackBannerHTML 所有降级视图顶部展示的醒目提示，帮助用户意识到主题模板
// 渲染失败，而非误以为是终态样式。
const fallbackBannerHTML = `<div class="fallback-banner" style="background:#fff3cd; color:#856404; border:1px solid #ffeeba; padding:12px 16px; margin:0 0 24px; border-radius:4px; font-size:14px;">` +
	`⚠️ <strong>降级视图</strong>：主题模板渲染失败，当前为临时兜底页面，请检查主题配置或模板语法。` +
	`</div>`

// renderSimpleIndex 渲染简单首页（备用）。
// 与主流程一致地按 PostPageSize 分页输出，保证访问 /page/N/ 仍可落地，
// 避免原实现只写 page 1 导致 manifest 把旧的 page/N/ 目录当孤儿清掉后 404。
func (r *PageRenderer) renderSimpleIndex(buildDir string, data *template.TemplateData) error {
	listPosts := getVisiblePosts(data.Posts)
	ps := pageSize(data.ThemeConfig.PostPageSize, 10)
	total := len(listPosts)
	totalPages := (total + ps - 1) / ps
	if totalPages < 1 {
		totalPages = 1
	}

	for page := 1; page <= totalPages; page++ {
		start := (page - 1) * ps
		end := start + ps
		if end > total {
			end = total
		}
		var pagePosts []template.PostView
		if total > 0 {
			pagePosts = listPosts[start:end]
		}

		var outDir string
		if page == 1 {
			outDir = buildDir
		} else {
			outDir = filepath.Join(buildDir, "page", fmt.Sprintf("%d", page))
			if err := os.MkdirAll(outDir, 0755); err != nil {
				return err
			}
		}

		html := r.buildSimpleIndexHTML(data, pagePosts, page, totalPages)
		if err := r.manifest.WriteFile(filepath.Join(outDir, FileIndexHTML), []byte(html), 0644); err != nil {
			return err
		}
	}

	r.logger.Info(fmt.Sprintf("🛟 首页降级视图已生成（共 %d 页）", totalPages))
	return nil
}

// buildSimpleIndexHTML 构建单个简单首页的完整 HTML，含分页导航。
// baseURL 固定为 "/"（与 RenderIndex 一致）。
func (r *PageRenderer) buildSimpleIndexHTML(data *template.TemplateData, posts []template.PostView, page, totalPages int) string {
	buf := bufferPool.Get().(*bytes.Buffer)
	buf.Reset()
	defer bufferPool.Put(buf)

	var postListHTML strings.Builder
	for _, p := range posts {
		postListHTML.WriteString(fmt.Sprintf(`
			<article class="post">
				<h2 class="post-title"><a href="%s">%s</a></h2>
				<div class="post-meta">%s</div>
			</article>
		`, p.Link, p.Title, p.DateFormat))
	}

	pagination := buildPagination(page, totalPages, len(data.Posts), "/")
	var paginationHTML string
	if totalPages > 1 {
		var sb strings.Builder
		sb.WriteString(`<nav class="pagination" style="text-align:center; margin:40px 0; padding:20px 0; border-top:1px solid #eee;">`)
		if pagination.HasPrev {
			sb.WriteString(fmt.Sprintf(`<a href="%s" style="margin:0 12px; color:#0066cc; text-decoration:none;">← 上一页</a>`, pagination.PrevURL))
		}
		sb.WriteString(fmt.Sprintf(`<span style="color:#999;">%d / %d</span>`, page, totalPages))
		if pagination.HasNext {
			sb.WriteString(fmt.Sprintf(`<a href="%s" style="margin:0 12px; color:#0066cc; text-decoration:none;">下一页 →</a>`, pagination.NextURL))
		}
		sb.WriteString(`</nav>`)
		paginationHTML = sb.String()
	}

	fmt.Fprintf(buf, `<!DOCTYPE html>
<html lang="zh-CN">
<head>
	<meta charset="UTF-8">
	<meta name="viewport" content="width=device-width, initial-scale=1.0">
	<title>%s</title>
	<link rel="stylesheet" href="/styles/main.css">
	<style>
		body { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; line-height: 1.6; max-width: 800px; margin: 0 auto; padding: 20px; }
		.site-header { text-align: center; padding: 40px 0; border-bottom: 1px solid #eee; }
		.site-title { font-size: 2em; margin: 0; }
		.site-description { color: #666; margin-top: 10px; }
		.post { margin: 40px 0; padding-bottom: 20px; border-bottom: 1px solid #eee; }
		.post-title a { color: #333; text-decoration: none; }
		.post-title a:hover { color: #0066cc; }
		.post-meta { color: #999; font-size: 0.9em; margin-top: 5px; }
	</style>
</head>
<body>
	%s
	<header class="site-header">
		<h1 class="site-title">%s</h1>
		<p class="site-description">%s</p>
	</header>
	<main class="site-main">%s</main>
	%s
	<footer style="text-align: center; padding: 40px 0; color: #999;">%s</footer>
</body>
</html>`, data.ThemeConfig.SiteName, fallbackBannerHTML, data.ThemeConfig.SiteName, data.ThemeConfig.SiteDescription,
		postListHTML.String(), paginationHTML, data.ThemeConfig.FooterInfo)

	return buf.String()
}

// renderSimplePost 渲染简单文章页（备用）。
// isSpecialPage = true 时去掉"返回首页"链接与日期元信息，更贴近静态页（about / privacy）的语义。
func (r *PageRenderer) renderSimplePost(postDir string, data *template.TemplateData, isSpecialPage bool) error {
	buf := bufferPool.Get().(*bytes.Buffer)
	buf.Reset()
	defer bufferPool.Put(buf)

	metaLine := ""
	backLink := `<a href="/" class="back-link">← 返回首页</a>`
	if isSpecialPage {
		// about / privacy 之类的页面：没有发布日期的语义，也通常通过导航访问，不需要"返回首页"
		backLink = ""
	} else {
		metaLine = fmt.Sprintf(`<div class="post-meta">%s</div>`, data.Post.DateFormat)
	}

	fmt.Fprintf(buf, `<!DOCTYPE html>
<html lang="zh-CN">
<head>
	<meta charset="UTF-8">
	<meta name="viewport" content="width=device-width, initial-scale=1.0">
	<title>%s</title>
	<link rel="stylesheet" href="/styles/main.css">
	<style>
		body { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; line-height: 1.6; max-width: 800px; margin: 0 auto; padding: 20px; }
		.post-header { text-align: center; padding: 40px 0; }
		.post-title { font-size: 2.5em; margin: 0; }
		.post-meta { color: #999; margin-top: 10px; }
		.post-content { margin-top: 40px; }
		.post-content img { max-width: 100%%; height: auto; }
		.back-link { display: inline-block; margin-top: 40px; color: #0066cc; text-decoration: none; }
	</style>
</head>
<body>
	%s
	<article class="post">
		<header class="post-header">
			<h1 class="post-title">%s</h1>
			%s
		</header>
		<div class="post-content">%s</div>
	</article>
	%s
	<footer style="text-align: center; padding: 40px 0; color: #999;">%s</footer>
</body>
</html>`, data.SiteTitle, fallbackBannerHTML, data.Post.Title, metaLine, data.Post.Content, backLink, data.ThemeConfig.FooterInfo)

	indexPath := filepath.Join(postDir, FileIndexHTML)
	return r.manifest.WriteFile(indexPath, buf.Bytes(), 0644)
}
