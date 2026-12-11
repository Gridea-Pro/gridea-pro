package main

import (
	"gridea-pro/backend/internal/mcp"
	versionpkg "gridea-pro/backend/internal/version"
	"log/slog"
	"os"
	"strings"
)

// Version 由发版流程用 -X main.Version 注入。必须保持 var + 字面量，否则注入静默失效；
// 不写进 version 包的话，MCP 生成的站点 generator 标记和上报的服务版本都会是开发版号。
var Version = "0.0.0-dev"

func main() {
	// 发版流程给 MCP 注入的是带 v 的标签名（v1.4.0），桌面端是 1.4.0。统一去掉 v，
	// 否则两边生成的页面 generator 不同，同一份内容会被当成有变化重新上传。
	versionpkg.Version = strings.TrimPrefix(Version, "v")

	if _, err := os.Stat(mcp.GetAppDir()); os.IsNotExist(err) {
		slog.Error("SOURCE_DIR not found", "path", mcp.GetAppDir())
		slog.Error("Please set SOURCE_DIR environment variable to your Gridea Pro data directory.")
		os.Exit(1)
	}

	server := mcp.NewServer()
	if err := server.Start(); err != nil {
		slog.Error("Error starting MCP server", "error", err)
		os.Exit(1)
	}
}
