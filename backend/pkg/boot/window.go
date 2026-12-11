package boot

import (
	"context"

	"gridea-pro/backend/internal/lifecycle"

	"github.com/wailsapp/wails/v2/pkg/options"
	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// TrayIcons 托盘图标：Windows 只认 ICO，Linux 托盘协议传 PNG。
type TrayIcons struct {
	ICO []byte
	PNG []byte
}

// singleInstanceID 用于单实例锁，改了会让新旧版本同时运行时互不认识。
const singleInstanceID = "pro.gridea.desktop"

func showMainWindow(ctx context.Context) {
	if ctx == nil {
		return
	}
	wailsRuntime.WindowUnminimise(ctx)
	wailsRuntime.WindowShow(ctx)
}

// beforeClose 处理关闭窗口：托盘可用时收进托盘，程序和进行中的部署继续运行。
// Wails 中关闭窗口与退出程序走同一流程，真正退出由 lifecycle.RequestQuit 标记后放行。
func beforeClose(ctx context.Context) (prevent bool) {
	if lifecycle.QuitRequested() || !trayAvailable() {
		return false
	}
	wailsRuntime.WindowHide(ctx)
	return true
}

// singleInstanceLock：窗口收进托盘后，用户常会再双击桌面图标；没有单实例锁会开出第二个程序
// 同时读写同一个站点。第二次启动改为唤出已在运行的窗口。macOS 由系统保证单实例。
func singleInstanceLock(frameless bool) *options.SingleInstanceLock {
	if !frameless {
		return nil
	}
	return &options.SingleInstanceLock{
		UniqueId: singleInstanceID,
		OnSecondInstanceLaunch: func(options.SecondInstanceData) {
			showMainWindow(appCtx)
		},
	}
}
