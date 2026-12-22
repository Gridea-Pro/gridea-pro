package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"gridea-pro/backend/internal/domain"
	"gridea-pro/backend/internal/service"
	"path/filepath"
	"sort"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// --- Images ---

func uploadImageTool() mcp.Tool {
	return mcp.NewTool("upload_image",
		mcp.WithDescription("Add a local image file to the blog and return the URL to use in post markdown (![alt](url)) or as featureImage. Follows the app's image settings: uploads to the image host when it is enabled, otherwise copies into the site (converted to WebP when image optimization is on)."),
		mcp.WithString("path", mcp.Description("Absolute path to a local image file"), mcp.Required()),
	)
}

func uploadImageHandler(posts *service.PostService, hosting *service.ImageHostingService) server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		path, err := request.RequireString("path")
		if err != nil {
			return mcp.NewToolResultError("path is required"), nil
		}
		if !filepath.IsAbs(path) || !fileExists(path) {
			return mcp.NewToolResultError(fmt.Sprintf("%q is not an existing absolute file path", path)), nil
		}
		// 与编辑器插图同一规则：开了图床就传图床，否则存进站点。
		if hosting.Enabled() {
			file, err := hosting.Upload(path)
			if err != nil {
				return mcp.NewToolResultError(fmt.Sprintf("Upload to image host failed: %v", err)), nil
			}
			return mcp.NewToolResultText(file.URL), nil
		}
		paths, err := posts.UploadImages(ctx, []domain.UploadedFile{{Name: filepath.Base(path), Path: path}})
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Failed to save image: %v", err)), nil
		}
		if len(paths) == 0 || paths[0] == "" {
			return mcp.NewToolResultError("Failed to save image"), nil
		}
		return mcp.NewToolResultText(paths[0]), nil
	}
}

// --- Theme custom settings ---

func updateThemeCustomConfigTool() mcp.Tool {
	return mcp.NewTool("update_theme_custom_config",
		mcp.WithDescription("Update the current theme's own settings (the theme's \"Custom Config\" page). Pass only the keys to change; other keys keep their values. Valid keys are the 'name' fields in the theme's customConfig schema from list_themes; read get_theme_config.customConfig first. Arrays replace the whole list, including each row. Send every row and preserve its fields. Article pickers store URLs, not titles or IDs."),
		mcp.WithBoolean("confirmArrayShrink", mcp.Description("Set true only when the user intends to shorten or clear a list.")),
		mcp.WithString("configJson", mcp.Description("JSON object of keys to change, e.g. {\"showToc\": false}"), mcp.Required()),
	)
}

func updateThemeCustomConfigHandler(s *service.ThemeService) server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		raw, err := request.RequireString("configJson")
		if err != nil {
			return mcp.NewToolResultError("configJson is required"), nil
		}
		var patch map[string]interface{}
		if err := json.Unmarshal([]byte(raw), &patch); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Invalid configJson: %v", err)), nil
		}

		current, err := s.LoadThemeConfig(ctx)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Failed to load theme config: %v", err)), nil
		}
		if len(patch) == 0 {
			return mcp.NewToolResultError("configJson must be a non-empty JSON object"), nil
		}
		themes, err := s.LoadThemes(ctx)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Failed to load theme schema: %v", err)), nil
		}
		confirm, _ := request.GetArguments()["confirmArrayShrink"].(bool)
		if err := validateThemePatch(themes, current, patch, confirm); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		merged := make(map[string]interface{}, len(current.CustomConfig)+len(patch))
		for k, v := range current.CustomConfig {
			merged[k] = v
		}
		for k, v := range patch {
			merged[k] = v
		}
		if err := s.SaveThemeCustomConfig(ctx, current.ThemeName, merged); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Failed to save theme settings: %v", err)), nil
		}
		return mcp.NewToolResultText(fmt.Sprintf("Theme '%s' settings updated: %s", current.ThemeName, strings.Join(sortedKeys(patch), ", "))), nil
	}
}

// --- Other settings pages ---

// settingsSection 对应应用里的一个设置页。读出时密钥类字段显示为 maskedValue，写回时原样传回 maskedValue 表示不改。
type settingsSection struct {
	desc string
	load func(ctx context.Context) (interface{}, error)
	// save 把合并后的 JSON 解析成该页的结构再保存，未知字段会被丢弃
	save func(ctx context.Context, data []byte) error
}

const maskedValue = "***"

func settingsSections(svc *Services) map[string]settingsSection {
	return map[string]settingsSection{
		"seo": {
			desc: "SEO: home title, meta description, Open Graph, JSON-LD, search console verification codes, analytics, sitemap/robots, custom head/body code. Includes GEO fields for compatibility; use geo for llms.txt and Agent search",
			load: func(ctx context.Context) (interface{}, error) { return svc.SeoSetting.GetSeoSetting(ctx) },
			save: func(ctx context.Context, data []byte) error {
				var v domain.SeoSetting
				if err := json.Unmarshal(data, &v); err != nil {
					return err
				}
				return svc.SeoSetting.SaveSeoSetting(ctx, v)
			},
		},
		"geo": {
			desc: "GEO: llmsTxtEnabled, llmsTxtExtra, llmsTxtOptionalCategories, agentSearchEnabled, agentSearchUrl. Use a full public HTTPS endpoint with a path and no credentials, query or fragment. Empty uses the site /.well-known/search. The generator adds ?q={query}. The service must already be deployed.",
			load: func(ctx context.Context) (interface{}, error) {
				v, err := svc.SeoSetting.GetSeoSetting(ctx)
				if err != nil {
					return nil, err
				}
				return map[string]any{
					"llmsTxtEnabled": v.LlmsTxtEnabled, "llmsTxtExtra": v.LlmsTxtExtra,
					"llmsTxtOptionalCategories": v.LlmsTxtOptionalCategories,
					"agentSearchEnabled":        v.AgentSearchEnabled, "agentSearchUrl": v.AgentSearchURL,
				}, nil
			},
			save: func(ctx context.Context, data []byte) error {
				// GEO 只提供五个字段，回填到现有站点设置，保留 SEO 与自定义代码。
				v, err := svc.SeoSetting.GetSeoSetting(ctx)
				if err != nil {
					return err
				}
				if err := json.Unmarshal(data, &v); err != nil {
					return err
				}
				return svc.SeoSetting.SaveSeoSetting(ctx, v)
			},
		},
		"cdn": {
			desc: "CDN for site media (GitHub + jsDelivr)",
			load: func(ctx context.Context) (interface{}, error) { return svc.CdnSetting.GetCdnSetting(ctx) },
			save: func(ctx context.Context, data []byte) error {
				var v domain.CdnSetting
				if err := json.Unmarshal(data, &v); err != nil {
					return err
				}
				return svc.CdnSetting.SaveCdnSetting(ctx, v)
			},
		},
		"pwa": {
			desc: "PWA: installable app name, colors, orientation",
			load: func(ctx context.Context) (interface{}, error) { return svc.PwaSetting.GetPwaSetting(ctx) },
			save: func(ctx context.Context, data []byte) error {
				var v domain.PwaSetting
				if err := json.Unmarshal(data, &v); err != nil {
					return err
				}
				return svc.PwaSetting.SavePwaSetting(ctx, v)
			},
		},
		"image_optimize": {
			desc: "Image optimization: convert uploaded images to WebP",
			load: func(ctx context.Context) (interface{}, error) {
				return svc.ImageOptimizeSetting.GetImageOptimizeSetting(ctx)
			},
			save: func(ctx context.Context, data []byte) error {
				var v domain.ImageOptimizeSetting
				if err := json.Unmarshal(data, &v); err != nil {
					return err
				}
				return svc.ImageOptimizeSetting.SaveImageOptimizeSetting(ctx, v)
			},
		},
		"image_hosting": {
			desc: "Image hosting (S.EE): when enabled, upload_image uploads to it",
			load: func(ctx context.Context) (interface{}, error) { return svc.ImageHosting.GetSetting() },
			save: func(ctx context.Context, data []byte) error {
				var v domain.ImageHostingSetting
				if err := json.Unmarshal(data, &v); err != nil {
					return err
				}
				return svc.ImageHosting.SaveSetting(&v)
			},
		},
		"comment": {
			desc: "Comment system: enable, platform (Gitalk, Giscus, Disqus, Valine, Waline, Twikoo, Cusdis) and per-platform configs",
			load: func(ctx context.Context) (interface{}, error) { return svc.Comment.GetSettings(ctx) },
			save: func(ctx context.Context, data []byte) error {
				var v domain.CommentSettings
				if err := json.Unmarshal(data, &v); err != nil {
					return err
				}
				return svc.Comment.SaveSettings(ctx, v)
			},
		},
	}
}

func sectionNames(sections map[string]settingsSection) []string {
	names := make([]string, 0, len(sections))
	for k := range sections {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

func sectionsHelp(sections map[string]settingsSection) string {
	var b strings.Builder
	for _, name := range sectionNames(sections) {
		fmt.Fprintf(&b, "\n- %s: %s", name, sections[name].desc)
	}
	return b.String()
}

func getSettingsSectionTool(sections map[string]settingsSection) mcp.Tool {
	return mcp.NewTool("get_settings_section",
		mcp.WithDescription("Read one of the app's other settings pages. Secrets (tokens, passwords, keys) are shown as ***. Sections:"+sectionsHelp(sections)),
		mcp.WithString("section", mcp.Description("Section name"), mcp.Required(), mcp.Enum(sectionNames(sections)...)),
	)
}

func getSettingsSectionHandler(sections map[string]settingsSection) server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		sec, name, errResult := pickSection(sections, request)
		if errResult != nil {
			return errResult, nil
		}
		current, err := sectionAsMap(ctx, sec)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Failed to load %s settings: %v", name, err)), nil
		}
		maskSecrets(current)
		return mcp.NewToolResultText(jsonify(current)), nil
	}
}

func updateSettingsSectionTool(sections map[string]settingsSection) mcp.Tool {
	return mcp.NewTool("update_settings_section",
		mcp.WithDescription("Change fields on one of the app's other settings pages. Pass only the fields to change; nested objects are merged. Leave a secret as *** (or omit it) to keep its current value. Call get_settings_section first to see the fields. In geo, agentSearchUrl is a public HTTPS endpoint without credentials, query or fragment. Empty restores the default."),
		mcp.WithString("section", mcp.Description("Section name"), mcp.Required(), mcp.Enum(sectionNames(sections)...)),
		mcp.WithString("configJson", mcp.Description("JSON object of fields to change"), mcp.Required()),
	)
}

func updateSettingsSectionHandler(sections map[string]settingsSection) server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		sec, name, errResult := pickSection(sections, request)
		if errResult != nil {
			return errResult, nil
		}
		raw, err := request.RequireString("configJson")
		if err != nil {
			return mcp.NewToolResultError("configJson is required"), nil
		}
		var patch map[string]interface{}
		if err := json.Unmarshal([]byte(raw), &patch); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Invalid configJson: %v", err)), nil
		}
		if name == "geo" || name == "seo" {
			if value, ok := patch["agentSearchUrl"]; ok {
				if _, ok := value.(string); !ok {
					return mcp.NewToolResultError("agentSearchUrl must be a string; use an empty string to reset"), nil
				}
			}
		}
		current, err := sectionAsMap(ctx, sec)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Failed to load %s settings: %v", name, err)), nil
		}
		if unknown := unknownKeys(current, patch); len(unknown) > 0 {
			return mcp.NewToolResultError(fmt.Sprintf("Unknown %s fields: %s. Call get_settings_section to see the fields.", name, strings.Join(unknown, ", "))), nil
		}
		mergePatch(current, patch)
		data, err := json.Marshal(current)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		if err := sec.save(ctx, data); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Failed to save %s settings: %v", name, err)), nil
		}
		return mcp.NewToolResultText(fmt.Sprintf("%s settings updated: %s", name, strings.Join(sortedKeys(patch), ", "))), nil
	}
}

func pickSection(sections map[string]settingsSection, request mcp.CallToolRequest) (settingsSection, string, *mcp.CallToolResult) {
	name, err := request.RequireString("section")
	if err != nil {
		return settingsSection{}, "", mcp.NewToolResultError("section is required")
	}
	sec, ok := sections[name]
	if !ok {
		return settingsSection{}, "", mcp.NewToolResultError(fmt.Sprintf("Unknown section %q. Valid: %s", name, strings.Join(sectionNames(sections), ", ")))
	}
	return sec, name, nil
}

func sectionAsMap(ctx context.Context, sec settingsSection) (map[string]interface{}, error) {
	v, err := sec.load(ctx)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	m := map[string]interface{}{}
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	return m, nil
}

// isSecretKey 与界面上用密码框显示的字段一致：令牌、密码、各类 key。
func isSecretKey(key string) bool {
	k := strings.ToLower(key)
	for _, s := range []string{"token", "secret", "password", "apikey", "appkey", "masterkey"} {
		if strings.Contains(k, s) {
			return true
		}
	}
	return false
}

// maskSecrets 把非空的密钥字段替换成 maskedValue，递归处理嵌套对象（评论各平台的配置）。
func maskSecrets(m map[string]interface{}) {
	for k, v := range m {
		switch val := v.(type) {
		case map[string]interface{}:
			maskSecrets(val)
		case string:
			if val != "" && isSecretKey(k) {
				m[k] = maskedValue
			}
		}
	}
}

// mergePatch 把 patch 合并进 dst：对象逐层合并，其余值整体替换；值为 maskedValue 的密钥字段保持原值。
func mergePatch(dst, patch map[string]interface{}) {
	for k, pv := range patch {
		if s, ok := pv.(string); ok && s == maskedValue && isSecretKey(k) {
			continue
		}
		pm, pIsMap := pv.(map[string]interface{})
		dm, dIsMap := dst[k].(map[string]interface{})
		if pIsMap && dIsMap {
			mergePatch(dm, pm)
			continue
		}
		dst[k] = pv
	}
}

// unknownKeys 顶层字段不在该设置页里的键名。嵌套对象（如评论各平台配置）不校验，平台各有各的字段。
func unknownKeys(current, patch map[string]interface{}) []string {
	var unknown []string
	for k := range patch {
		if _, ok := current[k]; !ok {
			unknown = append(unknown, k)
		}
	}
	sort.Strings(unknown)
	return unknown
}

func sortedKeys(m map[string]interface{}) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// --- Memo tags ---

func renameMemoTagTool() mcp.Tool {
	return mcp.NewTool("rename_memo_tag",
		mcp.WithDescription("Rename a #tag across all memos"),
		mcp.WithString("oldName", mcp.Description("Current tag name, without #"), mcp.Required()),
		mcp.WithString("newName", mcp.Description("New tag name, without #"), mcp.Required()),
	)
}

func renameMemoTagHandler(s *service.MemoService) server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		oldName, err := request.RequireString("oldName")
		if err != nil {
			return mcp.NewToolResultError("oldName is required"), nil
		}
		newName, err := request.RequireString("newName")
		if err != nil {
			return mcp.NewToolResultError("newName is required"), nil
		}
		if err := s.RenameTag(ctx, strings.TrimPrefix(oldName, "#"), strings.TrimPrefix(newName, "#")); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Failed to rename memo tag: %v", err)), nil
		}
		return mcp.NewToolResultText("Memo tag renamed"), nil
	}
}

func deleteMemoTagTool() mcp.Tool {
	return mcp.NewTool("delete_memo_tag",
		mcp.WithDescription("Remove a #tag from all memos (the memos themselves are kept)"),
		mcp.WithString("name", mcp.Description("Tag name, without #"), mcp.Required()),
		mcp.WithBoolean("confirm", mcp.Description("Confirm removal"), mcp.Required()),
	)
}

func deleteMemoTagHandler(s *service.MemoService) server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		name, err := request.RequireString("name")
		if err != nil {
			return mcp.NewToolResultError("name is required"), nil
		}
		name = strings.TrimPrefix(name, "#")
		if !request.GetBool("confirm", false) {
			return mcp.NewToolResultText(fmt.Sprintf("⚠️ CONFIRMATION REQUIRED\nRemove tag #%s from all memos?\nCall delete_memo_tag again with confirm=true", name)), nil
		}
		if err := s.DeleteTag(ctx, name); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Failed to delete memo tag: %v", err)), nil
		}
		return mcp.NewToolResultText("Memo tag removed"), nil
	}
}
