package domain

import (
	"encoding/json"
	"fmt"
)

// 站点配置文件 config/config.json 的格式：
//
//	{
//	  "common":             { 公共配置：选择主题、基础配置、个性化，对所有主题生效 },
//	  "themeCustomConfigs": { "<主题目录名>": { 该主题的自定义配置 }, ... }
//	}
//
// 换主题只改 common.themeName，各主题的自定义配置原地不动。
// 内存里的 ThemeConfig 仍是扁平结构，前端、MCP、渲染引擎拿到的数据格式不变；
// 格式转换只发生在读写这个文件时，所有读写都必须经过 ParseThemeConfigFile / MarshalThemeConfigFile。
//
// 老格式（升级前）是一个扁平对象，自定义设置在顶层 customConfig 里，所有主题共用。
// 读老格式时这份设置归当前主题；保存时一律写新格式。

const (
	themeConfigFileCommonKey = "common"
	themeConfigFileCustomKey = "themeCustomConfigs"
)

type themeConfigFile struct {
	Common             json.RawMessage                   `json:"common"`
	ThemeCustomConfigs map[string]map[string]interface{} `json:"themeCustomConfigs"`
}

// IsLegacyThemeConfigFile 判断文件内容是不是升级前的扁平格式。内容不是 JSON 对象时返回 false。
func IsLegacyThemeConfigFile(data []byte) bool {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return false
	}
	_, ok := raw[themeConfigFileCommonKey]
	return !ok
}

// ParseThemeConfigFile 解析站点配置文件，新老格式都支持。
func ParseThemeConfigFile(data []byte) (ThemeConfig, error) {
	var cfg ThemeConfig
	if IsLegacyThemeConfigFile(data) {
		if err := json.Unmarshal(data, &cfg); err != nil {
			return ThemeConfig{}, err
		}
		if cfg.ThemeName != "" && cfg.CustomConfig != nil {
			cfg.ThemeCustomConfigs = map[string]map[string]interface{}{cfg.ThemeName: cfg.CustomConfig}
		}
		return cfg, nil
	}

	var file themeConfigFile
	if err := json.Unmarshal(data, &file); err != nil {
		return ThemeConfig{}, err
	}
	// 公共配置走 ThemeConfig.UnmarshalJSON，缺字段时的默认值规则与老格式一致
	if err := json.Unmarshal(file.Common, &cfg); err != nil {
		return ThemeConfig{}, fmt.Errorf("解析公共配置失败: %w", err)
	}
	// 公共区里不应出现自定义设置；即使手工写进去也不认，以主题自定义配置区为准
	cfg.CustomConfig = nil
	cfg.ThemeCustomConfigs = file.ThemeCustomConfigs
	if saved, ok := cfg.ThemeCustomConfigs[cfg.ThemeName]; ok {
		cfg.CustomConfig = saved
	}
	return cfg, nil
}

// MarshalThemeConfigFile 把配置写成新格式。当前主题的自定义设置以 cfg.CustomConfig 为准，
// 覆盖 ThemeCustomConfigs 里同名的那一格；用过但被恢复默认的主题存为空对象，与「从没用过」区分开。
func MarshalThemeConfigFile(cfg ThemeConfig) ([]byte, error) {
	custom := make(map[string]map[string]interface{}, len(cfg.ThemeCustomConfigs)+1)
	for name, settings := range cfg.ThemeCustomConfigs {
		custom[name] = settings
	}
	if cfg.ThemeName != "" {
		current := cfg.CustomConfig
		if current == nil {
			current = map[string]interface{}{}
		}
		custom[cfg.ThemeName] = current
	}

	common := cfg
	common.CustomConfig = nil
	common.ThemeCustomConfigs = nil
	commonJSON, err := json.Marshal(common)
	if err != nil {
		return nil, err
	}
	return json.MarshalIndent(themeConfigFile{Common: commonJSON, ThemeCustomConfigs: custom}, "", "  ")
}
