package engine

import (
	"net/url"
	"strings"

	"gridea-pro/backend/internal/template"
)

// menuEntryFor 返回菜单（含子菜单）里第一个指向站内 /<sitePath>/ 的菜单名，没有则返回 ""。
// 菜单链接可能写成 /memos、/memos/、memos/#x，或带上站点域名的完整网址，都按同一个页面算；
// 指向其他域名的链接不算。
func menuEntryFor(menus []template.MenuView, siteDomain, sitePath string) string {
	want := strings.Trim(sitePath, "/")
	if want == "" {
		return ""
	}
	siteHost := ""
	if u, err := url.Parse(siteDomain); err == nil {
		siteHost = u.Host
	}
	for _, m := range menus {
		if menuLinkPath(m.Link, siteHost) == want {
			return m.Name
		}
		if name := menuEntryFor(m.Children, siteDomain, sitePath); name != "" {
			return name
		}
	}
	return ""
}

// menuLinkPath 取菜单链接在本站内的路径（去掉首尾斜杠、查询和锚点）；不是本站链接时返回 ""。
func menuLinkPath(link, siteHost string) string {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil {
		return ""
	}
	if u.Host != "" && u.Host != siteHost {
		return ""
	}
	return strings.Trim(u.Path, "/")
}

// warnMissingPageTemplate 在主题缺少某个页面模板、而菜单又指向这个页面时给出警告——
// 否则访客点菜单只会看到 404，用户在应用里却毫无察觉。菜单没指向它时保持安静。
func (r *PageRenderer) warnMissingPageTemplate(data *template.TemplateData, pageName, sitePath string) {
	if name := menuEntryFor(data.Menus, data.ThemeConfig.Domain, sitePath); name != "" {
		r.addWarning("当前主题没有%s页面，菜单里的「%s」（/%s/）会打不开；可以换一个带%s页面的主题，或从菜单里移除这一项",
			pageName, name, strings.Trim(sitePath, "/"), pageName)
	}
}
