package domain

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// 站点的主题设置存在 config/theme_setting.json，格式：
//
//	{
//	  "sharedConfig":       { 所有主题共用的配置：选择主题、基础配置、个性化 },
//	  "themeCustomConfigs": { "<主题目录名>": { 该主题的自定义配置 }, ... }
//	}
//
// 换主题只改 sharedConfig.themeName，各主题的自定义配置原地不动。
// 内存里的 ThemeConfig 仍是扁平结构，前端、MCP、渲染引擎拿到的数据格式不变；
// 格式转换只发生在读写文件时，所有读写都必须经过本文件的函数。
//
// 升级前的版本把主题设置存在 config/config.json：扁平对象，自定义设置在顶层 customConfig 里、所有主题共用。
// 新版本只读不写这个老文件：还没有 theme_setting.json 时从它读取（自定义设置归当前主题），
// 第一次保存或站点启动时写出 theme_setting.json。老文件原样保留，退回旧版本时旧版本仍能读它。
const (
	ThemeSettingFileName      = "theme_setting.json"
	LegacyThemeConfigFileName = "config.json"

	themeSettingSharedKey = "sharedConfig"
)

// ThemeSettingPath 站点主题设置文件的路径。
func ThemeSettingPath(appDir string) string {
	return filepath.Join(appDir, "config", ThemeSettingFileName)
}

// LegacyThemeConfigPath 升级前存放主题设置的老文件路径（只读）。
func LegacyThemeConfigPath(appDir string) string {
	return filepath.Join(appDir, "config", LegacyThemeConfigFileName)
}

type themeSettingFile struct {
	SharedConfig       json.RawMessage                   `json:"sharedConfig"`
	ThemeCustomConfigs map[string]map[string]interface{} `json:"themeCustomConfigs"`
}

// ReadThemeSetting 读取站点的主题设置：优先 theme_setting.json，还没有时读升级前的 config.json（只读不改）。
// 两个文件都不存在时 found 为 false。source 是实际读取的文件路径。
func ReadThemeSetting(appDir string) (cfg ThemeConfig, source string, found bool, err error) {
	for _, p := range []string{ThemeSettingPath(appDir), LegacyThemeConfigPath(appDir)} {
		data, readErr := os.ReadFile(p)
		if os.IsNotExist(readErr) {
			continue
		}
		if readErr != nil {
			return ThemeConfig{}, p, false, readErr
		}
		cfg, err = ParseThemeSetting(data)
		if err != nil {
			return ThemeConfig{}, p, false, fmt.Errorf("解析 %s 失败: %w", filepath.Base(p), err)
		}
		return cfg, p, true, nil
	}
	return ThemeConfig{}, "", false, nil
}

// ParseThemeSetting 解析主题设置文件内容。除新格式外也接受升级前 config.json 的扁平格式，
// 后者的自定义设置归当前主题。
func ParseThemeSetting(data []byte) (ThemeConfig, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return ThemeConfig{}, err
	}

	var cfg ThemeConfig
	if _, ok := raw[themeSettingSharedKey]; !ok {
		if err := json.Unmarshal(data, &cfg); err != nil {
			return ThemeConfig{}, err
		}
		if cfg.ThemeName != "" && cfg.CustomConfig != nil {
			cfg.ThemeCustomConfigs = map[string]map[string]interface{}{cfg.ThemeName: cfg.CustomConfig}
		}
		return cfg, nil
	}

	var file themeSettingFile
	if err := json.Unmarshal(data, &file); err != nil {
		return ThemeConfig{}, err
	}
	// 共用配置走 ThemeConfig.UnmarshalJSON，缺字段时的默认值规则与老格式一致
	if err := json.Unmarshal(file.SharedConfig, &cfg); err != nil {
		return ThemeConfig{}, fmt.Errorf("解析共用配置失败: %w", err)
	}
	// 共用配置区里不应出现自定义设置；即使手工写进去也不认，以主题自定义配置区为准
	cfg.CustomConfig = nil
	cfg.ThemeCustomConfigs = file.ThemeCustomConfigs
	if saved, ok := cfg.ThemeCustomConfigs[cfg.ThemeName]; ok {
		cfg.CustomConfig = saved
	}
	return cfg, nil
}

// MarshalThemeSetting 把主题设置写成文件内容。当前主题的自定义设置以 cfg.CustomConfig 为准，
// 覆盖 ThemeCustomConfigs 里同名的那一格；用过但被恢复默认的主题存为空对象，与「从没用过」区分开。
func MarshalThemeSetting(cfg ThemeConfig) ([]byte, error) {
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

	shared := cfg
	shared.CustomConfig = nil
	shared.ThemeCustomConfigs = nil
	sharedJSON, err := json.Marshal(shared)
	if err != nil {
		return nil, err
	}
	return json.MarshalIndent(themeSettingFile{SharedConfig: sharedJSON, ThemeCustomConfigs: custom}, "", "  ")
}
