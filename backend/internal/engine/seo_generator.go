package engine

import (
	"encoding/xml"
	"fmt"
	"log/slog"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"gridea-pro/backend/internal/template"
)

// SeoGenerator 负责生成 SEO 相关文件（RSS、Sitemap、Robots.txt）
type SeoGenerator struct {
	logger   *slog.Logger
	manifest *RenderManifest
}

// NewSeoGenerator 创建 SeoGenerator
func NewSeoGenerator() *SeoGenerator {
	return &SeoGenerator{
		logger: slog.Default(),
	}
}

// SetManifest 设置渲染产物跟踪器
func (g *SeoGenerator) SetManifest(m *RenderManifest) {
	g.manifest = m
}

// RenderRobotsTxt 自动生成 robots.txt。
// custom 非空时直接以其作为完整内容（用户接管 robots.txt 全部内容）；为空时使用默认模板。
// agentSearch 开启时在默认模板末尾附 Agent 搜索端点指引（自定义内容不改动）。
func (g *SeoGenerator) RenderRobotsTxt(buildDir string, data *template.TemplateData, custom string, agentSearch bool) error {
	var content string
	if strings.TrimSpace(custom) != "" {
		content = strings.TrimRight(custom, "\n") + "\n"
	} else {
		var sb strings.Builder
		sb.WriteString("User-agent: *\n")
		sb.WriteString("Allow: /\n")
		if domainUrl := strings.TrimRight(data.ThemeConfig.Domain, "/"); domainUrl != "" {
			sb.WriteString(fmt.Sprintf("\nSitemap: %s/sitemap.xml\n", domainUrl))
		}
		if agentSearch {
			sb.WriteString(fmt.Sprintf("# Agent search: %s\n", AgentSearchEndpoint(data.ThemeConfig.Domain)))
		}
		content = sb.String()
	}
	return g.manifest.WriteFile(filepath.Join(buildDir, "robots.txt"), []byte(content), 0644)
}

// googleVerificationFileRe 匹配 Google Search Console「HTML 文件」验证方式下载的文件名。
var googleVerificationFileRe = regexp.MustCompile(`^google[0-9a-zA-Z]+\.html$`)

// GoogleVerificationFileName 判断用户填写的 Google 验证值是否为 HTML 验证文件名（如 google1a2b3c.html）。
// 是则返回规范化后的文件名，否则返回空串（按 meta 标签验证码处理）。
// Search Console 同时提供 meta 标签与 HTML 文件两种验证方式，设置项里两种值都可能被填入。
func GoogleVerificationFileName(code string) string {
	code = strings.TrimSpace(code)
	if googleVerificationFileRe.MatchString(code) {
		return code
	}
	return ""
}

// RenderGoogleVerificationFile 当 Google 验证值是 HTML 验证文件名时，在站点根目录生成该验证文件。
// 文件内容与 Search Console 下发的文件一致：google-site-verification: <文件名>
func (g *SeoGenerator) RenderGoogleVerificationFile(buildDir, code string) error {
	name := GoogleVerificationFileName(code)
	if name == "" {
		return nil
	}
	content := "google-site-verification: " + name
	return g.manifest.WriteFile(filepath.Join(buildDir, name), []byte(content), 0644)
}

// getMimeType 根据图片后缀返回 MIME
func getMimeType(imgUrl string) string {
	ext := strings.ToLower(filepath.Ext(imgUrl))
	switch ext {
	case ".png":
		return "image/png"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".svg":
		return "image/svg+xml"
	default:
		return "image/jpeg"
	}
}

// safeUrl 将含有中文或空格的 URL 转成标准的百分号编码 URL
func safeUrl(raw string) string {
	needsParse := false
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c >= 0x80 || c == ' ' || c == '"' || c == '<' || c == '>' || c == '\\' || c == '^' || c == '`' || c == '{' || c == '|' || c == '}' {
			needsParse = true
			break
		}
	}
	if !needsParse {
		return raw
	}

	parsed, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	return parsed.String()
}

// RenderRSS 渲染 RSS 订阅 (feed.xml, RSS 2.0 规范)
func (g *SeoGenerator) RenderRSS(buildDir string, data *template.TemplateData) error {
	domainUrl := strings.TrimRight(data.ThemeConfig.Domain, "/")
	if domainUrl == "" {
		g.logger.Error("警告：未配置域名，RSS (feed.xml) 中的链接可能无效")
	}

	// 与 sitemap 同理取内容的修改时间，不取生成时间；没有文章时不写
	lastBuild := ""
	if t := latestPostUpdate(getVisiblePosts(data.Posts)); !t.IsZero() {
		lastBuild = t.Format(time.RFC1123Z)
	}

	language := data.ThemeConfig.Language
	if language == "" {
		language = "zh-cn"
	}

	feed := rssFeed{
		Version: "2.0",
		Atom:    "http://www.w3.org/2005/Atom",
		Channel: rssChannel{
			Title:         data.ThemeConfig.SiteName,
			Link:          safeUrl(domainUrl + "/"),
			Description:   data.ThemeConfig.SiteDescription,
			Language:      language,
			Generator:     "Gridea Pro",
			LastBuildDate: lastBuild,
			AtomLink: rssAtomLink{
				Href: safeUrl(domainUrl + "/feed.xml"),
				Rel:  "self",
				Type: "application/rss+xml",
			},
		},
	}

	feedCount := data.ThemeConfig.FeedCount
	if feedCount <= 0 {
		feedCount = 20
	}

	count := 0
	listPosts := getVisiblePosts(data.Posts)
	for _, post := range listPosts {
		if count >= feedCount {
			break
		}

		content := string(post.Content)
		if !data.ThemeConfig.FeedFullText {
			if string(post.Abstract) != "" {
				content = string(post.Abstract)
			} else {
				runes := []rune(content)
				if len(runes) > 200 {
					content = string(runes[:200]) + "..."
				}
			}
		}

		link := domainUrl + post.Link
		if domainUrl == "" {
			link = post.Link
		}

		content = strings.ReplaceAll(content, "src=\"/", "src=\""+safeUrl(domainUrl)+"/")
		content = strings.ReplaceAll(content, "href=\"/", "href=\""+safeUrl(domainUrl)+"/")

		var enclosure *rssEnclosure
		if post.Feature != "" {
			featureImage := post.Feature
			if !strings.HasPrefix(featureImage, "http") {
				if strings.HasPrefix(featureImage, "/") {
					featureImage = domainUrl + featureImage
				} else {
					featureImage = domainUrl + "/" + featureImage
				}
			}
			enclosure = &rssEnclosure{
				URL:    safeUrl(featureImage),
				Length: "0",
				Type:   getMimeType(featureImage),
			}
		}

		var categories []string
		for _, t := range post.Tags {
			categories = append(categories, t.Name)
		}

		feed.Channel.Items = append(feed.Channel.Items, rssItem{
			Title:       post.Title,
			Link:        safeUrl(link),
			Guid:        rssGuid{IsPermaLink: true, Value: safeUrl(link)},
			PubDate:     post.Date.Format(time.RFC1123Z),
			Description: CDATA{Text: content},
			Categories:  categories,
			Enclosure:   enclosure,
		})
		count++
	}

	rssData, err := xml.MarshalIndent(feed, "", "  ")
	if err != nil {
		return fmt.Errorf("生成 feed.xml 失败: %w", err)
	}

	finalOutput := []byte(xml.Header + string(rssData))

	g.logger.Info(fmt.Sprintf("✅ RSS (feed.xml) 生成成功 (%d 篇文章)", len(feed.Channel.Items)))
	return g.manifest.WriteFile(filepath.Join(buildDir, "feed.xml"), finalOutput, 0644)
}

// RenderSitemap 渲染站点地图 (sitemap.xml)
func (g *SeoGenerator) RenderSitemap(buildDir string, data *template.TemplateData) error {
	domainUrl := strings.TrimRight(data.ThemeConfig.Domain, "/")
	if domainUrl == "" {
		g.logger.Error("警告：未配置域名，Sitemap (sitemap.xml) 中的链接可能无效")
	}

	// lastmod 取内容自身的修改时间而不是生成时间：内容没变时 sitemap.xml 逐字节不变，
	// 发布才能识别出「无变化」而跳过上传；搜索引擎也只该看到真实的修改时间。
	listPosts := getVisiblePosts(data.Posts)
	siteLastMod := latestPostLastMod(listPosts)

	urlset := sitemapURLSet{
		Xmlns:   "http://www.sitemaps.org/schemas/sitemap/0.9",
		ImageNs: "http://www.google.com/schemas/sitemap-image/1.1",
	}

	// 1. 首页
	urlset.Urls = append(urlset.Urls, sitemapURL{
		Loc:        safeUrl(domainUrl + "/"),
		LastMod:    siteLastMod,
		ChangeFreq: "daily",
		Priority:   "1.0",
	})

	// 2. 文章页
	for _, post := range listPosts {
		link := domainUrl + post.Link
		if domainUrl == "" {
			link = post.Link
		}
		var imageNode *sitemapImage
		if post.Feature != "" {
			featureImage := post.Feature
			if !strings.HasPrefix(featureImage, "http") {
				if strings.HasPrefix(featureImage, "/") {
					featureImage = domainUrl + featureImage
				} else {
					featureImage = domainUrl + "/" + featureImage
				}
			}
			imageNode = &sitemapImage{Loc: safeUrl(featureImage)}
		}

		urlset.Urls = append(urlset.Urls, sitemapURL{
			Loc:        safeUrl(link),
			LastMod:    post.UpdatedAt.Format("2006-01-02T15:04:05-07:00"),
			ChangeFreq: "monthly",
			Priority:   "0.9",
			Image:      imageNode,
		})
	}

	// 3. 博客列表页
	postPath := blogListPath(data.ThemeConfig.PostPath)
	urlset.Urls = append(urlset.Urls, sitemapURL{
		Loc:        safeUrl(domainUrl + "/" + postPath + "/"),
		LastMod:    siteLastMod,
		ChangeFreq: "daily",
		Priority:   "0.7",
	})

	// 4. 闪念页（有闪念内容时才加入）
	if len(data.Memos) > 0 {
		memosPath := data.ThemeConfig.MemosPath
		if memosPath == "" {
			memosPath = DefaultMemosPath
		}
		urlset.Urls = append(urlset.Urls, sitemapURL{
			Loc:        safeUrl(domainUrl + "/" + memosPath + "/"),
			LastMod:    latestMemoLastMod(data.Memos),
			ChangeFreq: "daily",
			Priority:   "0.6",
		})
	}

	// 5. 标签总览页
	tagsPath := data.ThemeConfig.TagsPath
	if tagsPath == "" {
		tagsPath = DefaultTagsPath
	}
	urlset.Urls = append(urlset.Urls, sitemapURL{
		Loc:        safeUrl(domainUrl + "/" + tagsPath + "/"),
		LastMod:    siteLastMod,
		ChangeFreq: "weekly",
		Priority:   "0.5",
	})

	// 6. 归档页
	urlset.Urls = append(urlset.Urls, sitemapURL{
		Loc:        safeUrl(domainUrl + "/" + DefaultArchivesPath + "/"),
		LastMod:    siteLastMod,
		ChangeFreq: "monthly",
		Priority:   "0.5",
	})

	// 6.1 主题自带的独立页面
	for _, slug := range data.ThemePages {
		urlset.Urls = append(urlset.Urls, sitemapURL{
			Loc:        safeUrl(domainUrl + "/" + slug + "/"),
			LastMod:    siteLastMod,
			ChangeFreq: "weekly",
			Priority:   "0.6",
		})
	}

	// 7. 个别标签页
	for _, tag := range data.Tags {
		urlset.Urls = append(urlset.Urls, sitemapURL{
			Loc:        safeUrl(domainUrl + tag.Link),
			LastMod:    siteLastMod,
			ChangeFreq: "weekly",
			Priority:   "0.4",
		})
	}

	// 8. 分类总览页与各分类页。
	// 只在真的有分类时收录——没有分类时这两类页面根本不会被渲染出来，
	// 写进 sitemap 会变成 404 链接。
	if len(data.Categories) > 0 {
		categoriesPath := categoriesPathOf(data.ThemeConfig.CategoriesPath)
		urlset.Urls = append(urlset.Urls, sitemapURL{
			Loc:        safeUrl(domainUrl + "/" + categoriesPath + "/"),
			LastMod:    siteLastMod,
			ChangeFreq: "weekly",
			Priority:   "0.5",
		})
		for _, cat := range data.Categories {
			urlset.Urls = append(urlset.Urls, sitemapURL{
				Loc:        safeUrl(domainUrl + cat.Link),
				LastMod:    siteLastMod,
				ChangeFreq: "weekly",
				Priority:   "0.4",
			})
		}
	}

	// 9. 友链页
	linkPath := data.ThemeConfig.LinkPath
	if linkPath == "" {
		linkPath = DefaultLinksPath
	}
	urlset.Urls = append(urlset.Urls, sitemapURL{
		Loc:        safeUrl(domainUrl + "/" + linkPath + "/"),
		LastMod:    siteLastMod,
		ChangeFreq: "monthly",
		Priority:   "0.3",
	})

	sitemapData, err := xml.MarshalIndent(urlset, "", "  ")
	if err != nil {
		return fmt.Errorf("生成 sitemap.xml 失败: %w", err)
	}

	finalOutput := []byte(xml.Header + string(sitemapData))

	g.logger.Info(fmt.Sprintf("✅ Sitemap (sitemap.xml) 生成成功 (%d 个链接)", len(urlset.Urls)))
	return g.manifest.WriteFile(filepath.Join(buildDir, "sitemap.xml"), finalOutput, 0644)
}

// latestPostLastMod 返回列表中最近一次修改的时间（sitemap 的 W3C 格式）；没有文章时返回空，不写 lastmod。
func latestPostLastMod(posts []template.PostView) string {
	latest := latestPostUpdate(posts)
	if latest.IsZero() {
		return ""
	}
	return latest.Format("2006-01-02T15:04:05-07:00")
}

func latestPostUpdate(posts []template.PostView) time.Time {
	var latest time.Time
	for _, p := range posts {
		if p.UpdatedAt.After(latest) {
			latest = p.UpdatedAt
		}
	}
	return latest
}

// latestMemoLastMod 返回最新一条闪念的日期（YYYY-MM-DD，W3C 格式允许只写日期）。
func latestMemoLastMod(memos []template.MemoView) string {
	latest := ""
	for _, m := range memos {
		if m.CreatedAtISO > latest {
			latest = m.CreatedAtISO
		}
	}
	return latest
}
