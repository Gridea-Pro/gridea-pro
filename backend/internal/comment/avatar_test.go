package comment

import "testing"

func TestGravatarURL(t *testing.T) {
	if got := gravatarURL("  "); got != "" {
		t.Errorf("空邮箱应返回空，got %q", got)
	}
	want := "https://cravatar.cn/avatar/0bc83cb571cd1c50ba6f3e8a78ef1346?d=404"
	for _, in := range []string{"myemailaddress@example.com", " MyEmailAddress@example.com "} {
		if got := gravatarURL(in); got != want {
			t.Errorf("gravatarURL(%q) = %q, want %q", in, got, want)
		}
	}
}
