package engine

import (
	"encoding/json"
	"fmt"
	"gridea-pro/backend/internal/domain"
	"gridea-pro/backend/internal/template"
	"gridea-pro/backend/internal/utils/katexjs"
	"gridea-pro/backend/internal/version"
	"regexp"
	"strings"
)

// HtmlPostProcessor 在模板渲染完成后对 HTML 进行后处理，注入 SEO 标签、PWA 标签和 CDN URL 重写
type HtmlPostProcessor struct {
	seoSetting   *domain.SeoSetting
	cdnSetting   *domain.CdnSetting
	pwaSetting   *domain.PwaSetting
	domain       string
	siteName     string
	siteDesc     string
	language     string
	avatar       string // 站点头像 URL，用作 og:image / JSON-LD logo 的兜底
	author       string // 文章作者名（站点设置的 siteAuthor），为空时回退到站点名
	themeName    string
	themeVersion string
	katexEnabled bool // 是否自动给含公式的页面注入 KaTeX CSS link
}

// NewHtmlPostProcessor 创建后处理器
func NewHtmlPostProcessor(seo *domain.SeoSetting, cdn *domain.CdnSetting, pwa *domain.PwaSetting, domain, siteName, siteDesc, language, avatar, themeName, themeVersion string, katexEnabled bool) *HtmlPostProcessor {
	return &HtmlPostProcessor{
		seoSetting:   seo,
		cdnSetting:   cdn,
		pwaSetting:   pwa,
		domain:       domain,
		siteName:     siteName,
		siteDesc:     siteDesc,
		language:     language,
		avatar:       avatar,
		themeName:    themeName,
		themeVersion: themeVersion,
		katexEnabled: katexEnabled,
	}
}

// Process 对渲染后的 HTML 进行后处理
// pageType: "index", "post", "tags", "tag", "archives", "links", "memos", "404", "blog", "category", "categories"
// pageURL: 当前页面的相对 URL（如 "/" 、"/post/hello/"）
// post: 文章页时传入当前文章数据，其他页传 nil
func (p *HtmlPostProcessor) Process(html, pageType, pageURL string, post *template.PostView) string {
	return p.ProcessPage(html, pageType, pageURL, post, "")
}

// ProcessPage 同 Process，desc 非空时作为该页的 meta description（列表类页面按内容生成，见 page_description.go），
// 为空时文章页取文章摘要、其余页取站点描述。
func (p *HtmlPostProcessor) ProcessPage(html, pageType, pageURL string, post *template.PostView, desc string) string {
	if p == nil {
		return html
	}

	// Generator meta 注入（无开关，始终注入）
	html = p.injectGenerator(html)

	// 首页标题：SEO 设置里填了就替换主题模板的 <title>
	if p.isHome(pageType, pageURL) {
		html = p.replaceTitle(html, p.homeTitle())
	}

	// SEO 注入
	html = p.injectSeo(html, pageType, pageURL, post, desc)

	// PWA meta 标签注入
	html = p.injectPwa(html)

	// KaTeX CSS 注入：开关开且页面含公式时，注入 katex.min.css 到 <head>
	html = p.injectKatexCSS(html)

	// 自定义 body 代码注入
	html = p.injectBody(html)

	// 控制台徽标（始终注入）
	html = p.injectConsoleBadge(html)

	// CDN URL 重写
	html = p.rewriteCdnURLs(html)

	return html
}

// injectConsoleBadge 在 </body> 前注入控制台徽标脚本，打开 DevTools 即可看到 Gridea Pro 品牌标识。
func (p *HtmlPostProcessor) injectConsoleBadge(html string) string {
	idx := strings.LastIndex(strings.ToLower(html), "</body>")
	if idx == -1 {
		return html
	}

	themeLabel := p.themeName
	if p.themeVersion != "" {
		themeLabel = p.themeName + " v" + p.themeVersion
	}

	text := fmt.Sprintf(`\n%%c ✦ %s v%s %%c · Theme: %s · https://gridea.pro %%c\n`,
		escapeJS(version.Product), escapeJS(version.Version), escapeJS(themeLabel))
	leftStyle := `color:#fadfa3;background:#111111;padding:9px 14px;border-radius:4px 0 0 4px;font-weight:500;font-size:12px`
	rightStyle := `color:#e05c00;background:#fff3ec;padding:9px 14px;border-radius:0 4px 4px 0;font-size:11px`

	script := fmt.Sprintf("<script>console.log(\"%s\",\"%s\",\"%s\",\"\")</script>\n",
		text, leftStyle, rightStyle)

	return html[:idx] + script + html[idx:]
}

// escapeJS 转义 JS 双引号字符串中的特殊字符
func escapeJS(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	s = strings.ReplaceAll(s, "\n", `\n`)
	s = strings.ReplaceAll(s, "\r", `\r`)
	s = strings.ReplaceAll(s, "<", `\u003c`) // 避免 </script> 截断脚本
	return s
}

// injectGenerator 插入 <meta name="generator">，标识 Gridea Pro 渲染。
// 优先插到 <title> 之前（紧邻 charset/viewport 等元信息的位置）；无 <title> 时
// 兜底插到 </head> 前。
func (p *HtmlPostProcessor) injectGenerator(html string) string {
	tag := fmt.Sprintf(`<meta name="generator" content="%s">`, escapeAttr(version.Generator()))
	lowerHTML := strings.ToLower(html)

	if idx := strings.Index(lowerHTML, "<title"); idx != -1 {
		// 复用 <title> 所在行的缩进，避免 <title> 被挤到行首
		lineStart := strings.LastIndex(html[:idx], "\n") + 1
		indent := html[lineStart:idx]
		if strings.TrimLeft(indent, " \t") != "" {
			indent = "" // 非纯空白（title 与其他内容同行）则不复用
		}
		return html[:idx] + tag + "\n" + indent + html[idx:]
	}

	if idx := strings.LastIndex(lowerHTML, "</head>"); idx != -1 {
		return html[:idx] + tag + "\n" + html[idx:]
	}

	return html
}

// injectSeo 在 </head> 前插入 SEO 相关标签
func (p *HtmlPostProcessor) injectSeo(html, pageType, pageURL string, post *template.PostView, pageDesc string) string {
	if p.seoSetting == nil {
		return html
	}

	var sb strings.Builder

	fullURL := strings.TrimRight(p.domain, "/") + pageURL

	// Meta Description：文章页 post.Description → post.Abstract → 内容前 160 字；
	// 列表类页面用按内容生成的描述；其余（首页、404）用 SEO 站点描述 → 站点描述
	description := p.seoDesc()
	if post != nil && pageType == "post" {
		description = postDescription(post)
	} else if pageDesc != "" {
		description = pageDesc
	}
	if description != "" {
		sb.WriteString(fmt.Sprintf(`<meta name="description" content="%s">`+"\n", escapeAttr(description)))
	}

	// Meta Keywords
	if p.seoSetting.MetaKeywords != "" {
		sb.WriteString(fmt.Sprintf(`<meta name="keywords" content="%s">`+"\n", escapeAttr(p.seoSetting.MetaKeywords)))
	}

	// Canonical URL
	if p.seoSetting.EnableCanonicalURL && fullURL != "" {
		sb.WriteString(fmt.Sprintf(`<link rel="canonical" href="%s">`+"\n", escapeAttr(fullURL)))
	}

	// JSON-LD
	if p.seoSetting.EnableJsonLD {
		sb.WriteString(p.buildJsonLD(pageType, fullURL, post, description))
	}

	// Open Graph + Twitter Card
	if p.seoSetting.EnableOpenGraph {
		title := p.siteName
		if t := p.homeTitle(); t != "" && p.isHome(pageType, pageURL) {
			title = t
		}
		sb.WriteString(p.buildOpenGraph(pageType, fullURL, post, description, title))
	}

	// Google Analytics
	if p.seoSetting.GoogleAnalyticsID != "" {
		gaID := escapeAttr(p.seoSetting.GoogleAnalyticsID)
		sb.WriteString(fmt.Sprintf(`<script async src="https://www.googletagmanager.com/gtag/js?id=%s"></script>`+"\n", gaID))
		sb.WriteString(fmt.Sprintf(`<script>window.dataLayer=window.dataLayer||[];function gtag(){dataLayer.push(arguments);}gtag('js',new Date());gtag('config','%s');</script>`+"\n", gaID))
	}

	// 站长平台验证 meta
	// 用户填的若是 HTML 文件验证的文件名（googleXXXX.html），由 SeoGenerator 生成验证文件，这里不输出无效的 meta
	if code := strings.TrimSpace(p.seoSetting.GoogleSearchConsoleCode); code != "" && GoogleVerificationFileName(code) == "" {
		sb.WriteString(fmt.Sprintf(`<meta name="google-site-verification" content="%s">`+"\n", escapeAttr(p.seoSetting.GoogleSearchConsoleCode)))
	}
	if p.seoSetting.BingVerificationCode != "" {
		sb.WriteString(fmt.Sprintf(`<meta name="msvalidate.01" content="%s">`+"\n", escapeAttr(p.seoSetting.BingVerificationCode)))
	}
	if p.seoSetting.BaiduVerificationCode != "" {
		sb.WriteString(fmt.Sprintf(`<meta name="baidu-site-verification" content="%s">`+"\n", escapeAttr(p.seoSetting.BaiduVerificationCode)))
	}
	if p.seoSetting.The360VerificationCode != "" {
		sb.WriteString(fmt.Sprintf(`<meta name="360-site-verification" content="%s">`+"\n", escapeAttr(p.seoSetting.The360VerificationCode)))
	}
	if p.seoSetting.YandexVerificationCode != "" {
		sb.WriteString(fmt.Sprintf(`<meta name="yandex-verification" content="%s">`+"\n", escapeAttr(p.seoSetting.YandexVerificationCode)))
	}

	// 百度统计
	if p.seoSetting.BaiduAnalyticsID != "" {
		baiduID := escapeAttr(p.seoSetting.BaiduAnalyticsID)
		sb.WriteString(fmt.Sprintf(`<script>var _hmt=_hmt||[];(function(){var hm=document.createElement("script");hm.src="https://hm.baidu.com/hm.js?%s";var s=document.getElementsByTagName("script")[0];s.parentNode.insertBefore(hm,s);})();</script>`+"\n", baiduID))
	}

	// Plausible Analytics
	if p.seoSetting.PlausibleDomain != "" {
		sb.WriteString(fmt.Sprintf(`<script defer data-domain="%s" src="https://plausible.io/js/script.js"></script>`+"\n", escapeAttr(p.seoSetting.PlausibleDomain)))
	}

	// Umami Analytics
	if p.seoSetting.UmamiWebsiteID != "" && p.seoSetting.UmamiScriptURL != "" {
		sb.WriteString(fmt.Sprintf(`<script defer src="%s" data-website-id="%s"></script>`+"\n",
			escapeAttr(p.seoSetting.UmamiScriptURL), escapeAttr(p.seoSetting.UmamiWebsiteID)))
	}

	// Cloudflare Web Analytics
	if p.seoSetting.CloudflareWebAnalyticsToken != "" {
		token := escapeAttr(p.seoSetting.CloudflareWebAnalyticsToken)
		sb.WriteString(fmt.Sprintf(`<script defer src="https://static.cloudflareinsights.com/beacon.min.js" data-cf-beacon='{"token":"%s"}'></script>`+"\n", token))
	}

	// 自定义 head 代码
	if p.seoSetting.CustomHeadCode != "" {
		sb.WriteString(p.seoSetting.CustomHeadCode + "\n")
	}

	idx := strings.LastIndex(strings.ToLower(html), "</head>")
	if idx == -1 {
		return html
	}
	head := html[:idx] + sb.String()
	if p.seoSetting.AgentSearchEnabled {
		override := ""
		if p.seoSetting.AgentSearchURL != "" {
			override = p.seoSetting.AgentSearchEndpoint(p.domain)
		}
		var declared bool
		head, declared = agentMeta(head, override)
		if !declared {
			sb.Reset()
			sb.WriteString(`<meta name="agent:instructions" content="Use this search API to find relevant content across this site with keywords or natural-language queries, instead of crawling individual pages. Results are returned in Markdown.">` + "\n")
			fmt.Fprintf(&sb, `<meta name="agent:endpoint" content="%s">`+"\n", escapeAttr(p.seoSetting.AgentSearchEndpoint(p.domain)))
			sb.WriteString(`<meta name="agent:method" content="GET">` + "\n")
			sb.WriteString(`<meta name="agent:documentation" content="https://developers.cloudflare.com/ai-search/how-to/search-for-agents/">` + "\n")
			head += sb.String()
		}
	}
	return head + html[idx:]
}

// injectKatexCSS 当开关打开且当前页面渲染了 KaTeX 公式时，自动在 <head> 注入
// katex.min.css 的 <link>。这样所有主题（包括第三方）即使没在模板里写 katex 样式引用，
// 公式也会被正确显示。
//
// 检测依据：KaTeX 渲染后会在 HTML 里留下 `class="katex"` 标记，无公式的页面不会有这个串，
// 简单 strings.Contains 足以分辨；同时也避免在没用到公式的页面引入多余的 CSS。
func (p *HtmlPostProcessor) injectKatexCSS(html string) string {
	if !p.katexEnabled {
		return html
	}
	if !strings.Contains(html, `class="katex`) {
		return html
	}
	// 主题已自带 katex 样式：不重复注入，但版本化的链接要对齐到内嵌版本
	if strings.Contains(html, "katex.min.css") || strings.Contains(html, "katex.css") {
		return alignKatexCSSVersion(html)
	}
	idx := strings.LastIndex(strings.ToLower(html), "</head>")
	if idx == -1 {
		return html
	}
	link := `<link rel="stylesheet" href="` + katexCSSURL + `" crossorigin="anonymous">` + "\n"
	return html[:idx] + link + html[idx:]
}

var katexCSSURL = "https://cdn.jsdelivr.net/npm/katex@" + katexjs.Version + "/dist/katex.min.css"

// katexLinkRe 匹配引用 katex 样式表的 <link> 标签，子组 1 为 href 值。
var katexLinkRe = regexp.MustCompile(`(?i)<link\b[^>]*?\bhref\s*=\s*["']([^"']*katex(?:\.min)?\.css)["'][^>]*>`)

// katexVersionInURLRe 识别 CDN 路径里的版本号：jsdelivr/unpkg 的 katex@x.y.z，cdnjs 等的 KaTeX/x.y.z/。
var katexVersionInURLRe = regexp.MustCompile(`(?i)katex(?:@|/)(\d+\.\d+\.\d+)\b`)

// alignKatexCSSVersion 把主题模板里写死其他版本的 katex CSS 链接换成内嵌版本的 CDN 链接。
// 公式由服务端用内嵌 KaTeX 渲染，标记结构随版本变化（0.18 起内部类名带 katex- 前缀），
// 旧版 CSS 认不出新标记，公式会排版错乱。替换后的标签不保留 integrity：原哈希对应旧文件，
// 留着浏览器会拒绝加载。没有版本号的链接（主题自带的本地文件）无从判断，保持原样。
func alignKatexCSSVersion(html string) string {
	return katexLinkRe.ReplaceAllStringFunc(html, func(tag string) string {
		href := katexLinkRe.FindStringSubmatch(tag)[1]
		v := katexVersionInURLRe.FindStringSubmatch(href)
		if v == nil || v[1] == katexjs.Version {
			return tag
		}
		return `<link rel="stylesheet" href="` + katexCSSURL + `" crossorigin="anonymous">`
	})
}

// orderedJSON 按给定顺序生成 JSON 字符串（保持属性语义排序，而非字母序）
func orderedJSON(pairs ...any) string {
	var sb strings.Builder
	sb.WriteByte('{')
	for i := 0; i < len(pairs)-1; i += 2 {
		if i > 0 {
			sb.WriteByte(',')
		}
		key, _ := json.Marshal(pairs[i])
		val, _ := json.Marshal(pairs[i+1])
		sb.Write(key)
		sb.WriteByte(':')
		sb.Write(val)
	}
	sb.WriteByte('}')
	return sb.String()
}

// buildJsonLD 生成 JSON-LD 结构化数据
func (p *HtmlPostProcessor) buildJsonLD(pageType, fullURL string, post *template.PostView, description string) string {
	var sb strings.Builder

	switch pageType {
	case "post":
		if post == nil {
			break
		}
		// BlogPosting: @context → @type → headline → url → description → image → datePublished → dateModified → author → publisher
		pairs := []any{
			"@context", "https://schema.org",
			"@type", "BlogPosting",
			"headline", post.Title,
			"url", fullURL,
			"description", description,
		}
		if post.Feature != "" {
			pairs = append(pairs, "image", p.absURL(post.Feature))
		}
		publisher := map[string]any{"@type": "Organization", "name": p.siteName}
		if p.avatar != "" {
			publisher["logo"] = map[string]any{"@type": "ImageObject", "url": p.absURL(p.avatar)}
		}
		pairs = append(pairs,
			"datePublished", post.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
			"dateModified", post.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
			"author", p.authorJSON(),
			"publisher", publisher,
		)
		fmt.Fprintf(&sb, "<script type=\"application/ld+json\">%s</script>\n", orderedJSON(pairs...))

		// BreadcrumbList
		breadcrumb := orderedJSON(
			"@context", "https://schema.org",
			"@type", "BreadcrumbList",
			"itemListElement", []map[string]any{
				{"@type": "ListItem", "position": 1, "name": p.siteName, "item": p.domain},
				{"@type": "ListItem", "position": 2, "name": post.Title, "item": fullURL},
			},
		)
		fmt.Fprintf(&sb, "<script type=\"application/ld+json\">%s</script>\n", breadcrumb)

	default:
		// WebSite: @context → @type → name → url → description → potentialAction
		website := orderedJSON(
			"@context", "https://schema.org",
			"@type", "WebSite",
			"name", p.siteName,
			"url", p.domain,
			"description", p.seoDesc(),
			"potentialAction", map[string]any{
				"@type":       "SearchAction",
				"target":      strings.TrimRight(p.domain, "/") + "/search?q={search_term_string}",
				"query-input": "required name=search_term_string",
			},
		)
		fmt.Fprintf(&sb, "<script type=\"application/ld+json\">%s</script>\n", website)
	}

	return sb.String()
}

// buildOpenGraph 生成 Open Graph 和 Twitter Card 标签
// siteTitle 是非文章页的 og:title / twitter:title（首页可由 SEO 设置的首页标题覆盖）。
func (p *HtmlPostProcessor) buildOpenGraph(pageType, fullURL string, post *template.PostView, description, siteTitle string) string {
	var sb strings.Builder

	title := siteTitle
	ogType := "website"
	// 图片优先级：文章特色图 → SEO 设置默认图 → 站点头像
	image := ""
	if p.seoSetting != nil && p.seoSetting.OgDefaultImage != "" {
		image = p.seoSetting.OgDefaultImage
	} else if p.avatar != "" {
		image = p.avatar
	}

	if pageType == "post" && post != nil {
		title = post.Title
		ogType = "article"
		if post.Feature != "" {
			image = post.Feature
		}
	}

	image = p.absURL(image)

	sb.WriteString(fmt.Sprintf(`<meta property="og:title" content="%s">`+"\n", escapeAttr(title)))
	sb.WriteString(fmt.Sprintf(`<meta property="og:description" content="%s">`+"\n", escapeAttr(description)))
	sb.WriteString(fmt.Sprintf(`<meta property="og:url" content="%s">`+"\n", escapeAttr(fullURL)))
	sb.WriteString(fmt.Sprintf(`<meta property="og:type" content="%s">`+"\n", ogType))
	sb.WriteString(fmt.Sprintf(`<meta property="og:site_name" content="%s">`+"\n", escapeAttr(p.siteName)))
	if image != "" {
		sb.WriteString(fmt.Sprintf(`<meta property="og:image" content="%s">`+"\n", escapeAttr(image)))
	}

	// Twitter Card
	sb.WriteString(`<meta name="twitter:card" content="summary_large_image">` + "\n")
	sb.WriteString(fmt.Sprintf(`<meta name="twitter:url" content="%s">`+"\n", escapeAttr(fullURL)))
	sb.WriteString(fmt.Sprintf(`<meta name="twitter:title" content="%s">`+"\n", escapeAttr(title)))
	sb.WriteString(fmt.Sprintf(`<meta name="twitter:description" content="%s">`+"\n", escapeAttr(description)))
	if image != "" {
		sb.WriteString(fmt.Sprintf(`<meta name="twitter:image" content="%s">`+"\n", escapeAttr(image)))
	}
	if p.seoSetting != nil && p.seoSetting.TwitterSite != "" {
		sb.WriteString(fmt.Sprintf(`<meta name="twitter:site" content="%s">`+"\n", escapeAttr(p.seoSetting.TwitterSite)))
	}
	if p.seoSetting != nil && p.seoSetting.TwitterCreator != "" {
		sb.WriteString(fmt.Sprintf(`<meta name="twitter:creator" content="%s">`+"\n", escapeAttr(p.seoSetting.TwitterCreator)))
	}

	return sb.String()
}

// injectBody 在 <body> 之后与 </body> 之前注入用户自定义代码（如 GTM、客服挂件等）
func (p *HtmlPostProcessor) injectBody(html string) string {
	if p.seoSetting == nil {
		return html
	}

	// </body> 之前注入 customBodyEndCode（先注入这个，让 startCode 后注入时位置不受 endCode 偏移影响）
	if p.seoSetting.CustomBodyEndCode != "" {
		idx := strings.LastIndex(strings.ToLower(html), "</body>")
		if idx != -1 {
			html = html[:idx] + p.seoSetting.CustomBodyEndCode + "\n" + html[idx:]
		}
	}

	// <body[...]> 之后注入 customBodyStartCode
	if p.seoSetting.CustomBodyStartCode != "" {
		lowerHTML := strings.ToLower(html)
		// 找开 <body 标签的位置；body 可能带属性，需要找 > 关闭
		if start := strings.Index(lowerHTML, "<body"); start != -1 {
			if end := strings.Index(lowerHTML[start:], ">"); end != -1 {
				insertAt := start + end + 1
				html = html[:insertAt] + "\n" + p.seoSetting.CustomBodyStartCode + html[insertAt:]
			}
		}
	}

	return html
}

// cdnURLRe 匹配 src/href 属性里以站内媒体目录开头的地址
var cdnURLRe = regexp.MustCompile(`((?:src|href)=["'])(/(?:images|post-images|media)/)`)

// cdnExcludedPrefixes 是构建时生成、只存在于站点输出目录的文件（PWA 图标、iOS 启动图）。
// 图片 CDN 只同步站点源目录里的 images / post-images / media，这些文件不在 CDN 上，改写后会 404
var cdnExcludedPrefixes = []string{"/images/icons/", splashDir}

// rewriteCdnURLs 将静态资源路径替换为 CDN 地址
func (p *HtmlPostProcessor) rewriteCdnURLs(html string) string {
	if p.cdnSetting == nil || !p.cdnSetting.Enabled {
		return html
	}

	cdnBase := p.buildCdnBase()
	if cdnBase == "" {
		return html
	}

	var sb strings.Builder
	last := 0
	for _, m := range cdnURLRe.FindAllStringSubmatchIndex(html, -1) {
		pathStart := m[4]
		excluded := false
		for _, prefix := range cdnExcludedPrefixes {
			if strings.HasPrefix(html[pathStart:], prefix) {
				excluded = true
				break
			}
		}
		if excluded {
			continue
		}
		sb.WriteString(html[last:pathStart])
		sb.WriteString(cdnBase)
		last = pathStart
	}
	sb.WriteString(html[last:])
	return sb.String()
}

// buildCdnBase 构建 CDN 基础 URL
func (p *HtmlPostProcessor) buildCdnBase() string {
	switch p.cdnSetting.Provider {
	case "jsdelivr":
		if p.cdnSetting.GithubUser == "" || p.cdnSetting.GithubRepo == "" {
			return ""
		}
		branch := p.cdnSetting.GithubBranch
		if branch == "" {
			branch = "main"
		}
		return fmt.Sprintf("https://cdn.jsdelivr.net/gh/%s/%s@%s",
			p.cdnSetting.GithubUser, p.cdnSetting.GithubRepo, branch)
	case "custom":
		return strings.TrimRight(p.cdnSetting.BaseURL, "/")
	default:
		return ""
	}
}

// SetAuthor 设置 JSON-LD 中文章作者的名字。博客名与作者名常常不同（如博客「述尔」、作者「Eliauk」），
// 不应再把站点名当作者名输出。
func (p *HtmlPostProcessor) SetAuthor(name string) {
	p.author = strings.TrimSpace(name)
}

// absURL 把站内相对路径（如 /post-images/a.webp）补全为带域名的绝对地址。
// og:image、twitter:image、JSON-LD 的 image/logo 必须是绝对 URL，社交平台和搜索引擎不解析相对路径。
// 已是 http(s):// 或协议相对（//cdn...）的地址原样返回；未配置域名时无法补全，也原样返回。
func (p *HtmlPostProcessor) absURL(u string) string {
	if u == "" || p.domain == "" || strings.HasPrefix(u, "//") || strings.Contains(u, "://") {
		return u
	}
	return strings.TrimRight(p.domain, "/") + "/" + strings.TrimLeft(u, "/")
}

// authorJSON 文章作者的 Person 对象：名字取 siteAuthor，未设置时回退到站点名；附站点地址便于搜索引擎归并作者实体。
func (p *HtmlPostProcessor) authorJSON() map[string]any {
	name := p.author
	if name == "" {
		name = p.siteName
	}
	author := map[string]any{"@type": "Person", "name": name}
	if p.domain != "" {
		author["url"] = strings.TrimRight(p.domain, "/") + "/"
	}
	return author
}

// escapeAttr 转义 HTML 属性值中的特殊字符
func escapeAttr(s string) string {
	s = strings.ReplaceAll(s, `&`, `&amp;`)
	s = strings.ReplaceAll(s, `"`, `&quot;`)
	s = strings.ReplaceAll(s, `<`, `&lt;`)
	s = strings.ReplaceAll(s, `>`, `&gt;`)
	return s
}

// injectPwa 在 </head> 前插入 PWA 相关标签
func (p *HtmlPostProcessor) injectPwa(html string) string {
	if p.pwaSetting == nil || !p.pwaSetting.Enabled {
		return html
	}

	var sb strings.Builder

	sb.WriteString(`<link rel="manifest" href="/manifest.json">` + "\n")

	if p.pwaSetting.ThemeColor != "" {
		sb.WriteString(fmt.Sprintf(`<meta name="theme-color" content="%s">`+"\n", escapeAttr(p.pwaSetting.ThemeColor)))
	}

	sb.WriteString(`<meta name="apple-mobile-web-app-capable" content="yes">` + "\n")
	sb.WriteString(`<meta name="mobile-web-app-capable" content="yes">` + "\n")
	sb.WriteString(`<meta name="apple-mobile-web-app-status-bar-style" content="default">` + "\n")

	appName := p.pwaSetting.AppName
	if appName == "" {
		appName = p.siteName
	}
	sb.WriteString(fmt.Sprintf(`<meta name="apple-mobile-web-app-title" content="%s">`+"\n", escapeAttr(appName)))

	// apple-touch-icon 180x180（iOS 标准尺寸）
	icon180 := "/images/icons/icon-180x180.png"
	sb.WriteString(fmt.Sprintf(`<link rel="apple-touch-icon" sizes="180x180" href="%s">`+"\n", escapeAttr(icon180)))

	// 标准 favicon 192x192（构建时统一生成到固定路径）
	icon192 := "/images/icons/icon-192x192.png"
	sb.WriteString(fmt.Sprintf(`<link rel="icon" type="image/png" sizes="192x192" href="%s">`+"\n", escapeAttr(icon192)))

	// iOS 启动画面：iOS 不用 manifest 的背景色，没有匹配设备的启动图就先白屏（图片由 RenderAppleSplash 生成）
	for _, screen := range appleSplashScreens {
		sb.WriteString(fmt.Sprintf(`<link rel="apple-touch-startup-image" media="%s" href="%s">`+"\n", escapeAttr(screen.Media()), escapeAttr(screen.Href())))
	}

	// Windows 磁贴
	if p.pwaSetting.ThemeColor != "" {
		sb.WriteString(fmt.Sprintf(`<meta name="msapplication-TileColor" content="%s">`+"\n", escapeAttr(p.pwaSetting.ThemeColor)))
	}
	sb.WriteString(fmt.Sprintf(`<meta name="msapplication-TileImage" content="%s">`+"\n", escapeAttr(icon192)))

	sb.WriteString(`<script>if('serviceWorker' in navigator){navigator.serviceWorker.register('/sw.js')}</script>` + "\n")

	inject := sb.String()
	idx := strings.LastIndex(strings.ToLower(html), "</head>")
	if idx == -1 {
		return html
	}
	return html[:idx] + inject + html[idx:]
}

// stripHTML 简单去除 HTML 标签
func stripHTML(s string) string {
	var sb strings.Builder
	inTag := false
	for _, r := range s {
		switch {
		case r == '<':
			inTag = true
		case r == '>':
			inTag = false
		case !inTag:
			sb.WriteRune(r)
		}
	}
	result := sb.String()
	// 压缩连续空白
	result = strings.Join(strings.Fields(result), " ")
	return strings.TrimSpace(result)
}

// seoDesc 返回给搜索引擎用的站点描述：SEO 设置里的 MetaDescription 优先，为空时回退到站点描述。
func (p *HtmlPostProcessor) seoDesc() string {
	if p.seoSetting != nil {
		if d := strings.TrimSpace(p.seoSetting.MetaDescription); d != "" {
			return d
		}
	}
	return p.siteDesc
}

// homeTitle 返回 SEO 设置里的首页标题，未设置时为空。
func (p *HtmlPostProcessor) homeTitle() string {
	if p.seoSetting == nil {
		return ""
	}
	return strings.TrimSpace(p.seoSetting.HomeTitle)
}

// isHome 只认首页第一页；分页（/page/2/）保留主题自己的标题。
func (p *HtmlPostProcessor) isHome(pageType, pageURL string) bool {
	return pageType == "index" && (pageURL == "/" || pageURL == "")
}

// replaceTitle 替换 <head> 里第一个 <title> 的内容；title 为空或页面没有 <title> 时原样返回。
func (p *HtmlPostProcessor) replaceTitle(html, title string) string {
	if title == "" {
		return html
	}
	lower := strings.ToLower(html)
	start := strings.Index(lower, "<title")
	if start == -1 {
		return html
	}
	open := strings.Index(lower[start:], ">")
	end := strings.Index(lower[start:], "</title>")
	if open == -1 || end == -1 || end < open {
		return html
	}
	return html[:start+open+1] + escapeAttr(title) + html[start+end:]
}

// postDescription 文章摘要的取值规则（meta description 与 llms.txt 共用）：
// 文章的 SEO 描述 → 摘要（去 HTML）→ 正文前 160 字。
func postDescription(post *template.PostView) string {
	if post.Description != "" {
		return post.Description
	}
	if post.Abstract != "" {
		if plain := strings.TrimSpace(stripHTML(string(post.Abstract))); plain != "" {
			return plain
		}
	}
	plain := stripHTML(string(post.Content))
	if r := []rune(plain); len(r) > 160 {
		return string(r[:160])
	}
	return plain
}
