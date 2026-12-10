package service

import (
	"fmt"

	"gridea-pro/backend/internal/domain"
)

// switchThemeSettings 在换主题时交换自定义设置：旧主题的整份设置存进存档，新主题有存档就原样取出。
//
// 新主题没有存档时，从旧主题那份设置里带过去新主题声明过的配置项。早期版本所有主题共用一份设置，
// 用户在 A、B 之间来回切换时 A 的值一直留在这份设置里；升级后第一次切回 A 若从空白开始，
// 看起来就像设置丢了。带值规则见 carryOverSettings。
//
// 旧主题那份设置整份存档（包括早年混进来的其他主题的配置项），任何值都不会因换主题而被删掉。
// 不修改 cfg 原有的 map（它们可能与仓库缓存共享），一律新建。
func switchThemeSettings(cfg *domain.ThemeConfig, oldTheme string, newSchema []interface{}) {
	newTheme := cfg.ThemeName
	archive := make(map[string]map[string]interface{}, len(cfg.CustomConfigArchive)+1)
	for k, v := range cfg.CustomConfigArchive {
		archive[k] = v
	}

	leaving := cfg.CustomConfig
	if len(leaving) > 0 {
		archive[oldTheme] = leaving
	} else {
		delete(archive, oldTheme) // 旧主题是默认设置，存档里也不留旧值
	}

	if saved, ok := archive[newTheme]; ok {
		cfg.CustomConfig = saved
		delete(archive, newTheme)
	} else {
		cfg.CustomConfig = carryOverSettings(leaving, newSchema)
	}

	if len(archive) == 0 {
		archive = nil
	}
	cfg.CustomConfigArchive = archive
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
