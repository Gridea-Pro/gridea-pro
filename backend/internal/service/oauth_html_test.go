package service

import (
	"strings"
	"testing"
)

func TestOAuthResultHTML_EscapesUntrustedInput(t *testing.T) {
	failPage := oauthResultHTML(false, "github", "zh-CN", `<script>alert(1)</script>`, "", "")
	if strings.Contains(failPage, "<script>alert(1)") {
		t.Fatal("错误信息未转义，存在反射型 XSS")
	}
	if !strings.Contains(failPage, "&lt;script&gt;alert(1)&lt;/script&gt;") {
		t.Fatal("错误信息应以转义后的文本显示")
	}
	if !strings.Contains(failPage, "GitHub 授权失败") {
		t.Fatal("失败页标题缺失")
	}

	okPage := oauthResultHTML(true, "github", "en", "", `<img src=x onerror=alert(1)>`, `javascript:alert(1)`)
	if strings.Contains(okPage, "<img src=x") {
		t.Fatal("用户名未转义")
	}
	if strings.Contains(okPage, `src="javascript:`) {
		t.Fatal("头像地址中的 javascript: 协议应被拦截")
	}
	if !strings.Contains(okPage, "GitHub Authorized") {
		t.Fatal("成功页标题缺失")
	}

	normal := oauthResultHTML(true, "github", "zh", "", "octocat", "https://avatars.githubusercontent.com/u/1?v=4")
	if !strings.Contains(normal, `src="https://avatars.githubusercontent.com/u/1?v=4"`) {
		t.Fatalf("正常头像地址应原样输出: %s", normal)
	}
	if !strings.Contains(normal, "octocat 已连接") {
		t.Fatal("用户名显示缺失")
	}
}
