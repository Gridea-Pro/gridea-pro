package domain

import "context"

type SeoSetting struct {
	// —— 基础 SEO ——
	MetaKeywords string `json:"metaKeywords"`
	// HomeTitle 首页 <title>（含 og:title）。为空时沿用主题模板的标题；填了就以它为准，换主题也不丢。
	HomeTitle string `json:"homeTitle"`
	// MetaDescription 给搜索引擎和分享卡片看的站点描述。为空时回退到站点设置里的站点描述；
	// 与主题页面上展示的标语（siteDescription）分开，两者可以各写各的。
	MetaDescription    string `json:"metaDescription"`
	EnableCanonicalURL bool   `json:"enableCanonicalURL"`
	OgDefaultImage     string `json:"ogDefaultImage"` // 默认社交分享图（无则用站点头像）

	// —— 社交分享 / Open Graph ——
	EnableOpenGraph bool   `json:"enableOpenGraph"`
	TwitterSite     string `json:"twitterSite"`    // @username
	TwitterCreator  string `json:"twitterCreator"` // @username

	// —— 结构化数据 ——
	EnableJsonLD bool `json:"enableJsonLD"`

	// —— 站长平台验证 ——
	GoogleSearchConsoleCode string `json:"googleSearchConsoleCode"`
	BingVerificationCode    string `json:"bingVerificationCode"`
	BaiduVerificationCode   string `json:"baiduVerificationCode"`
	The360VerificationCode  string `json:"360VerificationCode"`
	YandexVerificationCode  string `json:"yandexVerificationCode"`

	// —— 网站分析统计 ——
	GoogleAnalyticsID           string `json:"googleAnalyticsId"`
	BaiduAnalyticsID            string `json:"baiduAnalyticsId"`
	PlausibleDomain             string `json:"plausibleDomain"`
	UmamiWebsiteID              string `json:"umamiWebsiteId"`
	UmamiScriptURL              string `json:"umamiScriptUrl"`
	CloudflareWebAnalyticsToken string `json:"cloudflareWebAnalyticsToken"`

	// —— 站点索引 ——
	SitemapEnabled bool   `json:"sitemapEnabled"`
	RobotsEnabled  bool   `json:"robotsEnabled"`
	RobotsCustom   string `json:"robotsCustom"` // 非空时替换默认 robots.txt 内容
	// llms.txt（https://llmstxt.org）：渲染时按分类自动生成，给 AI 读的站点导航。
	// 站点 static/ 目录里放了自己写的 llms.txt 时，以用户的文件为准，不再生成。
	LlmsTxtEnabled bool `json:"llmsTxtEnabled"`
	// LlmsTxtExtra 插在简介之后的补充说明（Markdown，不要用标题），如作者介绍、重要链接、引用须知。
	LlmsTxtExtra string `json:"llmsTxtExtra"`
	// LlmsTxtOptionalCategories 归入「## Optional」的分类 slug：AI 上下文有限时可以跳过的内容。
	LlmsTxtOptionalCategories []string `json:"llmsTxtOptionalCategories"`
	// AgentSearchEnabled 生成 Agent 搜索端点 /.well-known/search（形状对齐
	// Cloudflare Search for Agents）：渲染时写出静态索引 search-index.json 与
	// Cloudflare Pages Function，并在每页 head 注入 agent:* 发现 meta、
	// 在 llms.txt / robots.txt 里加指引。端点需要 Pages Functions 运行时
	// （部署到 Cloudflare Pages 后生效），默认关闭，避免在不支持的平台上
	// 留下指向 404 的发现 meta。
	AgentSearchEnabled bool `json:"agentSearchEnabled"`

	// —— 自定义代码注入 ——
	CustomHeadCode      string `json:"customHeadCode"`
	CustomBodyStartCode string `json:"customBodyStartCode"` // 注入 <body> 开头
	CustomBodyEndCode   string `json:"customBodyEndCode"`   // 注入 </body> 之前
}

type SeoSettingRepository interface {
	GetSeoSetting(ctx context.Context) (SeoSetting, error)
	SaveSeoSetting(ctx context.Context, setting SeoSetting) error
}

// DefaultSeoSetting 返回首次使用时的 SEO 默认值——开箱即用的"合理全开"。
// 业界惯例是博客型站点默认启用 OpenGraph / JSON-LD / Canonical URL，
// 同时默认生成 sitemap.xml 与 robots.txt。
func DefaultSeoSetting() SeoSetting {
	return SeoSetting{
		EnableJsonLD:       true,
		EnableOpenGraph:    true,
		EnableCanonicalURL: true,
		SitemapEnabled:     true,
		RobotsEnabled:      true,
		LlmsTxtEnabled:     true,
	}
}
