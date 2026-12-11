package boot

import (
	"context"
	"testing"
)

// 托盘不可见时（macOS、没有托盘宿主的 Linux）关闭窗口必须照常退出，不能把窗口藏到找不回的地方。
func TestBeforeCloseQuitsWhenTrayUnavailable(t *testing.T) {
	if trayAvailable() {
		t.Skip("托盘已就绪的环境不适用")
	}
	if beforeClose(context.Background()) {
		t.Fatal("托盘不可用时关闭窗口被拦下，窗口会被藏起来且无法找回")
	}
}

func TestTrayLabelTranslated(t *testing.T) {
	for loc := range allTranslations {
		if allTranslations[loc]["tray.show"] == "" {
			t.Errorf("%s 缺少托盘菜单文案 tray.show", loc)
		}
	}
}
