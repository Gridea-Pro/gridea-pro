package boot

import (
	"runtime"
	"sort"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
)

func formatAccelerator(acc *keys.Accelerator) string {
	if acc == nil {
		return ""
	}
	mods := make([]string, 0, len(acc.Modifiers))
	for _, m := range acc.Modifiers {
		mods = append(mods, string(m))
	}
	sort.Strings(mods)
	parts := append(mods, strings.ToLower(acc.Key))
	return strings.Join(parts, "+")
}

func collectMenuItems(m *menu.Menu) []*menu.MenuItem {
	if m == nil {
		return nil
	}
	var out []*menu.MenuItem
	for _, item := range m.Items {
		out = append(out, item)
		if item.SubMenu != nil {
			out = append(out, collectMenuItems(item.SubMenu)...)
		}
	}
	return out
}

func TestBuildMenuAcceleratorsNoConflict(t *testing.T) {
	SetLocale("zh-CN")
	m := buildMenu(nil, nil, nil, t.TempDir())
	items := collectMenuItems(m)

	byLabel := make(map[string]*keys.Accelerator)
	seenAcc := make(map[string]string)

	for _, item := range items {
		if item.Accelerator == nil {
			continue
		}
		accStr := formatAccelerator(item.Accelerator)
		byLabel[item.Label] = item.Accelerator

		if prev, dup := seenAcc[accStr]; dup {
			t.Errorf("菜单快捷键冲突：%q 同时绑定在 %q 和 %q", accStr, prev, item.Label)
		}
		seenAcc[accStr] = item.Label

		// CmdOrCtrl+B 必须留给编辑器加粗，不得被原生菜单抢占
		if accStr == formatAccelerator(keys.CmdOrCtrl("b")) {
			t.Errorf("菜单项 %q 占用了 %q，会与编辑器加粗快捷键冲突", item.Label, accStr)
		}
	}

	if runtime.GOOS == "darwin" && byLabel[T("app.preferences")] != nil {
		t.Error("原生菜单不得抢占编辑器下标快捷键")
	}
	if got := formatAccelerator(byLabel[T("file.save")]); got != formatAccelerator(keys.CmdOrCtrl("s")) {
		t.Errorf("file.save 快捷键应为 CmdOrCtrl+s，实际为 %q", got)
	}
	if got := formatAccelerator(byLabel[T("view.toggleSidebar")]); got != formatAccelerator(keys.CmdOrCtrl("\\")) {
		t.Errorf("view.toggleSidebar 快捷键应为 CmdOrCtrl+\\，实际为 %q", got)
	}
	wantDeploy := formatAccelerator(keys.Combo("d", keys.CmdOrCtrlKey, keys.ShiftKey))
	if got := formatAccelerator(byLabel[T("site.deploy")]); got != wantDeploy {
		t.Errorf("site.deploy 快捷键应为 %q，实际为 %q", wantDeploy, got)
	}
}
