package mcp

import (
	"fmt"
	"net/url"
	"strings"
	"unicode"

	"gridea-pro/backend/internal/domain"
)

type themeField = map[string]any

// 只校验本次提交的项。其他字段可能来自旧版主题，不能在更新时丢弃或重写。
func validateThemePatch(themes []domain.Theme, current domain.ThemeConfig, patch map[string]any, confirmShrink bool) error {
	var schema []any
	for _, theme := range themes {
		if theme.Folder == current.ThemeName {
			schema = theme.CustomConfig
			break
		}
	}
	if len(schema) == 0 {
		return fmt.Errorf("theme %q has no readable customConfig schema; check list_themes", current.ThemeName)
	}
	fields, err := themeFields("customConfig", schema)
	if err != nil {
		return err
	}
	for _, name := range sortedKeys(patch) {
		field, ok := fields[name]
		if !ok {
			return fmt.Errorf("unknown setting %q; check list_themes.customConfig", name)
		}
		value := patch[name]
		if field["type"] != "array" {
			if err := validateThemeValue(name, field, value); err != nil {
				return err
			}
			continue
		}
		rows, ok := value.([]any)
		if !ok {
			return fmt.Errorf("%s must be an array of objects", name)
		}
		items, _ := field["arrayItems"].([]any)
		children, err := themeFields(name+".arrayItems", items)
		if err != nil {
			return err
		}
		for i, raw := range rows {
			row, ok := raw.(map[string]any)
			if !ok {
				return fmt.Errorf("%s[%d] must be an object", name, i)
			}
			for _, key := range sortedKeys(row) {
				child, ok := children[key]
				path := fmt.Sprintf("%s[%d].%s", name, i, key)
				if !ok {
					return fmt.Errorf("unknown field %s; check arrayItems in list_themes", path)
				}
				if err := validateThemeValue(path, child, row[key]); err != nil {
					return err
				}
			}
		}
		previous, ok := current.CustomConfig[name]
		if !ok {
			previous = field["value"]
		}
		old, _ := previous.([]any)
		if len(rows) < len(old) && !confirmShrink {
			return fmt.Errorf("%s would shrink from %d to %d rows. Arrays replace the entire list. Read get_theme_config and send all rows, or set confirmArrayShrink=true for intentional removal", name, len(old), len(rows))
		}
	}
	return nil
}

func themeFields(path string, items []any) (map[string]themeField, error) {
	if len(items) == 0 {
		return nil, fmt.Errorf("%s must declare fields", path)
	}
	fields := make(map[string]themeField, len(items))
	for i, raw := range items {
		field, _ := raw.(themeField)
		name, _ := field["name"].(string)
		if strings.TrimSpace(name) == "" || fields[name] != nil {
			return nil, fmt.Errorf("%s[%d] has a missing or duplicate name", path, i)
		}
		fields[name] = field
	}
	return fields, nil
}

func validateThemeValue(path string, field themeField, value any) error {
	switch field["type"] {
	case "switch", "toggle":
		if _, ok := value.(bool); !ok {
			return fmt.Errorf("%s must be a boolean", path)
		}
	case "input", "textarea", "markdown", "picture-upload", "picture", "image":
		text, ok := value.(string)
		if !ok {
			return fmt.Errorf("%s must be a string", path)
		}
		if field["card"] == "post" && !validArticleLink(text) {
			return fmt.Errorf("%s must be empty, a root-relative path or an HTTP(S) URL", path)
		}
	case "select", "radio":
		options, _ := field["options"].([]any)
		for _, raw := range options {
			option, _ := raw.(themeField)
			// 旧版选择控件会把布尔和数值选项保存为字符串。
			switch v := option["value"].(type) {
			case string, bool, float64:
				if value == v || value == fmt.Sprint(v) {
					return nil
				}
			}
		}
		return fmt.Errorf("%s must match a declared option", path)
	default:
		return fmt.Errorf("%s has an unsupported field type; check list_themes", path)
	}
	return nil
}

func validArticleLink(s string) bool {
	if s == "" {
		return true
	}
	if strings.Contains(s, "\\") || strings.IndexFunc(s, unicode.IsSpace) >= 0 {
		return false
	}
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	if strings.HasPrefix(s, "/") {
		return !strings.HasPrefix(s, "//")
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.User == nil
}
