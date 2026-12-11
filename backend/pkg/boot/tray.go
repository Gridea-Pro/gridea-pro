//go:build windows || linux

package boot

import (
	"context"
	"runtime"
	"sync/atomic"

	"gridea-pro/backend/internal/lifecycle"

	"fyne.io/systray"
)

var (
	trayReady    atomic.Bool
	trayShowItem atomic.Pointer[systray.MenuItem]
	trayQuitItem atomic.Pointer[systray.MenuItem]
)

// startTray 在独立线程上运行托盘。Windows 的托盘消息只投递给创建托盘窗口的那个系统线程，
// 注册和消息循环必须在同一线程上，所以用 Run 而不是 RunWithExternalLoop。
func startTray(ctx context.Context, icons TrayIcons) {
	icon := icons.PNG
	if runtime.GOOS == "windows" {
		icon = icons.ICO
	}
	go func() {
		runtime.LockOSThread()
		systray.Run(func() { onTrayReady(ctx, icon) }, nil)
	}()
}

func onTrayReady(ctx context.Context, icon []byte) {
	systray.SetIcon(icon)
	systray.SetTooltip("Gridea Pro")
	// 单击图标直接唤出窗口（Windows 惯例）；菜单在右键里。
	systray.SetOnTapped(func() { showMainWindow(ctx) })

	show := systray.AddMenuItem(T("tray.show"), "")
	systray.AddSeparator()
	quit := systray.AddMenuItem(T("app.quit"), "")
	trayShowItem.Store(show)
	trayQuitItem.Store(quit)
	trayReady.Store(true)
	// 前端启动时会同步一次界面语言，可能早于上面两项建好，这里按当前语言再刷一次。
	refreshTrayLabels()

	go func() {
		for {
			select {
			case <-show.ClickedCh:
				showMainWindow(ctx)
			case <-quit.ClickedCh:
				lifecycle.RequestQuit(ctx)
				return
			}
		}
	}()
}

// refreshTrayLabels 在界面语言切换后更新托盘菜单文字。
func refreshTrayLabels() {
	if item := trayShowItem.Load(); item != nil {
		item.SetTitle(T("tray.show"))
	}
	if item := trayQuitItem.Load(); item != nil {
		item.SetTitle(T("app.quit"))
	}
}

// stopTray 退出时移除托盘图标，否则 Windows 会残留一个点了没反应的图标，直到鼠标划过才消失。
func stopTray() {
	if trayReady.Load() {
		systray.Quit()
	}
}

// trayAvailable 报告此刻能否把窗口收进托盘：托盘必须真的显示出来，否则隐藏后用户找不回窗口。
func trayAvailable() bool {
	return trayReady.Load() && trayHostPresent()
}
