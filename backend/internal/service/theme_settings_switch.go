package service

import (
	"fmt"

	"gridea-pro/backend/internal/domain"
)

// switchThemeSettings 在换主题时切换当前主题的自定义设置。各主题的设置各占一格、原地不动：
// 旧主题当前那份写回它自己那一格，新主题用过就取它那一格，没用过才从旧主题带值预填。
//
// 带值是因为早期版本所有主题共用一份设置，用户在 A、B 之间来回切换时 A 的值一直留在这份设置里；
// 升级后第一次切到 A 若从空白开始，看起来就像设置丢了。带值规则见 carryOverSettings。
// 不修改 cfg 原有的 map（它们可能与仓库缓存共享），一律新建。
func switchThemeSettings(cfg *domain.ThemeConfig, oldTheme string, newSchema []interface{}) {
	newTheme := cfg.ThemeName
	all := make(map[string]map[string]interface{}, len(cfg.ThemeCustomConfigs)+1)
	for name, settings := range cfg.ThemeCustomConfigs {
		all[name] = settings
	}
	leaving := cfg.CustomConfig
	if leaving == nil {
		leaving = map[string]interface{}{}
	}
	all[oldTheme] = leaving

	if saved, ok := all[newTheme]; ok {
		cfg.CustomConfig = saved
	} else {
		cfg.CustomConfig = carryOverSettings(leaving, newSchema)
	}
	cfg.ThemeCustomConfigs = all
}

// carryOverSettings 从 from 中挑出新主题声明过的配置项。
// 带有固定选项的配置项（下拉、单选）只在值是新主题的合法选项时才带，
// 避免同名但选项不同的配置项（如字体）带过去一个对新主题无效的值。
func carryOverSettings(from map[string]interface{}, schema []interface{}) map[string]interface{} {
	out := map[string]interface{}{}
	for _, raw := range schema {
		item, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		name, _ := item["name"].(string)
		v, ok := from[name]
		if name == "" || !ok {
			continue
		}
		if opts, ok := item["options"].([]interface{}); ok && len(opts) > 0 && !optionAllowed(opts, v) {
			continue
		}
		out[name] = v
	}
	return out
}

func optionAllowed(opts []interface{}, v interface{}) bool {
	want := fmt.Sprint(v)
	for _, o := range opts {
		if m, ok := o.(map[string]interface{}); ok && fmt.Sprint(m["value"]) == want {
			return true
		}
	}
	return false
}
