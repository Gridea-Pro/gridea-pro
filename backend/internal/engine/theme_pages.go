package engine

import (
	"bytes"
	"context"
	"fmt"
	stdhtml "html"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gridea-pro/backend/internal/template"
)

// DirThemePages 主题独立页面的模板目录（相对 templates/）。
// templates/pages/<slug>.<ext> 渲染到站点的 /<slug>/，和归档、标签页一样拿到全站数据。
const DirThemePages = "pages"

// themePageSlugRe 页面名即网址的一段：小写字母、数字、连字符，不以连字符开头。
var themePageSlugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// themePageDescRe 页面模板自带的 <meta name="description">：引擎会统一注入描述，这里取出它的内容作为本页描述并去掉原标签，避免重复。
var themePageDescRe = regexp.MustCompile(`(?i)\s*<meta\s+name="description"\s+content="([^"]*)"\s*/?>`)

// themePageExts 与 hasTemplate 覆盖的三种模板引擎扩展名一致。
var themePageExts = []string{".html", ".ejs", ".gohtml", ".jinja2", ".j2"}

// reservedRootPaths 站点根目录下已被引擎或资源占用的路径，主题页面不能与之同名，否则会互相覆盖。
func (r *PageRenderer) reservedRootPaths(cfg template.ThemeConfigView) map[string]bool {
	or := func(v, def string) string {
		if v = strings.Trim(v, "/"); v != "" {
			return v
		}
		return def
	}
	reserved := map[string]bool{
		or(cfg.PostPath, DefaultPostPath):             true,
		or(cfg.TagPath, DefaultTagPath):               true,
		or(cfg.TagsPath, DefaultTagsPath):             true,
		or(cfg.CategoryPath, DefaultCategoryPath):     true,
		or(cfg.CategoriesPath, DefaultCategoriesPath): true,
		or(cfg.LinkPath, DefaultLinksPath):            true,
		or(cfg.MemosPath, DefaultMemosPath):           true,
		DefaultArchivesPath:                           true,
		"page":                                        true, // 首页分页 /page/2/
		"api":                                         true, // search.json 等
		DirImages:                                     true,
		DirMedia:                                      true,
		DirPostImages:                                 true,
		DirStyles:                                     true,
		DirStatic:                                     true,
		DirAssets:                                     true,
	}
	// 主题 assets/ 下的子目录会原样复制到站点根目录（styles、scripts、fonts……）
	assetsDir := filepath.Join(r.appDir, DirThemes, cfg.ThemeName, DirAssets)
	if entries, err := os.ReadDir(assetsDir); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				reserved[e.Name()] = true
			}
		}
	}
	return reserved
}

// ThemePageSlugs 列出当前主题提供的独立页面（按名称排序）。
// 名称不合规或与已占用路径同名的模板跳过，并记一条警告上报给用户。
func (r *PageRenderer) ThemePageSlugs(cfg template.ThemeConfigView) []string {
	dir := filepath.Join(r.appDir, DirThemes, cfg.ThemeName, DirTemplates, DirThemePages)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	reserved := r.reservedRootPaths(cfg)
	seen := map[string]bool{}
	var slugs []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		ext := filepath.Ext(name)
		known := false
		for _, x := range themePageExts {
			if ext == x {
				known = true
				break
			}
		}
		if !known {
			continue
		}
		slug := strings.TrimSuffix(name, ext)
		switch {
		case !themePageSlugRe.MatchString(slug):
			r.addWarning("主题页面 %s 已跳过：文件名只能用小写字母、数字和连字符", name)
		case reserved[slug]:
			r.addWarning("主题页面 %s 已跳过：/%s/ 已被站点占用，请换个文件名", name, slug)
		case !seen[slug]:
			seen[slug] = true
			slugs = append(slugs, slug)
		}
	}
	sort.Strings(slugs)
	return slugs
}

// RenderThemePages 把 data.ThemePages 里的每个主题页面渲染到 /<slug>/index.html。
// 单个页面失败只记警告，不影响其他页面和整站发布。
func (r *PageRenderer) RenderThemePages(ctx context.Context, buildDir string, data *template.TemplateData) error {
	for _, slug := range data.ThemePages {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		html, err := r.renderer.Render(DirThemePages+"/"+slug, data)
		if err != nil {
			r.addWarning("主题页面 /%s/ 渲染失败，已跳过：%v", slug, err)
			continue
		}
		desc := ""
		if m := themePageDescRe.FindStringSubmatchIndex(html); m != nil {
			desc = stdhtml.UnescapeString(html[m[2]:m[3]])
			html = html[:m[0]] + html[m[1]:]
		}
		html = r.postProcess(html, "page", "/"+slug+"/", nil, desc)

		var buf bytes.Buffer
		buf.WriteString(html)
		pageDir := filepath.Join(buildDir, slug)
		if err := os.MkdirAll(pageDir, 0755); err != nil {
			return fmt.Errorf("创建主题页面目录 %s: %w", slug, err)
		}
		if err := r.manifest.WriteFile(filepath.Join(pageDir, FileIndexHTML), buf.Bytes(), 0644); err != nil {
			return fmt.Errorf("写入主题页面 %s: %w", slug, err)
		}
		r.logger.Info(fmt.Sprintf("✅ 主题页面 /%s/ 渲染成功", slug))
	}
	return nil
}
