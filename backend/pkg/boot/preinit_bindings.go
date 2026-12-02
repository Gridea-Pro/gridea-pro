//go:build bindings

package boot

import "embed"

// wails build / wails dev 生成绑定时会以 bindings 标签实际运行一遍 Run()，
// 此时不能往开发者本机的站点目录写脚手架文件。
func preInitSite(_ embed.FS, _ string) {}
