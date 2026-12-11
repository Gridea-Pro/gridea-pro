package main

import (
	"embed"
	"gridea-pro/backend/pkg/boot"
)

// Version 由 CI 通过 -ldflags 注入，本地开发默认 "0.0.0-dev"。
// 必须是 var + 字符串字面量：const 会被编译期内联，函数调用初始化会
// 覆盖注入值，两种形式都会让 -X 静默失效。
var Version = "0.0.0-dev"

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/windows/icon.ico
var trayIconICO []byte

// 由 build/appicon.png 缩到 64px 生成；托盘协议按像素传输，原图 2048px 过大。
//
//go:embed build/trayicon.png
var trayIconPNG []byte

func main() {
	boot.Run(assets, Version, boot.TrayIcons{ICO: trayIconICO, PNG: trayIconPNG})
}
