package engine

import (
	"fmt"
	"gridea-pro/backend/internal/template"
	"sort"
	"strings"
	"unicode/utf8"
)

// 列表类页面（文章列表、标签、分类、归档、闪念、友链）的 meta description。
//
// 这些页面过去都沿用同一句站点描述，搜索引擎会把几十个标签页判成重复描述，摘要也说不清
// "这一页有什么"。这里按页面实际内容生成：页面类型 + 数量 + 前几篇文章标题；文章太少、
// 摘要过短时补上第一篇文章的描述。首页、404 不在此列，仍用站点描述。

const (
	pageDescMaxRunes = 120 // 中文摘要在搜索结果里大约显示 80–120 字
	pageDescMinRunes = 60  // 短于这个长度时补第一篇文章的描述
)

type pageDescLang struct {
	blog, tag, categoryNoDesc, archives, tags, categories, memos, memosEmpty, links, linksEmpty string
	quote, snippet                                                                              func(string) string
	sep, more, stop                                                                             string
}

var (
	pageDescZh = pageDescLang{
		blog:           "%s的全部 %d 篇文章，按发布时间排列。最新：%s",
		tag:            "%s中标签「%s」下的 %d 篇文章：%s",
		categoryNoDesc: "%s「%s」分类下的 %d 篇文章：%s",
		archives:       "%s文章归档：全部 %d 篇文章按时间倒序排列。最新：%s",
		tags:           "%s的全部 %d 个标签：%s",
		categories:     "%s的 %d 个文章分类：%s",
		memos:          "%s的闪念：%d 条随手记下的短想法，最近一条写于 %s：%s",
		memosEmpty:     "%s的闪念：随手记下的短想法。",
		links:          "%s的友情链接：%s",
		linksEmpty:     "%s的友情链接：推荐的博客与站点。",
		quote:          func(s string) string { return "《" + s + "》" },
		snippet:        func(s string) string { return "「" + s + "」" },
		sep:            "、",
		more:           "等",
		stop:           "。",
	}
	pageDescEn = pageDescLang{
		blog:           "All %[2]d posts on %[1]s, newest first. Latest: %[3]s",
		tag:            "%[3]d posts tagged \"%[2]s\" on %[1]s: %[4]s",
		categoryNoDesc: "%[3]d posts in the \"%[2]s\" category on %[1]s: %[4]s",
		archives:       "Archive of all %[2]d posts on %[1]s, newest first. Latest: %[3]s",
		tags:           "All %[2]d tags on %[1]s: %[3]s",
		categories:     "%[2]d categories on %[1]s: %[3]s",
		memos:          "Short notes on %[1]s: %[2]d memos, latest on %[3]s: %[4]s",
		memosEmpty:     "Short notes on %s.",
		links:          "Links from %[1]s: %[2]s",
		linksEmpty:     "Links from %s: recommended blogs and sites.",
		quote:          func(s string) string { return "“" + s + "”" },
		snippet:        func(s string) string { return "“" + s + "”" },
		sep:            ", ",
		more:           ", …",
		stop:           ". ",
	}
)

func pageDescLangOf(language string) pageDescLang {
	if strings.HasPrefix(strings.ToLower(language), "zh") {
		return pageDescZh
	}
	return pageDescEn
}

// joinFit 依次拼接条目，总长不超过 budget 个字符；放不下的部分以"等"收尾，至少保留一条。
func joinFit(items []string, sep, more string, budget int) string {
	var sb strings.Builder
	for i, it := range items {
		next := it
		if i > 0 {
			next = sep + it
		}
		if i > 0 && utf8.RuneCountInString(sb.String()+next) > budget {
			sb.WriteString(more)
			break
		}
		sb.WriteString(next)
	}
	return sb.String()
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return strings.TrimRight(string(r[:n-1]), " ，,。.;；、") + "…"
}

// postsDesc 用 format（剩下最后一个 %s 留给标题列表）生成摘要；文章少导致摘要过短时补第一篇的描述。
func postsDesc(l pageDescLang, posts []template.PostView, build func(titles string) string) string {
	titles := make([]string, 0, len(posts))
	for _, p := range posts {
		if t := strings.TrimSpace(p.Title); t != "" {
			titles = append(titles, l.quote(t))
		}
	}
	head := build("")
	desc := build(joinFit(titles, l.sep, l.more, pageDescMaxRunes-utf8.RuneCountInString(head)))
	if utf8.RuneCountInString(desc) < pageDescMinRunes && len(posts) > 0 {
		if extra := oneLine(postDescription(&posts[0])); extra != "" {
			desc += " — " + extra
		}
	}
	return truncateRunes(desc, pageDescMaxRunes)
}

func blogPageDesc(data *template.TemplateData, posts []template.PostView) string {
	l := pageDescLangOf(data.ThemeConfig.Language)
	return postsDesc(l, posts, func(t string) string { return fmt.Sprintf(l.blog, data.ThemeConfig.SiteName, len(posts), t) })
}

func archivesPageDesc(data *template.TemplateData, posts []template.PostView) string {
	l := pageDescLangOf(data.ThemeConfig.Language)
	return postsDesc(l, posts, func(t string) string { return fmt.Sprintf(l.archives, data.ThemeConfig.SiteName, len(posts), t) })
}

func tagPageDesc(data *template.TemplateData, tag template.TagView, posts []template.PostView) string {
	l := pageDescLangOf(data.ThemeConfig.Language)
	return postsDesc(l, posts, func(t string) string { return fmt.Sprintf(l.tag, data.ThemeConfig.SiteName, tag.Name, len(posts), t) })
}

// categoryPageDesc 分类描述写得够长就直接用（站长写的比自动生成的好）；
// 太短（如"技术文章"）撑不起一条摘要，放在开头再接上按文章生成的部分。
func categoryPageDesc(data *template.TemplateData, cat template.CategoryView, posts []template.PostView) string {
	l := pageDescLangOf(data.ThemeConfig.Language)
	own := oneLine(cat.Description)
	if utf8.RuneCountInString(own) >= pageDescMinRunes {
		return truncateRunes(own, pageDescMaxRunes)
	}
	if own != "" {
		own = strings.TrimRight(own, "。.") + l.stop
	}
	return postsDesc(l, posts, func(t string) string {
		return own + fmt.Sprintf(l.categoryNoDesc, data.ThemeConfig.SiteName, cat.Name, len(posts), t)
	})
}

// tagsPageDesc 标签总览：按文章数从多到少列出标签名。
func tagsPageDesc(data *template.TemplateData, tags []template.TagView) string {
	l := pageDescLangOf(data.ThemeConfig.Language)
	sorted := append([]template.TagView(nil), tags...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Count > sorted[j].Count })
	names := make([]string, 0, len(sorted))
	for _, t := range sorted {
		names = append(names, t.Name)
	}
	head := fmt.Sprintf(l.tags, data.ThemeConfig.SiteName, len(tags), "")
	return fmt.Sprintf(l.tags, data.ThemeConfig.SiteName, len(tags), joinFit(names, l.sep, l.more, pageDescMaxRunes-utf8.RuneCountInString(head)))
}

func categoriesPageDesc(data *template.TemplateData, cats []template.CategoryView) string {
	l := pageDescLangOf(data.ThemeConfig.Language)
	names := make([]string, 0, len(cats))
	for _, c := range cats {
		names = append(names, c.Name)
	}
	head := fmt.Sprintf(l.categories, data.ThemeConfig.SiteName, len(cats), "")
	return fmt.Sprintf(l.categories, data.ThemeConfig.SiteName, len(cats), joinFit(names, l.sep, l.more, pageDescMaxRunes-utf8.RuneCountInString(head)))
}

// memosPageDesc 闪念总览：条数、最近日期，再从最新一条起摘几句原文，让摘要有实际内容。
func memosPageDesc(data *template.TemplateData) string {
	l := pageDescLangOf(data.ThemeConfig.Language)
	if len(data.Memos) == 0 {
		return fmt.Sprintf(l.memosEmpty, data.ThemeConfig.SiteName)
	}
	memos := append([]template.MemoView(nil), data.Memos...)
	sort.SliceStable(memos, func(i, j int) bool { return memos[i].CreatedAtISO > memos[j].CreatedAtISO })
	snippets := make([]string, 0, len(memos))
	for _, m := range memos {
		if t := oneLine(stripHTML(string(m.Content))); t != "" {
			snippets = append(snippets, l.snippet(truncateRunes(t, 40)))
		}
	}
	latest := memos[0].CreatedAtISO
	head := fmt.Sprintf(l.memos, data.ThemeConfig.SiteName, len(memos), latest, "")
	desc := fmt.Sprintf(l.memos, data.ThemeConfig.SiteName, len(memos), latest,
		joinFit(snippets, l.sep, l.more, pageDescMaxRunes-utf8.RuneCountInString(head)))
	return truncateRunes(desc, pageDescMaxRunes)
}

// linksPageDesc 友链页：列出友链站点名（带上站长写的一句介绍）。友链数据由 data_builder 注入 customConfig.links。
func linksPageDesc(data *template.TemplateData) string {
	l := pageDescLangOf(data.ThemeConfig.Language)
	links, _ := data.Site.CustomConfig["links"].([]map[string]interface{})
	items := make([]string, 0, len(links))
	for _, lk := range links {
		name, _ := lk["siteName"].(string)
		desc, _ := lk["description"].(string)
		name, desc = oneLine(name), oneLine(desc)
		if name == "" {
			continue
		}
		if desc != "" {
			name += "（" + truncateRunes(desc, 30) + "）"
		}
		items = append(items, name)
	}
	if len(items) == 0 {
		return fmt.Sprintf(l.linksEmpty, data.ThemeConfig.SiteName)
	}
	head := fmt.Sprintf(l.links, data.ThemeConfig.SiteName, "")
	return truncateRunes(fmt.Sprintf(l.links, data.ThemeConfig.SiteName, joinFit(items, l.sep, l.more, pageDescMaxRunes-utf8.RuneCountInString(head))), pageDescMaxRunes)
}
