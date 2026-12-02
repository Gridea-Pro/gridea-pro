package service

import (
	"context"
	"fmt"
	"gridea-pro/backend/internal/comment"
	"gridea-pro/backend/internal/domain"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// CommentService 评论服务
type CommentService struct {
	repo        domain.CommentRepository
	postRepo    domain.PostRepository
	themeRepo   domain.ThemeRepository
	settingRepo domain.SettingRepository
	appDir      string
	mu          sync.RWMutex
}

// NewCommentService 创建评论服务
func NewCommentService(appDir string, repo domain.CommentRepository, postRepo domain.PostRepository, themeRepo domain.ThemeRepository, settingRepo domain.SettingRepository) *CommentService {
	return &CommentService{
		appDir:      appDir,
		repo:        repo,
		postRepo:    postRepo,
		themeRepo:   themeRepo,
		settingRepo: settingRepo,
	}
}

// getProxyURL 从设置中读取代理 URL，未启用或读取失败返回空字符串
func (s *CommentService) getProxyURL(ctx context.Context) string {
	if s.settingRepo == nil {
		return ""
	}
	setting, err := s.settingRepo.GetSetting(ctx)
	if err != nil || !setting.ProxyEnabled {
		return ""
	}
	return setting.ProxyURL
}

// GetSettings 获取评论设置
func (s *CommentService) GetSettings(ctx context.Context) (*domain.CommentSettings, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.repo.GetSettings(ctx)
}

// SaveSettings 保存评论设置
func (s *CommentService) SaveSettings(ctx context.Context, settings domain.CommentSettings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.repo.SaveSettings(ctx, &settings)
}

// FetchComments 获取管理端评论列表
func (s *CommentService) FetchComments(ctx context.Context, page, pageSize int) (*domain.PaginatedComments, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	settings, err := s.repo.GetSettings(ctx)
	if err != nil {
		return nil, err
	}

	emptyResult := &domain.PaginatedComments{
		Comments: []domain.Comment{},
		Total:    0,
		Page:     page,
		PageSize: pageSize,
	}

	// 未启用或未完整配置时，跳过网络请求
	if !comment.IsConfigured(*settings) {
		return emptyResult, nil
	}

	provider, err := comment.NewProvider(*settings, s.getProxyURL(ctx))
	if err != nil {
		return emptyResult, fmt.Errorf("provider init failed: %w", err)
	}

	comments, count, err := provider.GetAdminComments(ctx, page, pageSize)
	if err != nil {
		return nil, err
	}

	result := &domain.PaginatedComments{
		Comments: comments,
		Total:    count,
		Page:     page,
		PageSize: pageSize,
	}
	if pageSize > 0 {
		result.TotalPages = int((count + int64(pageSize) - 1) / int64(pageSize))
	}

	// 填充文章标题 - 优化 O(1) 查找
	// 读不到文章不影响评论列表返回，仅丢失 ArticleTitle 丰富化；保留 graceful degradation
	posts, _ := s.postRepo.GetAll(ctx)
	postMap := make(map[string]*domain.Post) // Key: URL Path / ID, Value: Post Reference
	if len(posts) > 0 {
		for i := range posts {
			p := &posts[i]
			// 匹配新出的 ID 关联方式
			if p.ID != "" {
				postMap[p.ID] = p
			}
			// 匹配旧版常见路径格式 (向下兼容旧服务云端挂载的 path)
			key1 := fmt.Sprintf("/post/%s/", p.FileName)
			key2 := fmt.Sprintf("/post/%s", p.FileName)
			postMap[key1] = p
			postMap[key2] = p
			// 兼容可能得根路径配置
			key3 := fmt.Sprintf("/%s/", p.FileName)
			key4 := fmt.Sprintf("/%s", p.FileName)
			postMap[key3] = p
			postMap[key4] = p
		}
	}

	ownerEmail := s.getSiteOwnerInfo(ctx).Email
	ownerAvatar := s.ownerAvatarURL()

	for i := range result.Comments {
		// 1. ArticleID 是评论平台上的页面键，回复时原样写回，这里只读不改
		if postData, ok := postMap[result.Comments[i].ArticleID]; ok {
			result.Comments[i].ArticleTitle = postData.Title
		}
		if strings.HasPrefix(result.Comments[i].ArticleID, "/") {
			result.Comments[i].ArticleURL = result.Comments[i].ArticleID
		}

		// 2. 博主本人的评论用基础配置里上传的头像；没上传过就保留评论平台给的头像
		if ownerAvatar != "" && isOwnerEmail(result.Comments[i].Email, ownerEmail) {
			result.Comments[i].Avatar = ownerAvatar
		}
	}

	return result, nil
}

// ReplyComment 回复评论
func (s *CommentService) ReplyComment(ctx context.Context, parentID string, content string, articleID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	settings, err := s.repo.GetSettings(ctx)
	if err != nil {
		return err
	}

	// 未启用或未完整配置时，拒绝操作
	if !comment.IsConfigured(*settings) {
		return fmt.Errorf(domain.ErrCommentNotEnabled)
	}

	provider, err := comment.NewProvider(*settings, s.getProxyURL(ctx))
	if err != nil {
		return err
	}

	// 获取站点信息
	siteInfo := s.getSiteOwnerInfo(ctx)

	// 构造评论对象
	newComment := domain.Comment{
		Content:   content,
		ParentID:  parentID,
		ArticleID: articleID,
		Nickname:  siteInfo.Nickname,
		Email:     siteInfo.Email,
		URL:       siteInfo.URL,
	}

	return provider.PostComment(ctx, &newComment)
}

func (s *CommentService) getSiteOwnerInfo(ctx context.Context) domain.Comment {
	info := domain.Comment{Nickname: "Admin"}

	themeDomain := ""
	if config, err := s.themeRepo.GetConfig(ctx); err == nil {
		if config.SiteAuthor != "" {
			info.Nickname = config.SiteAuthor
		}
		info.Email = config.SiteEmail
		themeDomain = config.Domain
	}

	var setting *domain.Setting
	if s.settingRepo != nil {
		if st, err := s.settingRepo.GetSetting(ctx); err == nil {
			setting = &st
		}
	}
	info.URL = domain.SiteURL(themeDomain, setting)

	return info
}

// ownerAvatarURL 基础配置里上传的博主头像（站点目录 images/avatar.png）在应用内的地址；
// 未上传返回空。地址带文件修改时间，换头像后不会读到旧缓存。
func (s *CommentService) ownerAvatarURL() string {
	p := filepath.Join(s.appDir, "images", "avatar.png")
	fi, err := os.Stat(p)
	if err != nil || fi.IsDir() {
		return ""
	}
	return fmt.Sprintf("/local-file?path=%s&t=%d", url.QueryEscape(p), fi.ModTime().Unix())
}

// isOwnerEmail 评论邮箱是否为站点邮箱（忽略大小写与首尾空白）。
func isOwnerEmail(email, ownerEmail string) bool {
	ownerEmail = strings.TrimSpace(ownerEmail)
	return ownerEmail != "" && strings.EqualFold(strings.TrimSpace(email), ownerEmail)
}

// DeleteComment 删除评论
func (s *CommentService) DeleteComment(ctx context.Context, commentID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	settings, err := s.repo.GetSettings(ctx)
	if err != nil {
		return err
	}

	// 未启用或未完整配置时，拒绝操作
	if !comment.IsConfigured(*settings) {
		return fmt.Errorf(domain.ErrCommentNotEnabled)
	}

	provider, err := comment.NewProvider(*settings, s.getProxyURL(ctx))
	if err != nil {
		return err
	}

	return provider.DeleteComment(ctx, commentID)
}
