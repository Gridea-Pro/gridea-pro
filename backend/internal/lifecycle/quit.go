// Package lifecycle 区分「真正退出」和「关闭窗口」。
//
// Wails 把关闭窗口和退出程序都汇到同一个退出流程里，托盘常驻时关闭窗口要被拦下改为隐藏；
// 只有经 RequestQuit 发起的退出（托盘「退出」、菜单退出、安装更新后重启）才放行。
package lifecycle

import (
	"context"
	"sync/atomic"

	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

var quitRequested atomic.Bool

// RequestQuit 真正退出程序，不会被「关闭即收进托盘」拦下。
func RequestQuit(ctx context.Context) {
	quitRequested.Store(true)
	wailsRuntime.Quit(ctx)
}

// QuitRequested 报告当前退出流程是否由 RequestQuit 发起。
func QuitRequested() bool {
	return quitRequested.Load()
}
