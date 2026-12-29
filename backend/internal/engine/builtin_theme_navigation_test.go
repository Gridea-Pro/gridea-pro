package engine

import (
	"strings"
	"testing"

	"gridea-pro/backend/internal/template"
)

func TestBuiltinNavigation(t *testing.T) {
	for _, name := range []string{"amore", "amore-jinja2", "inotes", "letters-theme"} {
		t.Run(name, func(t *testing.T) {
			r := newRealPageRenderer(t, stageTheme(t, name), name, t.TempDir())
			d := memosLinksTestData(name, nil)
			render := func(page string) string {
				t.Helper()
				html, err := r.renderer.Render(page, d)
				if err != nil {
					t.Fatal(err)
				}
				return html
			}
			switch name {
			case "amore", "amore-jinja2":
				d.Post = categoryTestData(name).Posts[0]
				d.Post.FileName = "about-go"
				d.Post.Link = "/essays/about-go/"
				d.Post.RelatedPosts = []template.SimplePostView{{Title: "Related", Link: "/essays/related/"}}
				if html := render("post"); !strings.Contains(html, "/essays/related/") || !strings.Contains(html, "上一篇") {
					t.Error("ordinary post lost navigation")
				}
				d.Post.FileName = "about"
				d.Post.Link = "/essays/about/"
				if strings.Contains(render("about"), "/essays/related/") {
					t.Error("about page has recommendations")
				}
			case "inotes":
				for _, page := range []string{"404", "memos"} {
					for _, enabled := range []bool{false, true} {
						d.ThemeConfig.FeedEnabled = enabled
						html := render(page)
						if strings.Contains(html, "/atom.xml") || strings.Contains(html, "application/rss+xml") != enabled || strings.Contains(html, `class="rss"`) != enabled || (enabled && strings.Count(html, "/feed.xml") != 2) {
							t.Errorf("%s: unexpected RSS links, enabled=%v", page, enabled)
						}
					}
				}
			case "letters-theme":
				if !strings.Contains(render("memos"), `id="memo-m1"`) {
					t.Fatal("missing memo target")
				}
			}
		})
	}
}
