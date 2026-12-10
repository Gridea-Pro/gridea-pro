package engine

import (
	"fmt"
	stdhtml "html"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gridea-pro/backend/internal/template"
)

// sectionURL 拼出文章 / 标签页的站内网址。prefix 为空表示「精简」模式，页面直接放在站点根目录。
// 文章、标签的网址只在这里拼，渲染目录、页面链接、分页基址都由它（或同一规则的 filepath.Join）得出。
func sectionURL(prefix, slug string) string {
	if prefix == "" {
		return "/" + slug + "/"
	}
	return "/" + prefix + "/" + slug + "/"
}

// blogListPath 博客列表页所在目录。精简模式下文章散在根目录，列表页仍留在 /post/：
// 默认菜单「博客」指向 /post，主题里「查看更多」也按 postPath|default:"post" 拼。
func blogListPath(postPath string) string {
	if postPath == "" {
		return DefaultPostPath
	}
	return postPath
}

// rootConflicts 在精简模式下找出与站点已占用路径同名的文章和标签。
//
// 精简模式把文章（或标签页）直接放在根目录，文件名一旦和 tags、archives、主题资源目录、
// 主题独立页面同名，就会互相覆盖。优先级：站点页面与主题页面 > 文章 > 标签。
// 冲突的条目不渲染，并给出渲染警告让用户改名——比悄悄覆盖掉一个页面好排查。
func (r *PageRenderer) rootConflicts(data *template.TemplateData) (posts, tags map[string]bool) {
	cfg := data.ThemeConfig
	posts, tags = map[string]bool{}, map[string]bool{}
	if cfg.PostPath != "" && cfg.TagPath != "" {
		return posts, tags
	}

	taken := r.reservedRootPaths(cfg)
	for _, slug := range data.ThemePages {
		taken[slug] = true
	}

	if cfg.PostPath == "" {
		var names []string
		for _, p := range data.Posts {
			if p.Published && taken[p.FileName] {
				posts[p.FileName] = true
				names = append(names, p.FileName)
			}
		}
		if len(names) > 0 {
			sort.Strings(names)
			r.addWarning("文章网址为「精简」模式，以下文章的网址与站点页面重名，已跳过，请修改文章 URL：%s",
				strings.Join(summarizeNames(names, 5), "、"))
		}
		for _, p := range data.Posts {
			if p.Published && !posts[p.FileName] {
				taken[p.FileName] = true
			}
		}
	}

	if cfg.TagPath == "" {
		var names []string
		for _, t := range data.Tags {
			if taken[t.Slug] {
				tags[t.Slug] = true
				names = append(names, t.Name)
			}
		}
		if len(names) > 0 {
			sort.Strings(names)
			r.addWarning("标签网址为「精简」模式，以下标签的网址与站点页面或文章重名，标签页已跳过，请修改标签 URL：%s",
				strings.Join(summarizeNames(names, 5), "、"))
		}
	}
	return posts, tags
}

// writeRedirect 在 dir 写一个跳转页，把旧网址带到 target（站内绝对路径，如 /hello/）。
// 精简模式下文章从 /post/xxx/ 挪到了 /xxx/，菜单里写死的链接、外部引用和搜索引擎收录的旧网址
// 靠它继续可用。canonical 指向新网址并标 noindex，搜索引擎会把权重转到新网址。
func (r *PageRenderer) writeRedirect(dir, target, domain string) error {
	canonical := target
	if domain != "" {
		canonical = strings.TrimRight(domain, "/") + target
	}
	t := stdhtml.EscapeString(target)
	c := stdhtml.EscapeString(canonical)
	page := fmt.Sprintf(`<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<title>Redirecting…</title>
<link rel="canonical" href="%s">
<meta name="robots" content="noindex">
<meta http-equiv="refresh" content="0; url=%s">
</head>
<body><a href="%s">%s</a></body>
</html>
`, c, t, t, c)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	return r.manifest.WriteFile(filepath.Join(dir, FileIndexHTML), []byte(page), 0644)
}

// PrepareRootPaths 每次整站渲染前调用：算出精简模式下需要跳过的文章和标签。
func (r *PageRenderer) PrepareRootPaths(data *template.TemplateData) {
	r.skipPosts, r.skipTags = r.rootConflicts(data)
}

// SkipPost 报告这篇文章是否因网址冲突而不渲染（见 rootConflicts）。
func (r *PageRenderer) SkipPost(fileName string) bool { return r.skipPosts[fileName] }
