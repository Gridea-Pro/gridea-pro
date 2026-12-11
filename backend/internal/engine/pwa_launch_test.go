package engine

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gridea-pro/backend/internal/domain"
)

func TestNormalizeHexColor(t *testing.T) {
	cases := map[string]string{
		"#000000":   "#000000",
		"#ABCDEF":   "#abcdef",
		"fff":       "#ffffff",
		"#0f0":      "#00ff00",
		" #123456 ": "#123456",
		"#00000":    "fallback", // 少一位
		"#gggggg":   "fallback",
		"":          "fallback",
	}
	for in, want := range cases {
		if got := normalizeHexColor(in, "fallback"); got != want {
			t.Errorf("normalizeHexColor(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestRenderManifestInvalidBackgroundColor 背景色填错（少一位）时 manifest 退回默认值，而不是写出浏览器会忽略的无效值
func TestRenderManifestInvalidBackgroundColor(t *testing.T) {
	appDir := t.TempDir()
	buildDir := filepath.Join(appDir, "output")
	os.MkdirAll(buildDir, 0755)
	g := NewPwaGenerator(appDir)
	g.SetManifest(NewRenderManifest(buildDir))
	if err := g.RenderManifest(buildDir, &domain.PwaSetting{BackgroundColor: "#00000", ThemeColor: "#000"}, "Site", "zh-CN"); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(buildDir, "manifest.json"))
	for _, want := range []string{`"background_color": "#ffffff"`, `"theme_color": "#000000"`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("manifest.json 缺少 %s:\n%s", want, data)
		}
	}
}

func TestAppleSplashScreensUnique(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range appleSplashScreens {
		if seen[s.Href()] {
			t.Errorf("启动图地址重复: %s", s.Href())
		}
		seen[s.Href()] = true
		if s.Landscape && s.Width < 700 {
			t.Errorf("iPhone 不应生成横屏启动图: %+v", s)
		}
	}
}

// TestRenderAppleSplash 按背景色生成全部尺寸，图标居中；第二次渲染命中缓存
func TestRenderAppleSplash(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	appDir := t.TempDir()
	buildDir := filepath.Join(appDir, "output")
	os.MkdirAll(filepath.Join(appDir, "images"), 0755)
	os.MkdirAll(buildDir, 0755)

	// 纯红头像
	avatar := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			avatar.Set(x, y, color.NRGBA{R: 255, A: 255})
		}
	}
	f, _ := os.Create(filepath.Join(appDir, "images", "avatar.png"))
	png.Encode(f, avatar)
	f.Close()

	g := NewPwaGenerator(appDir)
	g.SetManifest(NewRenderManifest(buildDir))
	setting := &domain.PwaSetting{Enabled: true, BackgroundColor: "#102030"}
	if err := g.RenderAppleSplash(buildDir, setting); err != nil {
		t.Fatal(err)
	}

	for _, s := range appleSplashScreens {
		path := filepath.Join(buildDir, filepath.FromSlash(strings.TrimPrefix(s.Href(), "/")))
		img, err := loadImage(path)
		if err != nil {
			t.Fatalf("读取 %s 失败: %v", s.Href(), err)
		}
		w, h := s.PixelSize()
		if img.Bounds().Dx() != w || img.Bounds().Dy() != h {
			t.Errorf("%s 尺寸 %v，应为 %dx%d", s.Href(), img.Bounds().Size(), w, h)
		}
		r, gg, b, _ := img.At(0, 0).RGBA()
		if r>>8 != 0x10 || gg>>8 != 0x20 || b>>8 != 0x30 {
			t.Errorf("%s 角落不是背景色", s.Href())
		}
		r, gg, b, _ = img.At(w/2, h/2).RGBA()
		if r>>8 != 255 || gg>>8 != 0 || b>>8 != 0 {
			t.Errorf("%s 中央不是图标", s.Href())
		}
	}

	// 输入不变时第二次渲染应直接拷贝缓存：删掉输出再渲染，文件应原样回来
	os.RemoveAll(filepath.Join(buildDir, "images", "splash"))
	if err := g.RenderAppleSplash(buildDir, setting); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(buildDir, filepath.FromSlash(strings.TrimPrefix(appleSplashScreens[0].Href(), "/")))); err != nil {
		t.Errorf("命中缓存后没有拷贝启动图: %v", err)
	}
}

// TestRewriteCdnURLsSkipsGeneratedFiles PWA 图标和启动图只在输出目录里，不能改写成 CDN 地址；站点图片照常改写
func TestRewriteCdnURLsSkipsGeneratedFiles(t *testing.T) {
	pp := NewHtmlPostProcessor(
		&domain.SeoSetting{}, &domain.CdnSetting{Enabled: true, Provider: "jsdelivr", GithubUser: "u", GithubRepo: "r"}, &domain.PwaSetting{},
		"https://example.com", "Site", "Desc", "zh-CN", "", "default", "1.0.0", false,
	)
	in := `<img src="/images/avatar.png"><img src='/post-images/a.webp'><a href="/media/v.mp4"></a>` +
		`<link rel="apple-touch-icon" href="/images/icons/icon-180x180.png">` +
		`<link rel="apple-touch-startup-image" href="/images/splash/apple-splash-1290x2796.png">`
	out := pp.rewriteCdnURLs(in)
	cdn := "https://cdn.jsdelivr.net/gh/u/r@main"
	for _, want := range []string{
		`src="` + cdn + `/images/avatar.png"`,
		`src='` + cdn + `/post-images/a.webp'`,
		`href="` + cdn + `/media/v.mp4"`,
		`href="/images/icons/icon-180x180.png"`,
		`href="/images/splash/apple-splash-1290x2796.png"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("缺少 %s\n%s", want, out)
		}
	}
}

func TestInjectPwaStartupImages(t *testing.T) {
	pp := NewHtmlPostProcessor(
		&domain.SeoSetting{}, &domain.CdnSetting{}, &domain.PwaSetting{Enabled: true},
		"https://example.com", "Site", "Desc", "zh-CN", "", "default", "1.0.0", false,
	)
	out := pp.injectPwa("<html><head></head><body></body></html>")
	if got := strings.Count(out, `rel="apple-touch-startup-image"`); got != len(appleSplashScreens) {
		t.Errorf("启动图链接 %d 个，应为 %d", got, len(appleSplashScreens))
	}
	if !strings.Contains(out, `media="(device-width: 430px) and (device-height: 932px) and (-webkit-device-pixel-ratio: 3) and (orientation: portrait)" href="/images/splash/apple-splash-1290x2796.png"`) {
		t.Errorf("缺少 iPhone 15 Pro Max 竖屏启动图:\n%s", out)
	}
}

// TestServiceWorkerTemplateSyntax 用 node 检查生成的 sw.js 语法（没装 node 时跳过）
func TestServiceWorkerTemplateSyntax(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("未安装 node")
	}
	buildDir := t.TempDir()
	g := NewPwaGenerator(t.TempDir())
	g.SetManifest(NewRenderManifest(buildDir))
	if err := g.RenderServiceWorker(buildDir, "0123456789abcdef"); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(node, "--check", filepath.Join(buildDir, "sw.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("sw.js 语法错误: %v\n%s", err, out)
	}
	data, _ := os.ReadFile(filepath.Join(buildDir, "sw.js"))
	if strings.Contains(string(data), "__CACHE_VERSION__") {
		t.Error("缓存版本占位符没有替换")
	}
}
