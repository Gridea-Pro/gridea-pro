//go:build !bindings

package boot

import (
	"embed"
	"gridea-pro/backend/internal/service"
	"log"
)

// preInitSite 在构造仓库前把站点脚手架落盘（幂等）。
func preInitSite(assets embed.FS, appDir string) {
	if err := service.NewScaffoldService(assets).InitSite(appDir); err != nil {
		log.Printf("Warning: Pre-init scaffold failed: %v", err)
	}
}
