package boot

import "context"

// macOS 不放菜单栏图标：关闭窗口后程序留在程序坞，点图标即恢复（见 HideWindowOnClose）。

func startTray(context.Context, TrayIcons) {}
func refreshTrayLabels()                   {}
func stopTray()                            {}
func trayAvailable() bool                  { return false }
