package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"gridea-pro/backend/internal/domain"
	"gridea-pro/backend/internal/service"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	gonanoid "github.com/matoous/go-nanoid/v2"
)

// List Posts
func listPostsTool() mcp.Tool {
	return mcp.NewTool("list_posts", mcp.WithDescription("List all posts with metadata (no content). Use get_post for the full content."))
}

func listPostsHandler(s *service.PostService) server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		posts, err := s.LoadPosts(ctx)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Failed to load posts: %v", err)), nil
		}

		simplified := make([]map[string]interface{}, 0, len(posts))
		for _, p := range posts {
			simplified = append(simplified, map[string]interface{}{
				"fileName":     p.FileName,
				"title":        p.Title,
				"date":         p.CreatedAt,
				"updatedAt":    p.UpdatedAt,
				"tags":         p.Tags,
				"categories":   p.Categories,
				"description":  p.Description,
				"published":    p.Published,
				"isTop":        p.IsTop,
				"hideInList":   p.HideInList,
				"featureImage": p.Feature,
			})
		}

		return mcp.NewToolResultText(jsonify(simplified)), nil
	}
}

// Get Post
func getPostTool() mcp.Tool {
	return mcp.NewTool("get_post",
		mcp.WithDescription("Get full content of a post by filename"),
		mcp.WithString("filename", mcp.Description("Filename of the post WITHOUT the .md extension (e.g. 'hello-world', not 'hello-world.md')"), mcp.Required()),
	)
}

func getPostHandler(s *service.PostService) server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		filename, err := request.RequireString("filename")
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("filename is required: %v", err)), nil
		}
		filename = normalizeFileName(filename)

		post, err := s.GetByFileName(ctx, filename)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Post not found: %v", err)), nil
		}

		return mcp.NewToolResultText(jsonify(post)), nil
	}
}

const featureImageDesc = "Cover image: an http(s) URL, a site path returned by upload_image (e.g. /post-images/x.webp), or an absolute path to a local image file (copied into the site, converted to WebP when image optimization is on)"

// Create Post
func createPostTool() mcp.Tool {
	return mcp.NewTool("create_post",
		mcp.WithDescription("Create a new post. Fails if a post with the same filename already exists (use update_post to change it)."),
		mcp.WithString("title", mcp.Description("Post title"), mcp.Required()),
		mcp.WithString("content", mcp.Description("Post markdown content. For images, call upload_image first and use the returned URL."), mcp.Required()),
		mcp.WithString("date", mcp.Description("Publish date (YYYY-MM-DD HH:mm:ss)")),
		mcp.WithString("filename", mcp.Description("Custom filename WITHOUT the .md extension (optional; .md will be appended automatically)")),
		mcp.WithString("tags", mcp.Description("Comma-separated tag names, e.g. 'tag1, tag2, tag3'")),
		mcp.WithString("category", mcp.Description("Category name (one category per post)")),
		mcp.WithString("description", mcp.Description("SEO description shown in search results and link previews (optional, ~80-160 chars)")),
		mcp.WithString("featureImage", mcp.Description(featureImageDesc)),
		mcp.WithBoolean("published", mcp.Description("Whether to publish immediately (default true)")),
		mcp.WithBoolean("isTop", mcp.Description("Pin the post to the top of the home page")),
		mcp.WithBoolean("hideInList", mcp.Description("Hide the post from post lists (still reachable by URL)")),
	)
}

func createPostHandler(s *service.PostService) server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		title, err := request.RequireString("title")
		if err != nil {
			return mcp.NewToolResultError("title is required"), nil
		}
		content, err := request.RequireString("content")
		if err != nil {
			return mcp.NewToolResultError("content is required"), nil
		}

		post := domain.Post{
			Title:       title,
			Content:     content,
			Description: strings.TrimSpace(request.GetString("description", "")),
			Published:   request.GetBool("published", true),
			IsTop:       request.GetBool("isTop", false),
			HideInList:  request.GetBool("hideInList", false),
		}

		if dateStr := request.GetString("date", ""); dateStr != "" {
			parsed, err := parsePostDate(dateStr)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			post.CreatedAt = parsed
		} else {
			post.CreatedAt = time.Now()
		}

		if v := request.GetString("tags", ""); v != "" {
			post.Tags = splitTags(v)
		}
		if v := strings.TrimSpace(request.GetString("category", "")); v != "" {
			post.Categories = []string{v}
		}
		if err := applyFeatureImage(&post, request.GetString("featureImage", "")); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		// 已存在同名文件时，SavePost 会当成更新把原文章整篇覆盖。新建必须先查重：
		// 调用方指定的文件名直接报错；按标题生成的文件名自动加序号。
		post.FileName = normalizeFileName(request.GetString("filename", ""))
		if post.FileName != "" {
			if _, err := s.GetByFileName(ctx, post.FileName); err == nil {
				return mcp.NewToolResultError(fmt.Sprintf("A post with filename '%s' already exists. Use update_post to change it, or choose another filename.", post.FileName)), nil
			}
		} else {
			post.FileName = uniqueFileName(ctx, s, generateSlug(title))
		}

		if err := s.SavePost(ctx, &post); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Failed to create post: %v", err)), nil
		}

		return mcp.NewToolResultText(fmt.Sprintf("Post created successfully: %s (filename: %s)", post.Title, post.FileName)), nil
	}
}

// Update Post
func updatePostTool() mcp.Tool {
	return mcp.NewTool("update_post",
		mcp.WithDescription("Update an existing post. Only the fields you pass are changed."),
		mcp.WithString("filename", mcp.Description("Filename of the post to update, WITHOUT the .md extension"), mcp.Required()),
		mcp.WithString("newFilename", mcp.Description("Rename the post file (changes its URL), WITHOUT the .md extension")),
		mcp.WithString("title", mcp.Description("New title")),
		mcp.WithString("content", mcp.Description("New content")),
		mcp.WithString("date", mcp.Description("New publish date (YYYY-MM-DD HH:mm:ss)")),
		mcp.WithString("tags", mcp.Description("New tags (comma separated, e.g. 'tag1, tag2, tag3'); pass an empty string to remove all tags")),
		mcp.WithString("category", mcp.Description("New category name; pass an empty string to remove the category")),
		mcp.WithString("description", mcp.Description("New SEO description (pass an empty string to clear it)")),
		mcp.WithString("featureImage", mcp.Description(featureImageDesc+"; pass an empty string to remove the cover")),
		mcp.WithBoolean("published", mcp.Description("Update publish status")),
		mcp.WithBoolean("isTop", mcp.Description("Pin or unpin the post")),
		mcp.WithBoolean("hideInList", mcp.Description("Hide or show the post in post lists")),
	)
}

func updatePostHandler(s *service.PostService) server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		filename, err := request.RequireString("filename")
		if err != nil {
			return mcp.NewToolResultError("filename is required"), nil
		}
		filename = normalizeFileName(filename)

		existing, err := s.GetByFileName(ctx, filename)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Post not found: %s", filename)), nil
		}
		post := *existing

		// 按「参数是否出现」判断要不要改：布尔值 false、清空用的空串都是有效输入。
		args := request.GetArguments()
		has := func(key string) bool { _, ok := args[key]; return ok }

		if v := request.GetString("title", ""); v != "" {
			post.Title = v
		}
		if v := request.GetString("content", ""); v != "" {
			post.Content = v
		}
		if v := request.GetString("date", ""); v != "" {
			parsed, err := parsePostDate(v)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			post.CreatedAt = parsed
		}
		if has("published") {
			post.Published = request.GetBool("published", post.Published)
		}
		if has("isTop") {
			post.IsTop = request.GetBool("isTop", post.IsTop)
		}
		if has("hideInList") {
			post.HideInList = request.GetBool("hideInList", post.HideInList)
		}
		if has("description") {
			post.Description = strings.TrimSpace(request.GetString("description", ""))
		}
		if has("tags") {
			post.Tags = splitTags(request.GetString("tags", ""))
		}
		if has("category") {
			post.Categories = nil
			if v := strings.TrimSpace(request.GetString("category", "")); v != "" {
				post.Categories = []string{v}
			}
			// SavePost 优先用已有的分类 ID，不清掉的话新分类会被忽略
			post.CategoryIDs = nil
		}
		if has("featureImage") {
			if err := applyFeatureImage(&post, request.GetString("featureImage", "")); err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
		}
		if v := normalizeFileName(request.GetString("newFilename", "")); v != "" && v != filename {
			if _, err := s.GetByFileName(ctx, v); err == nil {
				return mcp.NewToolResultError(fmt.Sprintf("A post with filename '%s' already exists", v)), nil
			}
			post.FileName = v
			post.DeleteFileName = filename
		}

		if err := s.SavePost(ctx, &post); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Failed to update post: %v", err)), nil
		}

		return mcp.NewToolResultText(fmt.Sprintf("Post updated: %s", post.FileName)), nil
	}
}

func parsePostDate(v string) (time.Time, error) {
	if t, err := time.ParseInLocation(domain.TimeLayout, v, time.Local); err == nil {
		return t, nil
	}
	if t, err := time.ParseInLocation(domain.DateLayout, v, time.Local); err == nil {
		return t, nil
	}
	return time.Time{}, fmt.Errorf("invalid date %q, expected YYYY-MM-DD HH:mm:ss or YYYY-MM-DD", v)
}

func splitTags(v string) []string {
	var tags []string
	for _, t := range strings.Split(v, ",") {
		if t = strings.TrimSpace(t); t != "" {
			tags = append(tags, t)
		}
	}
	return tags
}

// applyFeatureImage 按值的形式设置封面：本地文件交给存储层复制进站点（与界面选图同一条路径，会按设置转 WebP），
// 网址和站点内路径直接引用，空串表示去掉封面。
func applyFeatureImage(post *domain.Post, v string) error {
	v = strings.TrimSpace(v)
	post.FeatureImage = domain.FileInfo{}
	switch {
	case v == "":
		post.FeatureImagePath = ""
		post.Feature = ""
	case strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "https://"):
		post.FeatureImagePath = v
	case filepath.IsAbs(v) && fileExists(v):
		post.FeatureImage = domain.FileInfo{Name: filepath.Base(v), Path: v}
	case strings.HasPrefix(v, "/"):
		post.FeatureImagePath = v
	default:
		return fmt.Errorf("featureImage %q is not a URL, a site path, or an existing absolute file path", v)
	}
	return nil
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.Mode().IsRegular()
}

// uniqueFileName 按标题生成的文件名撞上已有文章时依次加 -2、-3。
func uniqueFileName(ctx context.Context, s *service.PostService, base string) string {
	name := base
	for i := 2; ; i++ {
		if _, err := s.GetByFileName(ctx, name); err != nil {
			return name
		}
		name = fmt.Sprintf("%s-%d", base, i)
	}
}

// Delete Post
func deletePostTool() mcp.Tool {
	return mcp.NewTool("delete_post",
		mcp.WithDescription("Delete a post"),
		mcp.WithString("filename", mcp.Description("Filename of the post to delete, WITHOUT the .md extension"), mcp.Required()),
		mcp.WithBoolean("confirm", mcp.Description("Set to true to confirm deletion")),
	)
}

func deletePostHandler(s *service.PostService) server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		filename, err := request.RequireString("filename")
		if err != nil {
			return mcp.NewToolResultError("filename is required"), nil
		}
		filename = normalizeFileName(filename)

		confirm := request.GetBool("confirm", false)
		if !confirm {
			// Preview before delete
			post, err := s.GetByFileName(ctx, filename)
			if err != nil {
				return mcp.NewToolResultError(fmt.Sprintf("Post not found: %s", filename)), nil
			}
			return mcp.NewToolResultText(fmt.Sprintf("⚠️ CONFIRMATION REQUIRED\nAre you sure you want to delete post '%s'?\nCall delete_post again with confirm=true to proceed.", post.Title)), nil
		}

		if err := s.DeletePost(ctx, filename); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Failed to delete post: %v", err)), nil
		}

		return mcp.NewToolResultText(fmt.Sprintf("Post deleted: %s", filename)), nil
	}
}

// Helper
func jsonify(v interface{}) string {
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b)
}

// normalizeFileName strips any trailing ".md" extension(s) from a filename
// provided by an MCP caller. The post repository always appends ".md" to
// FileName when writing to disk (see post_repo.go:save), so callers must
// pass the bare name (e.g. "hello-world", not "hello-world.md").
//
// Without this normalization, a caller passing "hello-world.md" would
// produce a file "hello-world.md.md" on disk and a cache entry keyed by
// "hello-world.md" — these would silently drift, causing update_post /
// get_post / delete_post with filename="hello-world.md" to either miss
// the cache entry or target the wrong file. See issues #117 and #119.
func normalizeFileName(name string) string {
	for strings.HasSuffix(name, ".md") {
		name = strings.TrimSuffix(name, ".md")
	}
	return name
}

// generateSlug 从标题生成 URL-safe 的文件名
func generateSlug(title string) string {
	// 提取 ASCII 部分用于 slug
	var slug []byte
	prevDash := false
	for _, c := range title {
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' {
			slug = append(slug, byte(c))
			prevDash = false
		} else if c >= 'A' && c <= 'Z' {
			slug = append(slug, byte(c+32)) // toLower
			prevDash = false
		} else if (c == ' ' || c == '-' || c == '_') && !prevDash && len(slug) > 0 {
			slug = append(slug, '-')
			prevDash = true
		}
	}
	// 去掉尾部的 '-'
	result := strings.TrimRight(string(slug), "-")

	// 如果 ASCII 内容太少（如纯中文标题），用时间戳 + 随机 ID
	if len(result) < 3 {
		const alphabet = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
		id, _ := gonanoid.Generate(alphabet, 6)
		result = fmt.Sprintf("post-%s-%s", time.Now().Format("20060102"), id)
	}

	return result
}
