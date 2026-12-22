package facade

import (
	"errors"
	"sync/atomic"

	"gridea-pro/backend/internal/domain"
)

type SeoSettingFacade struct {
	// repo 用原子读写保存：切站（UpdateAppDir）会热替换它，
	// 而 Wails 可能并发调用本 facade 的方法，原子读写避免 data race。
	repo atomic.Value // 存 domain.SeoSettingRepository
}

func NewSeoSettingFacade(repo domain.SeoSettingRepository) *SeoSettingFacade {
	f := &SeoSettingFacade{}
	f.repo.Store(repo)
	return f
}

func (f *SeoSettingFacade) repository() domain.SeoSettingRepository {
	return f.repo.Load().(domain.SeoSettingRepository)
}

// 每次请求只取得一次仓库快照，切站后迟到的请求不能读写新站点。
func (f *SeoSettingFacade) forSite(site string) (domain.SeoSettingRepository, error) {
	repo := f.repository()
	if site == "" || site != repo.SiteDir() {
		return nil, errors.New("search settings site changed")
	}
	return repo, nil
}

func (f *SeoSettingFacade) GetSeoSetting(site string) (domain.SeoSetting, error) {
	repo, err := f.forSite(site)
	if err != nil {
		return domain.SeoSetting{}, err
	}
	return repo.GetSeoSetting(ctx())
}

func (f *SeoSettingFacade) SaveSeoSettingFromFrontend(site string, original, patch map[string]any) (domain.SeoSetting, error) {
	repo, err := f.forSite(site)
	if err != nil {
		return domain.SeoSetting{}, err
	}
	return repo.PatchSeoSetting(ctx(), original, patch)
}
