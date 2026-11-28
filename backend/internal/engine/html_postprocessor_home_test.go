package engine

import (
	"strings"
	"testing"

	"gridea-pro/backend/internal/domain"
)

func newHomePP(seo domain.SeoSetting) *HtmlPostProcessor {
	return NewHtmlPostProcessor(&seo, nil, nil, "https://example.com", "述尔", "一个产品经理的碎碎念", "zh-CN", "", "t", "1", false)
}

const homeHTML = `<html><head><title>述尔</title></head><body><p class="sidebar__desc">一个产品经理的碎碎念</p></body></html>`

// 首页标题与 SEO 描述都填了：首页 <title>、og:title、meta description、WebSite 描述都用 SEO 设置；
// 页面上展示的标语（主题渲染的 siteDescription）不受影响。
func TestHomeTitleAndMetaDescription(t *testing.T) {
	pp := newHomePP(domain.SeoSetting{EnableOpenGraph: true, EnableJsonLD: true,
		HomeTitle: "述尔｜一个产品经理的碎碎念｜说给你听", MetaDescription: "述尔（are.ink）是产品经理 Eliauk 的个人博客。"})
	out := pp.Process(homeHTML, "index", "/", nil)
	for _, want := range []string{
		"<title>述尔｜一个产品经理的碎碎念｜说给你听</title>",
		`<meta name="description" content="述尔（are.ink）是产品经理 Eliauk 的个人博客。">`,
		`<meta property="og:title" content="述尔｜一个产品经理的碎碎念｜说给你听">`,
		`"description":"述尔（are.ink）是产品经理 Eliauk 的个人博客。"`,
		`<p class="sidebar__desc">一个产品经理的碎碎念</p>`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("缺少 %s\n%s", want, out)
		}
	}
	if strings.Count(out, "<title>") != 1 {
		t.Errorf("<title> 应该只有一个:\n%s", out)
	}
}

// 分页和其他列表页保留主题自己的标题，但描述同样用 SEO 描述。
func TestHomeTitleOnlyOnFirstPage(t *testing.T) {
	pp := newHomePP(domain.SeoSetting{HomeTitle: "首页标题", MetaDescription: "SEO 描述"})
	for _, c := range []struct{ typ, url string }{{"index", "/page/2/"}, {"tags", "/tags/"}} {
		out := pp.Process(homeHTML, c.typ, c.url, nil)
		if !strings.Contains(out, "<title>述尔</title>") {
			t.Errorf("%s 不应替换标题:\n%s", c.url, out)
		}
		if !strings.Contains(out, `content="SEO 描述"`) {
			t.Errorf("%s 应使用 SEO 描述:\n%s", c.url, out)
		}
	}
}

// 都不填：行为与以前一致（主题标题 + 站点描述）。
func TestHomeSeoFallback(t *testing.T) {
	out := newHomePP(domain.SeoSetting{}).Process(homeHTML, "index", "/", nil)
	if !strings.Contains(out, "<title>述尔</title>") || !strings.Contains(out, `<meta name="description" content="一个产品经理的碎碎念">`) {
		t.Errorf("未设置时应回退到主题标题和站点描述:\n%s", out)
	}
}
