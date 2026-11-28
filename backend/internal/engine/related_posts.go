package engine

import (
	"html"
	"math"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"gridea-pro/backend/internal/template"
)

// 推荐阅读（post.relatedPosts）
//
// 每次构建时为每篇可见文章算一次「内容相近」的文章，主题直接取用，不必在模板里自己打分。
// 打分 = 文字相似度 + 分类/标签加分：
//   - 文字相似度：标题（计两次）、摘要描述、二三级小标题的 TF-IDF 余弦相似度。
//     英文按单词切分，中文按相邻两字切分（不依赖分词词典）；超过 60% 文章都出现的词视为通用词，不计。
//   - 同属一个「小分类」（篇数不超过全站 1/5）：+0.04。大分类（例如放了一半文章的产品分类）区分不出细分主题，不加分。
//   - 每个共同的「少见标签」（篇数不超过 max(2, 全站 1/5)，与小分类同一口径）：+0.03。挂了大半文章的大标签不加分。
//   - 总分低于 relatedMinScore 的不推荐，宁可少推也不推不相关的；同分时较新的文章在前。
const (
	relatedMaxPosts      = 4
	relatedMinScore      = 0.05
	relatedCategoryBoost = 0.04
	relatedTagBoost      = 0.03
	relatedCommonDF      = 0.6
)

var (
	relatedHeadingRe = regexp.MustCompile(`(?is)<h[23][^>]*>(.*?)</h[23]>`)
	relatedTagRe     = regexp.MustCompile(`<[^>]+>`)
)

// relatedStopRunes 是常见虚词；两个字都是虚词的相邻字对（如「的是」「我们」）不计入。
var relatedStopRunes = map[rune]bool{}

func init() {
	for _, r := range "的了是在和与我你他它这那也就都而及或一个们为什么怎么如何从到让把被对上下中" {
		relatedStopRunes[r] = true
	}
}

// relatedTokens 把一段文字切成计数用的词：英文单词（小写）+ 中文相邻两字。
func relatedTokens(text string) []string {
	var tokens []string
	var word []rune
	var han []rune
	flushWord := func() {
		if len(word) >= 2 {
			tokens = append(tokens, string(word))
		}
		word = word[:0]
	}
	flushHan := func() {
		for i := 0; i+1 < len(han); i++ {
			if relatedStopRunes[han[i]] && relatedStopRunes[han[i+1]] {
				continue
			}
			tokens = append(tokens, string(han[i:i+2]))
		}
		han = han[:0]
	}
	for _, r := range strings.ToLower(text) {
		switch {
		case unicode.Is(unicode.Han, r):
			flushWord()
			han = append(han, r)
		case r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(".+#-", r)) && (len(word) > 0 || unicode.IsLetter(r)):
			flushHan()
			word = append(word, r)
		default:
			flushWord()
			flushHan()
		}
	}
	flushWord()
	flushHan()
	return tokens
}

// relatedText 取参与比较的文字：标题两遍、描述、二三级小标题。正文不参与，避免长文被细节稀释。
func relatedText(p template.PostView) string {
	var b strings.Builder
	b.WriteString(p.Title + " " + p.Title + " " + p.Description)
	for _, m := range relatedHeadingRe.FindAllStringSubmatch(string(p.Content), -1) {
		b.WriteString(" ")
		b.WriteString(html.UnescapeString(relatedTagRe.ReplaceAllString(m[1], "")))
	}
	return b.String()
}

// computeRelatedPosts 为每篇可见文章计算推荐阅读，返回 fileName → 推荐列表。
func computeRelatedPosts(posts []template.PostView) map[string][]template.SimplePostView {
	visible := getVisiblePosts(posts)
	n := len(visible)
	result := make(map[string][]template.SimplePostView, n)
	if n < 2 {
		return result
	}

	// 词频与文档频率
	tfs := make([]map[string]int, n)
	df := map[string]int{}
	for i, p := range visible {
		tf := map[string]int{}
		for _, t := range relatedTokens(relatedText(p)) {
			tf[t]++
		}
		tfs[i] = tf
		for t := range tf {
			df[t]++
		}
	}

	// TF-IDF 向量（L2 归一化）
	vecs := make([]map[string]float64, n)
	for i, tf := range tfs {
		v := map[string]float64{}
		var norm float64
		for t, c := range tf {
			if float64(df[t]) >= float64(n)*relatedCommonDF {
				continue
			}
			w := (1 + math.Log(float64(c))) * math.Log(float64(n+1)/(float64(df[t])+0.5))
			v[t] = w
			norm += w * w
		}
		if norm > 0 {
			norm = math.Sqrt(norm)
			for t := range v {
				v[t] /= norm
			}
		}
		vecs[i] = v
	}

	// 分类、标签的篇数（只算可见文章）
	catCount, tagCount := map[string]int{}, map[string]int{}
	for _, p := range visible {
		for _, c := range p.Categories {
			catCount[c.Slug]++
		}
		for _, t := range p.Tags {
			tagCount[t.Slug]++
		}
	}
	smallCategory := func(slug string) bool { return catCount[slug]*5 <= n }
	tagLimit := n / 5
	if tagLimit < 2 {
		tagLimit = 2
	}
	rareTag := func(slug string) bool { return tagCount[slug] <= tagLimit }

	score := func(i, j int) float64 {
		a, b := vecs[i], vecs[j]
		if len(a) > len(b) {
			a, b = b, a
		}
		var s float64
		for t, w := range a {
			s += w * b[t]
		}
		for _, ca := range visible[i].Categories {
			for _, cb := range visible[j].Categories {
				if ca.Slug == cb.Slug && smallCategory(ca.Slug) {
					s += relatedCategoryBoost
				}
			}
		}
		for _, ta := range visible[i].Tags {
			for _, tb := range visible[j].Tags {
				if ta.Slug == tb.Slug && rareTag(ta.Slug) {
					s += relatedTagBoost
				}
			}
		}
		return s
	}

	type cand struct {
		idx   int
		score float64
	}
	for i, p := range visible {
		var cands []cand
		for j := range visible {
			if j == i {
				continue
			}
			if s := score(i, j); s >= relatedMinScore {
				cands = append(cands, cand{j, s})
			}
		}
		sort.SliceStable(cands, func(x, y int) bool {
			if cands[x].score != cands[y].score {
				return cands[x].score > cands[y].score
			}
			return visible[cands[x].idx].CreatedAt.After(visible[cands[y].idx].CreatedAt)
		})
		if len(cands) > relatedMaxPosts {
			cands = cands[:relatedMaxPosts]
		}
		list := make([]template.SimplePostView, 0, len(cands))
		for _, c := range cands {
			q := visible[c.idx]
			list = append(list, template.SimplePostView{
				Title:      q.Title,
				Link:       q.Link,
				FileName:   q.FileName,
				Feature:    q.Feature,
				DateFormat: q.DateFormat,
			})
		}
		result[p.FileName] = list
	}
	return result
}
