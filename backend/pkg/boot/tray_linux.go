package boot

import "github.com/godbus/dbus/v5"

// trayHostPresent 检查桌面是否有托盘宿主。GNOME 默认不带（需 AppIndicator 扩展），
// 此时托盘图标不可见，关闭窗口必须照常退出，不能把窗口藏到用户找不到的地方。
// 每次关闭时现查：用户可能在程序运行期间启用或停用扩展。
func trayHostPresent() bool {
	conn, err := dbus.SessionBus()
	if err != nil {
		return false
	}
	v, err := conn.Object("org.kde.StatusNotifierWatcher", "/StatusNotifierWatcher").
		GetProperty("org.kde.StatusNotifierWatcher.IsStatusNotifierHostRegistered")
	if err != nil {
		return false
	}
	registered, ok := v.Value().(bool)
	return ok && registered
}
