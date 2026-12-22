package domain

// Added Validate() method.

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
)

// Theme 主题结构
type Theme struct {
	Folder       string        `json:"folder"`
	Name         string        `json:"name"`
	Version      string        `json:"version"`
	Description  string        `json:"description,omitempty"`
	Author       string        `json:"author,omitempty"`
	Repository   string        `json:"repository,omitempty"`
	PreviewImage string        `json:"previewImage,omitempty"`
	CustomConfig []interface{} `json:"customConfig,omitempty"`
}

// ThemeConfig 主题配置
type ThemeConfig struct {
	ThemeName        string `json:"themeName"`
	PostPageSize     int    `json:"postPageSize"`
	ArchivesPageSize int    `json:"archivesPageSize"`
	SiteName         string `json:"siteName"`
	SiteAuthor       string `json:"siteAuthor"`
	SiteEmail        string `json:"siteEmail"`
	SiteDescription  string `json:"siteDescription"`
	FooterInfo       string `json:"footerInfo"`
	Domain           string `json:"domain"`
	PostUrlFormat    string `json:"postUrlFormat"`
	TagUrlFormat     string `json:"tagUrlFormat"`
	DateFormat       string `json:"dateFormat"`
	Language         string `json:"language"`
	FeedEnabled      bool   `json:"feedEnabled"`
	FeedFullText     bool   `json:"feedFullText"`
	FeedCount        int    `json:"feedCount"`
	PostPath         string `json:"postPath"`
	TagPath          string `json:"tagPath"`
	TagsPath         string `json:"tagsPath"`
	CategoryPath     string `json:"categoryPath"`
	CategoriesPath   string `json:"categoriesPath"`
	LinkPath         string `json:"linkPath"`
	MemosPath        string `json:"memosPath"`
	// KatexEnabled 控制是否在站点渲染产物里自动注入 KaTeX 公式样式。
	// 关闭后即使文章里有 `$...$` 公式，主题不会被注入 katex.min.css，
	// 公式样式由主题自己负责（或不显示）。默认开。
	//
	// 兼容性：老配置文件没有这个字段，UnmarshalJSON 会把它默认成 true，
	// 升级后不需要用户重新打开开关。
	KatexEnabled bool `json:"katexEnabled"`

	// CustomConfig 当前主题的自定义设置。界面、MCP、渲染引擎都只读写这一份。
	// 存盘时它就是 ThemeCustomConfigs[ThemeName]，以它为准（见 MarshalThemeConfigFile）。
	CustomConfig map[string]interface{} `json:"customConfig,omitempty"`

	// ThemeCustomConfigs 各主题的自定义设置（主题目录名 → 设置），对应配置文件的主题自定义配置区。
	// 只在服务层换主题时使用，不经 JSON 下发给前端，前端始终只看到当前主题的 CustomConfig。
	ThemeCustomConfigs map[string]map[string]interface{} `json:"-"`
}

// UnmarshalJSON 自定义反序列化：对老配置（缺 katexEnabled 字段）默认开 KaTeX。
// 这样从 v1.2.0 之前升级过来的站点不需要手动到主题设置里打开开关。
func (c *ThemeConfig) UnmarshalJSON(data []byte) error {
	type alias ThemeConfig
	if err := json.Unmarshal(data, (*alias)(c)); err != nil {
		return err
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err == nil {
		if _, ok := raw["katexEnabled"]; !ok {
			c.KatexEnabled = true
		}
		// RSS 同理：出厂/老配置缺 feedEnabled 字段时默认生成 feed.xml，
		// 否则 bool 零值 false 会让主题里的 RSS 链接指向不存在的文件（themes#28）。
		// 显式写了 false 的用户不受影响。
		if _, ok := raw["feedEnabled"]; !ok {
			c.FeedEnabled = true
		}
		// 文章 / 标签网址前缀：空串表示「精简」（放在站点根目录），是用户的明确选择；
		// 只有配置里根本没有这一项时才补默认值。后续全链路只认这里得出的值，不得再「空就回退」。
		// 两项从首个版本起就写在默认配置里、界面也会把空值回显成默认，所以空串只可能来自用户选择。
		// 分类前缀（categoryPath）不同：它是后加的，老配置经应用回写后会出现并非用户选择的空串，
		// 因此分类仍按「空就用默认」处理（见 engine.categoryPathOf），不支持精简模式。
		if _, ok := raw["postPath"]; !ok {
			c.PostPath = DefaultPostPath
		}
		if _, ok := raw["tagPath"]; !ok {
			c.TagPath = DefaultTagPath
		}
	}
	// 前缀会被拼进输出目录，含路径分隔符或 .. 会把文件写到站点目录之外，非法值回退默认
	c.PostPath = safeURLPrefix(c.PostPath, DefaultPostPath)
	c.TagPath = safeURLPrefix(c.TagPath, DefaultTagPath)
	return nil
}

// safeURLPrefix 保留空串（精简模式），含路径分隔符或 .. 的非法值回退到 fallback。
func safeURLPrefix(v, fallback string) string {
	if strings.ContainsAny(v, `/\`) || strings.Contains(v, "..") {
		return fallback
	}
	return v
}

// 文章与标签网址前缀的默认值（「默认」模式）。
const (
	DefaultPostPath = "post"
	DefaultTagPath  = "tag"
)

// Validate 校验主题配置
func (c *ThemeConfig) Validate() error {
	if strings.TrimSpace(c.ThemeName) == "" {
		return errors.New("theme name is required")
	}
	return nil
}

// ThemeRepository 定义主题存储接口
type ThemeRepository interface {
	// GetAll 获取已安装主题列表
	GetAll(ctx context.Context) ([]Theme, error)
	// GetConfig 获取当前主题配置
	GetConfig(ctx context.Context) (ThemeConfig, error)
	// SaveConfig 保存主题配置
	SaveConfig(ctx context.Context, config ThemeConfig) error
}
