package repository

import (
	"context"
	"errors"
	"fmt"
	"gridea-pro/backend/internal/domain"
	"gridea-pro/backend/internal/webpconvert"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	securejoin "github.com/cyphar/filepath-securejoin"
	gonanoid "github.com/matoous/go-nanoid/v2"
	"gopkg.in/yaml.v3"
)

type postRepository struct {
	mu           sync.RWMutex
	appDir       string
	cache        []domain.Post
	loaded       bool
	imageOptRepo domain.ImageOptimizeSettingRepository // 可为 nil（如 MCP 场景），nil 时 WebP 转换禁用
}

func NewPostRepository(appDir string, imageOptRepo domain.ImageOptimizeSettingRepository) domain.PostRepository {
	return &postRepository{
		appDir:       appDir,
		cache:        make([]domain.Post, 0),
		loaded:       false,
		imageOptRepo: imageOptRepo,
	}
}

// local struct to handle YAML frontmatter parsing and marshalling
type postYaml struct {
	ID          string   `yaml:"id"`
	Title       string   `yaml:"title"`
	Description string   `yaml:"description,omitempty"` // SEO 描述
	CreatedAt   string   `yaml:"createdAt,omitempty"`
	Date        string   `yaml:"date,omitempty"`    // 兼容老版本
	UpdatedAt   string   `yaml:"updated,omitempty"` // 最后修改时间
	Tags        []string `yaml:"tags"`
	TagIDs      []string `yaml:"tag_ids"`
	Categories  []string `yaml:"categories"`
	CategoryIDs []string `yaml:"category_ids,omitempty"` // 分类 Slug
	Published   bool     `yaml:"published"`
	HideInList  bool     `yaml:"hideInList"`
	Feature     string   `yaml:"feature"`
	IsTop       bool     `yaml:"isTop"`
}

func (r *postRepository) Create(ctx context.Context, post *domain.Post) error {
	return r.save(ctx, post, false)
}

func (r *postRepository) Update(ctx context.Context, post *domain.Post) error {
	return r.save(ctx, post, true)
}

func (r *postRepository) scanPosts() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.loaded {
		return nil
	}

	postsDir := filepath.Join(r.appDir, "posts")
	if _, err := os.Stat(postsDir); os.IsNotExist(err) {
		r.cache = []domain.Post{}
		r.loaded = true
		return nil
	}

	files, err := os.ReadDir(postsDir)
	if err != nil {
		return fmt.Errorf("failed to read posts dir: %w", err)
	}

	var allPosts []domain.Post
	var fileErrs []error
	mdCount := 0
	for _, file := range files {
		if file.IsDir() || !strings.HasSuffix(file.Name(), ".md") {
			continue
		}
		mdCount++
		content, err := os.ReadFile(filepath.Join(postsDir, file.Name()))
		if err != nil {
			log.Printf("[postRepo] read %s failed: %v", file.Name(), err)
			fileErrs = append(fileErrs, fmt.Errorf("read %s: %w", file.Name(), err))
			continue
		}
		post, err := r.parsePost(string(content), file.Name())
		if err != nil {
			log.Printf("[postRepo] parse %s failed: %v", file.Name(), err)
			fileErrs = append(fileErrs, fmt.Errorf("parse %s: %w", file.Name(), err))
			continue
		}
		allPosts = append(allPosts, post)
	}

	// 关键判断（issue #107）：
	// - 磁盘上有 N 个 .md 文件，但**一篇都没成功加载** → 不是"用户没文章"，
	//   而是底层 I/O 全军覆没（权限、文件系统瞬态错误、批量 YAML 损坏等）。
	//   不能把空结果锁进 cache + loaded=true，否则用户永远看不到文章直到下次 invalidate。
	// - 部分失败（mdCount > len(allPosts)）：保留成功的部分，log 错误供排查。
	if mdCount > 0 && len(allPosts) == 0 {
		return fmt.Errorf("posts dir has %d .md files but none could be loaded: %w",
			mdCount, errors.Join(fileErrs...))
	}
	if len(fileErrs) > 0 {
		log.Printf("[postRepo] partial scan: %d/%d .md files failed to load",
			len(fileErrs), mdCount)
	}

	// Sort: 置顶优先，再按 CreatedAt 降序
	sort.Slice(allPosts, func(i, j int) bool {
		if allPosts[i].IsTop != allPosts[j].IsTop {
			return allPosts[i].IsTop
		}
		return allPosts[i].CreatedAt.After(allPosts[j].CreatedAt)
	})

	r.cache = allPosts
	r.loaded = true
	return nil
}

func (r *postRepository) Reload(ctx context.Context) error {
	r.mu.Lock()
	r.loaded = false
	r.cache = nil
	r.mu.Unlock()
	return r.scanPosts()
}

func (r *postRepository) save(ctx context.Context, post *domain.Post, isUpdate bool) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}

	// 入口归一：保证写盘/缓存键用的 FileName 是裸名（消除 .md 双扩展 / 缓存失同步）
	post.FileName = normalizeFileName(post.FileName)
	source := normalizeFileName(post.DeleteFileName)
	if post.DeleteFileName != "" && source == "" {
		return errors.New("invalid rename source")
	}
	post.DeleteFileName = source

	// Ensure cache is loaded before modifying it (to avoid partial state if saving without listing first)
	// Although we are locking, consistency suggests we should have loaded state.
	// But simply appending to cache if not loaded might be risky if we later load/overwrite.
	// So let's ensure loaded.
	if err := r.scanPosts(); err != nil {
		return err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	postsDir := filepath.Join(r.appDir, "posts")
	postImageDir := filepath.Join(r.appDir, "post-images")
	_ = os.MkdirAll(postsDir, 0755)
	_ = os.MkdirAll(postImageDir, 0755)

	if err := post.Validate(); err != nil {
		return err
	}

	postPath := filepath.Join(postsDir, post.FileName+".md")
	renaming := isUpdate && source != "" && source != post.FileName
	var oldPath string
	if renaming {
		oldPath = filepath.Join(postsDir, source+".md")
		// 缓存里的文章可能已被另一端替换，不能仅凭旧文件名移除磁盘上的文章。
		raw, err := os.ReadFile(oldPath)
		if err != nil {
			return fmt.Errorf("read original post: %w", err)
		}
		original, err := r.parsePost(string(raw), source+".md")
		if err != nil {
			return err
		}
		if original.ID != "" && post.ID != original.ID {
			return errors.New("original post has changed")
		}
	}
	if !isUpdate || renaming {
		if _, err := os.Lstat(postPath); err == nil {
			return fmt.Errorf("post file already exists: %s", post.FileName)
		} else if !os.IsNotExist(err) {
			return err
		}
	}

	// 强制补充唯一 ID
	if post.ID == "" {
		const alphabet = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
		id, _ := gonanoid.Generate(alphabet, 6)
		post.ID = id
	}

	committed := false
	feature := post.FeatureImagePath

	// Handle Image Copy
	if post.FeatureImage.Path != "" && isImageExt(post.FeatureImage.Path) && pathInsideDir(post.FeatureImage.Path, postImageDir) {
		// 已入库的封面可能被多篇文章共用，改网址或再次保存都无需移动源文件。
		rel, err := filepath.Rel(cleanAbsPath(postImageDir), cleanAbsPath(post.FeatureImage.Path))
		if err != nil {
			return err
		}
		feature = "/post-images/" + filepath.ToSlash(rel)
	} else if post.FeatureImage.Name != "" && post.FeatureImage.Path != "" && isImageExt(post.FeatureImage.Path) {
		srcPath := post.FeatureImage.Path
		ext := filepath.Ext(post.FeatureImage.Name)

		// 如果启用了 WebP 转换且格式支持，先转换
		if webpEnabled, webpQuality := GetWebpSetting(r.imageOptRepo, ctx); webpEnabled && webpconvert.NeedsConversion(srcPath) {
			if tmpPath, err := webpconvert.ConvertToWebP(srcPath, webpQuality); err == nil && tmpPath != "" {
				srcPath = tmpPath
				ext = ".webp"
				defer os.Remove(tmpPath) // 清理临时文件
			}
		}

		newPath := filepath.Join(postImageDir, post.FileName+ext)
		if renaming {
			// 新封面与文章一起改名时，不覆盖目标位置已有的资源。
			data, err := os.ReadFile(srcPath)
			if err != nil {
				return err
			}
			if err := writeFileAtomic(newPath, data, 0644, os.Link); err != nil {
				return fmt.Errorf("save cover: %w", err)
			}
			defer func() {
				if !committed {
					_ = os.Remove(newPath)
				}
			}()
		} else if err := CopyFile(srcPath, newPath); err != nil {
			return fmt.Errorf("save cover: %w", err)
		}
		feature = "/post-images/" + post.FileName + ext
	}
	if feature == "" && post.Feature != "" {
		feature = post.Feature
	}

	post.Feature = feature

	// Prepare YAML
	// Update 时自动设置 UpdatedAt；保留原始 CreatedAt（Create 时两者相同）
	updatedAt := post.CreatedAt
	if isUpdate {
		updatedAt = time.Now()
	}

	meta := postYaml{
		ID:          post.ID,
		Title:       post.Title,
		Description: post.Description,
		CreatedAt:   post.CreatedAt.Format(domain.TimeLayout),
		UpdatedAt:   updatedAt.Format(domain.TimeLayout),
		Tags:        post.Tags,
		TagIDs:      post.TagIDs,
		Categories:  post.Categories,
		CategoryIDs: post.CategoryIDs,
		Published:   post.Published,
		HideInList:  post.HideInList,
		Feature:     post.Feature,
		IsTop:       post.IsTop,
	}

	yamlBytes, err := yaml.Marshal(&meta)
	if err != nil {
		return fmt.Errorf("failed to marshal post yaml: %w", err)
	}

	mdContent := fmt.Sprintf("---\n%s---\n\n%s", string(yamlBytes), post.Content)

	if renaming {
		if err := writeFileAtomic(postPath, []byte(mdContent), 0644, os.Link); err != nil {
			return fmt.Errorf("create renamed post: %w", err)
		}
		DefaultWriteGate.MarkSelfWrite(oldPath)
		if err := os.Remove(oldPath); err != nil {
			if rollback := os.Remove(postPath); rollback != nil {
				committed = true
				r.loaded = false
				return errors.Join(err, fmt.Errorf("rollback renamed post: %w", rollback))
			}
			return fmt.Errorf("remove original post: %w", err)
		}
	} else if err := WriteFileAtomic(postPath, []byte(mdContent), 0644); err != nil {
		return fmt.Errorf("failed to write post file: %w", err)
	}
	committed = true
	// 改名指令只对本次写入有效，不能随缓存返回给下一次编辑。
	post.DeleteFileName = ""
	post.UpdatedAt = updatedAt
	newCache := make([]domain.Post, 0, len(r.cache)+1)
	for _, p := range r.cache {
		if p.FileName != post.FileName && (!renaming || p.FileName != source) {
			newCache = append(newCache, p)
		}
	}
	newCache = append(newCache, *post)

	// Sort: 置顶优先，再按 CreatedAt 降序
	sort.Slice(newCache, func(i, j int) bool {
		if newCache[i].IsTop != newCache[j].IsTop {
			return newCache[i].IsTop
		}
		return newCache[i].CreatedAt.After(newCache[j].CreatedAt)
	})

	r.cache = newCache
	r.saveCacheJSON() // Side effect

	return nil
}

func (r *postRepository) Delete(ctx context.Context, fileName string) error {
	fileName = normalizeFileName(fileName)
	if !domain.IsSafeFileName(fileName) {
		return fmt.Errorf("invalid filename: %s", fileName)
	}
	if err := r.scanPosts(); err != nil {
		return err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	postsDir := filepath.Join(r.appDir, "posts")
	postPath := filepath.Join(postsDir, fileName+".md")

	// Read file logic to cleanup images (preserved)
	content, err := os.ReadFile(postPath)
	if err == nil {
		post, _ := r.parsePost(string(content), fileName+".md")
		if post.Feature != "" && !strings.HasPrefix(post.Feature, "http") {
			if featurePath := r.resolveInsideSite(post.Feature); featurePath != "" {
				_ = os.Remove(featurePath)
			}
		}
		re := regexp.MustCompile(`!\[.*?\]\((.+?)\)`)
		matches := re.FindAllStringSubmatch(post.Content, -1)
		for _, match := range matches {
			if len(match) > 1 {
				imgPath := match[1]
				if !strings.HasPrefix(imgPath, "http") {
					if fullPath := r.resolveInsideSite(imgPath); fullPath != "" {
						_ = os.Remove(fullPath)
					}
				}
			}
		}
	}

	// 标记为 self-write 后再 Remove：前端 DeletePostFromFrontend 已经显式 emit
	// app-site-reload，watcher 不需要对这次 REMOVE 事件重复触发渲染。
	DefaultWriteGate.MarkSelfWrite(postPath)
	if err := os.Remove(postPath); err != nil {
		if !os.IsNotExist(err) {
			return err
		}
		// 文件不在磁盘（已被删/路径不符）——归一后这通常是幂等删除，记一条以防隐性不一致。
		log.Printf("[postRepo] delete: file already absent on disk: %s", postPath)
	}

	// Update Cache
	newCache := make([]domain.Post, 0, len(r.cache))
	for _, p := range r.cache {
		if p.FileName != fileName {
			newCache = append(newCache, p)
		}
	}
	r.cache = newCache
	r.saveCacheJSON()

	return nil
}

// isImageExt 校验特色图源文件是否为受支持的图片扩展名。特色图来自前端文件选择器，
// 加白名单避免被诱导把任意本地文件（如密钥、配置）复制进公开的 post-images 目录后随站点发布泄露。
func isImageExt(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".svg", ".avif", ".tif", ".tiff", ".ico":
		return true
	}
	return false
}

// resolveInsideSite 把站点相对的媒体路径（post.Feature / 正文 ![](...)）安全解析为绝对路径，
// 保证结果落在站点目录内。若路径含 ../ 穿越到站点目录之外（这些路径来自文章 frontmatter/正文，
// 可由前端或 MCP 完全控制），返回空串——避免删除文章时被诱导 os.Remove 站点外的任意本地文件。
func (r *postRepository) resolveInsideSite(rel string) string {
	rel = strings.TrimPrefix(rel, "/")
	if rel == "" {
		return ""
	}
	// SecureJoin 会把 ../ 夹在根内解析，绝不逃逸 r.appDir。
	joined, err := securejoin.SecureJoin(r.appDir, rel)
	if err != nil {
		return ""
	}
	return joined
}

func (r *postRepository) GetByFileName(ctx context.Context, fileName string) (*domain.Post, error) {
	fileName = normalizeFileName(fileName)
	if err := r.scanPosts(); err != nil {
		return nil, err
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, p := range r.cache {
		if p.FileName == fileName {
			return &p, nil
		}
	}

	return nil, fmt.Errorf("post not found: %s", fileName)
}

// List 按分页返回文章。用于真实的分页展示场景（如 MCP 列表接口）。
// 注意：若调用方需要「全部文章」，请使用 GetAll —— 不要用 List(ctx, 1, 大数字) 的惯用法，
// 这种写法有静默丢弃数据的风险。
func (r *postRepository) List(ctx context.Context, page, size int) ([]domain.Post, int64, error) {
	if err := r.scanPosts(); err != nil {
		return nil, 0, err
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	total := int64(len(r.cache))
	start := (page - 1) * size
	if start < 0 {
		start = 0
	}
	if start >= len(r.cache) {
		return []domain.Post{}, total, nil
	}
	end := start + size
	if end > len(r.cache) {
		end = len(r.cache)
	}

	// Return copy to prevent external mutation affecting cache
	result := make([]domain.Post, end-start)
	copy(result, r.cache[start:end])

	return result, total, nil
}

// GetAll 返回所有文章的副本（按 IsTop desc、CreatedAt desc 排序，与 List 一致）。
// 供渲染、级联修改、数据迁移等需要全量遍历的场景使用。
func (r *postRepository) GetAll(ctx context.Context) ([]domain.Post, error) {
	if err := r.scanPosts(); err != nil {
		return nil, err
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return slices.Clone(r.cache), nil
}

// RewritePostTags 见接口注释：全程持 r.mu 对 live cache 逐篇改标签并落盘，
// 与 save()（同样持 r.mu）互斥，杜绝级联覆盖用户刚保存正文的丢编辑窗口。
func (r *postRepository) RewritePostTags(ctx context.Context, mutate func(p *domain.Post) bool) error {
	if err := r.scanPosts(); err != nil {
		return err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	postsDir := filepath.Join(r.appDir, "posts")
	for i := range r.cache {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		// 传副本给 mutate，避免其在返回 false 时留下半改状态污染缓存。
		p := r.cache[i]
		if !mutate(&p) {
			continue
		}

		// 仅重写标签字段，正文与其余 frontmatter 取自当前缓存（即最新已提交内容），
		// 不 bump UpdatedAt——级联是系统操作，不应改动文章的"最后修改时间"（影响 RSS 排序等）。
		meta := postYaml{
			ID:          p.ID,
			Title:       p.Title,
			Description: p.Description,
			CreatedAt:   p.CreatedAt.Format(domain.TimeLayout),
			UpdatedAt:   p.UpdatedAt.Format(domain.TimeLayout),
			Tags:        p.Tags,
			TagIDs:      p.TagIDs,
			Categories:  p.Categories,
			CategoryIDs: p.CategoryIDs,
			Published:   p.Published,
			HideInList:  p.HideInList,
			Feature:     p.Feature,
			IsTop:       p.IsTop,
		}
		yamlBytes, err := yaml.Marshal(&meta)
		if err != nil {
			return fmt.Errorf("marshal post yaml (cascade): %w", err)
		}
		mdContent := fmt.Sprintf("---\n%s---\n\n%s", string(yamlBytes), p.Content)
		postPath := filepath.Join(postsDir, p.FileName+".md")
		// 标记 self-write：级联落盘不应触发 watcher 再渲染（调用方负责统一 reload）。
		DefaultWriteGate.MarkSelfWrite(postPath)
		if err := WriteFileAtomic(postPath, []byte(mdContent), 0644); err != nil {
			return fmt.Errorf("write post file (cascade): %w", err)
		}
		r.cache[i] = p
	}

	r.saveCacheJSON()
	return nil
}

func (r *postRepository) saveCacheJSON() {
	dbPath := filepath.Join(r.appDir, "config", "posts.json")
	db := map[string]interface{}{"posts": r.cache}
	_ = SaveJSONFileIdempotent(dbPath, db)
}

// normalizeFileName 去掉文件名末尾的 .md（含历史遗留的多重 .md）。
// repo 内部不变量：FileName 始终为裸名——save 写盘时补 .md、parsePost 读盘时去 .md，
// 二者约定一致。所有外部入口（save / Delete / GetByFileName）先归一，避免调用方
// 传 "x.md" 造成 "x.md.md" 落盘或缓存键失同步。
func normalizeFileName(name string) string {
	for strings.HasSuffix(name, ".md") {
		name = strings.TrimSuffix(name, ".md")
	}
	return name
}

func (r *postRepository) parsePost(content string, filename string) (domain.Post, error) {

	// Use regex to extract frontmatter and content.
	// (?s) allows . to match newlines
	// ^\s* allows leading whitespace
	// ---\s* matches start separator
	// \n(.+?)\n matches YAML content non-greedily
	// \s*---\s* matches end separator
	// (.*)$ matches optional body
	re := regexp.MustCompile(`(?s)^\s*---\s*\n(.+?)\n\s*---\s*(?:$|\n(.*))`)
	matches := re.FindStringSubmatch(content)

	var yamlPart, bodyPart string

	if len(matches) >= 2 {
		yamlPart = matches[1]
		if len(matches) > 2 {
			bodyPart = matches[2]
		}
	} else {
		// Fallback for files that might not strictly match regex
		parts := strings.SplitN(content, "---", 3)
		if len(parts) < 3 {
			// Handle case where split fails (e.g. valid file but regex mismatch?)
			// Or completely invalid.
			return domain.Post{}, fmt.Errorf("invalid post format: %s", filename)
		}
		yamlPart = parts[1]
		bodyPart = parts[2]
	}

	var meta postYaml
	if err := yaml.Unmarshal([]byte(yamlPart), &meta); err != nil {
		return domain.Post{}, fmt.Errorf("failed to parse yaml in %s: %w", filename, err)
	}

	postContent := strings.TrimSpace(bodyPart)
	abstract := r.extractAbstract(postContent)

	// 解析 CreatedAt (优先取 CreatedAt，若无则取老的 Date)
	primaryDateStr := meta.CreatedAt
	if primaryDateStr == "" {
		primaryDateStr = meta.Date
	}
	// YAML 中存储的是不带时区的本地时间字符串，必须用 ParseInLocation 按本地时区解析
	parsedDate, err := time.ParseInLocation(domain.TimeLayout, primaryDateStr, time.Local)
	if err != nil {
		parsedDate = time.Now()
	}

	// 解析 UpdatedAt；若 “updated” 字段缺失则降级为 CreatedAt
	updatedAt, err := time.ParseInLocation(domain.TimeLayout, meta.UpdatedAt, time.Local)
	if err != nil || updatedAt.IsZero() {
		updatedAt = parsedDate
	}

	// Update Post struct
	post := domain.Post{
		ID:          meta.ID,
		Title:       meta.Title,
		Description: strings.TrimSpace(meta.Description),
		CreatedAt:   parsedDate,
		UpdatedAt:   updatedAt,
		Tags:        meta.Tags,
		TagIDs:      meta.TagIDs,
		Categories:  meta.Categories,
		CategoryIDs: meta.CategoryIDs,
		Published:   meta.Published,
		HideInList:  meta.HideInList,
		Feature:     meta.Feature,
		IsTop:       meta.IsTop,
		Content:     postContent,
		Abstract:    abstract,
		FileName:    normalizeFileName(filename),
	}

	return post, nil
}

func (r *postRepository) extractAbstract(content string) string {
	re := regexp.MustCompile(`(?i)\n\s*<!--\s*more\s*-->\s*\n`)
	loc := re.FindStringIndex(content)
	if loc != nil {
		return strings.TrimSpace(content[:loc[0]])
	}
	return ""
}
