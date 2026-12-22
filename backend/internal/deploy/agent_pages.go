package deploy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gridea-pro/backend/internal/agentsearch"
)

// 只转换当前版本生成的函数，不把博客目录中的任意脚本提升成 Worker。
func splitSearch(files []siteFile) ([]siteFile, *siteFile, error) {
	for i, f := range files {
		if f.Rel != agentsearch.Function {
			continue
		}
		src, err := os.ReadFile(f.Abs)
		if err != nil {
			return nil, nil, err
		}
		if string(src) != agentsearch.Source() {
			return nil, nil, errors.New("搜索函数与当前版本不一致，请检查自定义函数或重新生成站点")
		}
		if !hasSiteFile(files, agentsearch.Index) {
			return nil, nil, errors.New("缺少搜索索引，请重新生成站点")
		}
		return append(files[:i:i], files[i+1:]...), &f, nil
	}
	return files, nil, nil
}

func edgeOneSiteFiles(dir string) ([]siteFile, error) {
	files, err := collectSiteFiles(dir)
	if err != nil {
		return nil, err
	}
	files, fn, err := splitSearch(files)
	if err != nil || fn == nil {
		return files, err
	}
	for _, f := range files {
		if !strings.HasPrefix(f.Rel, "functions/") && !strings.HasPrefix(f.Rel, "edge-functions/") {
			continue
		}
		// 与检索不相交的独立函数可共存。旧式 functions 目录在引入 edge-functions 后将不再被 EdgeOne 读取。
		name := strings.TrimPrefix(f.Rel, "edge-functions/")
		parts := strings.Split(name, "/")
		if strings.HasPrefix(f.Rel, "functions/") || parts[0] == ".well-known" || strings.HasPrefix(parts[0], "[") {
			return nil, fmt.Errorf("存在自定义函数 %s，请先确认 EdgeOne 的搜索路由没有冲突", f.Rel)
		}
	}
	fn.Rel = agentsearch.EdgeFunction
	return append(files, *fn), nil
}

// ExportPages 在独立目录里准备可供官方工具构建的项目。不同发布任务共用的 output 保持只读。
func ExportPages(ctx context.Context, src, dst, target string) error {
	var files []siteFile
	var err error
	switch target {
	case "edgeone":
		files, err = edgeOneSiteFiles(src)
	case "cloudflare-pages", "cloudflare-workers":
		files, err = collectSiteFiles(src)
	default:
		return fmt.Errorf("未知发布目标 %q", target)
	}
	if err != nil {
		return err
	}
	if !hasSiteFile(files, "index.html") {
		return errors.New("请指定已生成的博客目录")
	}
	var fn *siteFile
	if target != "edgeone" {
		files, fn, err = splitSearch(files)
		if err != nil {
			return err
		}
	}
	// 禁止把项目写回共享渲染目录，避免下次发布时将前一次的产物一并上传。
	source, err := filepath.EvalSymlinks(src)
	if err != nil {
		return err
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(dst))
	if err != nil {
		return err
	}
	source, err = filepath.Abs(source)
	if err != nil {
		return err
	}
	parent, err = filepath.Abs(parent)
	if err != nil {
		return err
	}
	if rel, e := filepath.Rel(source, parent); e == nil && (rel == "." || filepath.IsLocal(rel)) {
		return errors.New("导出目录必须位于渲染目录之外")
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = os.Mkdir(dst, 0700); err != nil {
		return err
	}
	for _, f := range files {
		if f.Rel == ".current_theme" {
			continue
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		rel := "public/" + f.Rel
		if target == "edgeone" && strings.HasPrefix(f.Rel, "edge-functions/") {
			rel = f.Rel
		}
		if target == "cloudflare-pages" && strings.HasPrefix(f.Rel, "functions/") {
			rel = f.Rel
		}
		if target == "cloudflare-pages" && fn != nil && strings.HasPrefix(f.Rel, "_worker.js") {
			return errors.New("已有 _worker.js 会覆盖 Pages Functions")
		}
		path := filepath.Join(dst, filepath.FromSlash(rel))
		if err = os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return err
		}
		content, err := os.ReadFile(f.Abs)
		if err != nil {
			return err
		}
		if err = os.WriteFile(path, content, 0644); err != nil {
			return err
		}
	}
	if target == "cloudflare-workers" {
		assets := map[string]any{"directory": "./public", "html_handling": "auto-trailing-slash"}
		if hasSiteFile(files, "404.html") {
			assets["not_found_handling"] = "404-page"
		}
		cfg := map[string]any{"compatibility_date": cloudflareCompatibilityDate, "assets": assets}
		if fn != nil {
			cfg["main"] = "worker.js"
			assets["binding"] = "ASSETS"
			assets["run_worker_first"] = agentsearch.WorkerRoutes()
			if err = os.WriteFile(filepath.Join(dst, "worker.js"), []byte(agentsearch.Worker()), 0644); err != nil {
				return err
			}
		}
		data, err := json.MarshalIndent(cfg, "", "  ")
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, "wrangler.json"), data, 0644)
	}
	if fn != nil {
		file := filepath.Join(dst, filepath.FromSlash(fn.Rel))
		if err = os.MkdirAll(filepath.Dir(file), 0755); err != nil {
			return err
		}
		return os.WriteFile(file, []byte(agentsearch.Source()), 0644)
	}
	if target == "edgeone" {
		return os.WriteFile(filepath.Join(dst, "edgeone.json"), []byte(`{"outputDirectory":"public"}`), 0644)
	}
	return nil
}
