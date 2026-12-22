package service

import (
	"context"
	"gridea-pro/backend/internal/domain"
	"sync"
)

type PostService struct {
	repo            domain.PostRepository
	tagRepo         domain.TagRepository
	tagService      *TagService
	categoryService *CategoryService
	mediaRepo       domain.MediaRepository
	mu              sync.RWMutex
}

func NewPostService(repo domain.PostRepository, tagRepo domain.TagRepository, tagService *TagService, categoryService *CategoryService, mediaRepo domain.MediaRepository) *PostService {
	return &PostService{
		repo:            repo,
		tagRepo:         tagRepo,
		tagService:      tagService,
		categoryService: categoryService,
		mediaRepo:       mediaRepo,
	}
}

// LoadPosts Pure read operation.
func (s *PostService) LoadPosts(ctx context.Context) ([]domain.Post, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.repo.GetAll(ctx)
}

func (s *PostService) LoadTags(ctx context.Context) ([]domain.Tag, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	posts, err := s.repo.GetAll(ctx)
	if err != nil {
		return nil, err
	}

	tags, err := s.tagRepo.List(ctx)
	if err != nil {
		return nil, err
	}

	// Calculate 'Used' status in memory
	tagUsage := make(map[string]bool)
	for _, p := range posts {
		for _, tagID := range p.TagIDs { // Updated field access
			tagUsage[tagID] = true
		}
	}

	for i := range tags {
		if tagUsage[tags[i].ID] {
			tags[i].Used = true
		} else {
			tags[i].Used = false
		}
	}

	return tags, nil
}

func (s *PostService) SavePost(ctx context.Context, post *domain.Post) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// 1. Resolve TagIDs from Tags (Names)
	var ids []string
	for _, tagName := range post.Tags {
		tag, err := s.tagService.GetOrCreateTag(ctx, tagName)
		if err == nil {
			ids = append(ids, tag.ID)
		}
	}
	post.TagIDs = ids

	// 2. Ensure Categories Exist & Resolve CategoryIDs (UUID)
	var catIDs []string
	for _, catName := range post.Categories {
		cat, err := s.categoryService.GetOrCreateCategory(ctx, catName)
		if err != nil {
			return err
		}
		catIDs = append(catIDs, cat.ID) // 存储不可变 UUID
	}
	// 若前端已直接传入 CategoryIDs（UUID），优先使用；否则用上面解析的结果
	if len(post.CategoryIDs) == 0 {
		post.CategoryIDs = catIDs
	}

	// 改名仍是同一篇文章，整篇删除会同时清理封面和正文引用的图片。
	if post.DeleteFileName != "" {
		return s.repo.Update(ctx, post)
	}

	_, err := s.repo.GetByFileName(ctx, post.FileName)
	if err == nil {
		return s.repo.Update(ctx, post)
	}

	return s.repo.Create(ctx, post)
}

func (s *PostService) DeletePost(ctx context.Context, fileName string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.repo.Delete(ctx, fileName)
}

func (s *PostService) UploadImages(ctx context.Context, files []domain.UploadedFile) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mediaRepo.SaveImages(ctx, files)
}

// SaveImageBytes 保存内存图片字节（粘贴 / 拖拽），返回相对路径
func (s *PostService) SaveImageBytes(ctx context.Context, name string, data []byte) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mediaRepo.SaveImageBytes(ctx, name, data)
}

func (s *PostService) GetByFileName(ctx context.Context, fileName string) (*domain.Post, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.repo.GetByFileName(ctx, fileName)
}
