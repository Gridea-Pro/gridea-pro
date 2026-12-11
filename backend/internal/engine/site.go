package engine

import "gridea-pro/backend/internal/domain"

// SiteRepos 渲染一个站点用到的全部数据源。
// 桌面端和 MCP 都经 NewForSite 组装引擎：两边各接各的话，漏接一个就会让同一个站点生成出不同的结果
// （MCP 曾漏接 PWA，生成的站点缺 manifest.json、sw.js）。
type SiteRepos struct {
	Post       domain.PostRepository
	Theme      domain.ThemeRepository
	Setting    domain.SettingRepository
	Menu       domain.MenuRepository
	Link       domain.LinkRepository
	Tag        domain.TagRepository
	Memo       domain.MemoRepository
	Category   domain.CategoryRepository
	Comment    domain.CommentRepository
	SeoSetting domain.SeoSettingRepository
	CdnSetting domain.CdnSettingRepository
	PwaSetting domain.PwaSettingRepository
}

// NewForSite 用站点的全部数据源组装渲染引擎。
func NewForSite(appDir string, r SiteRepos) *Engine {
	e := New(appDir, r.Post, r.Theme, r.Setting)
	e.SetMenuRepo(r.Menu)
	e.SetLinkRepo(r.Link)
	e.SetTagRepo(r.Tag)
	e.SetMemoRepo(r.Memo)
	e.SetCategoryRepo(r.Category)
	e.SetCommentRepo(r.Comment)
	e.SetSeoSettingRepo(r.SeoSetting)
	e.SetCdnSettingRepo(r.CdnSetting)
	e.SetPwaSettingRepo(r.PwaSetting)
	return e
}
