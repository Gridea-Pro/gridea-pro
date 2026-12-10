package engine

import "gridea-pro/backend/internal/domain"

const (
	// Directories
	DirOutput     = "output"
	DirThemes     = "themes"
	DirAssets     = "assets"
	DirImages     = "images"
	DirMedia      = "media"
	DirPostImages = "post-images"
	DirStatic     = "static" // 用户自定义静态文件，原样发布到站点根目录
	DirStyles     = "styles"
	DirTemplates  = "templates"

	// Files
	FileMainCSS       = "main.css"
	FileMainLess      = "main.less"
	FileIndexHTML     = "index.html"
	FileStyleOverride = "style-override.js"
	FileMainBundleCSS = "main.min.css"

	// Defaults
	DefaultTheme          = "simple"
	DefaultPostPath       = domain.DefaultPostPath
	DefaultTagPath        = domain.DefaultTagPath
	DefaultTagsPath       = "tags"
	DefaultArchivesPath   = "archives"
	DefaultCategoryPath   = "category"
	DefaultCategoriesPath = "categories"
	DefaultMemosPath      = "memos"
	DefaultLinksPath      = "links"
)
