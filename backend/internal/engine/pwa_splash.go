package engine

import (
	"crypto/sha256"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"gridea-pro/backend/internal/domain"
)

// iOS 不用 manifest 的 background_color 画启动画面：没有匹配当前设备的 apple-touch-startup-image 时，
// 从主屏幕打开 PWA 会先显示白屏。这里按 PWA 设置的背景色 + 居中的应用图标，为各尺寸 iPhone / iPad 生成启动图。
// 背景色由站点在 PWA 设置里填写，所以浅色主题的站点得到浅色启动图、深色的得到深色。

// splashDir 是启动图在站点里的目录；和 /images/icons/ 一样是生成产物，不走图片 CDN（见 rewriteCdnURLs）
const splashDir = "/images/splash/"

// splashIconPoints 是启动图中央图标的边长（逻辑点），乘以设备像素比得到像素
const splashIconPoints = 120

// splashVersion 参与缓存键；改了启动图的画法就加一，让已有缓存失效
const splashVersion = "1"

// appleSplashScreen 描述一种设备屏幕：Width/Height 是竖屏时的 CSS 像素，DPR 是设备像素比
type appleSplashScreen struct {
	Width, Height, DPR int
	Landscape          bool
}

// appleSplashScreens 覆盖仍在支持期内的 iPhone（只做竖屏，iPhone 主屏幕基本不横屏启动）和 iPad（横竖屏都做）
var appleSplashScreens = func() []appleSplashScreen {
	iphones := [][3]int{
		{440, 956, 3}, // 16 Pro Max / 17 Pro Max
		{420, 912, 3}, // iPhone Air
		{402, 874, 3}, // 16 Pro / 17 / 17 Pro
		{430, 932, 3}, // 14 Pro Max / 15 Plus / 15 Pro Max / 16 Plus
		{393, 852, 3}, // 14 Pro / 15 / 15 Pro / 16
		{428, 926, 3}, // 12 Pro Max / 13 Pro Max / 14 Plus
		{390, 844, 3}, // 12 / 13 / 14 / 16e
		{375, 812, 3}, // X / XS / 11 Pro / 12 mini / 13 mini
		{414, 896, 3}, // XS Max / 11 Pro Max
		{414, 896, 2}, // XR / 11
		{414, 736, 3}, // 6s Plus / 7 Plus / 8 Plus
		{375, 667, 2}, // 6s / 7 / 8 / SE 2、3
		{320, 568, 2}, // SE 1
	}
	ipads := [][3]int{
		{1032, 1376, 2}, // iPad Pro 13" (M4)
		{1024, 1366, 2}, // iPad Pro 12.9" / iPad Air 13"
		{834, 1210, 2},  // iPad Pro 11" (M4)
		{834, 1194, 2},  // iPad Pro 11"
		{820, 1180, 2},  // iPad Air 10.9"/11" / iPad 10
		{834, 1112, 2},  // iPad Air 3 / iPad Pro 10.5"
		{810, 1080, 2},  // iPad 7/8/9
		{744, 1133, 2},  // iPad mini 6/7
		{768, 1024, 2},  // iPad mini 5 及更早
	}
	var list []appleSplashScreen
	for _, d := range iphones {
		list = append(list, appleSplashScreen{Width: d[0], Height: d[1], DPR: d[2]})
	}
	for _, d := range ipads {
		list = append(list,
			appleSplashScreen{Width: d[0], Height: d[1], DPR: d[2]},
			appleSplashScreen{Width: d[0], Height: d[1], DPR: d[2], Landscape: true})
	}
	return list
}()

// PixelSize 返回启动图的像素尺寸（横屏时宽高互换）
func (s appleSplashScreen) PixelSize() (int, int) {
	w, h := s.Width*s.DPR, s.Height*s.DPR
	if s.Landscape {
		return h, w
	}
	return w, h
}

// Href 返回启动图的站内地址
func (s appleSplashScreen) Href() string {
	w, h := s.PixelSize()
	return fmt.Sprintf("%sapple-splash-%dx%d.png", splashDir, w, h)
}

// Media 返回 apple-touch-startup-image 的媒体查询。iOS 横屏时 device-width/height 仍是竖屏值
func (s appleSplashScreen) Media() string {
	orientation := "portrait"
	if s.Landscape {
		orientation = "landscape"
	}
	return fmt.Sprintf("(device-width: %dpx) and (device-height: %dpx) and (-webkit-device-pixel-ratio: %d) and (orientation: %s)",
		s.Width, s.Height, s.DPR, orientation)
}

// splashIconSource 返回启动图中央图标的源文件：与 PWA 图标同源（自定义 PWA 图标优先，否则头像）；都没有时返回空串
func splashIconSource(appDir string, setting *domain.PwaSetting) string {
	candidates := []string{"avatar.png"}
	if setting.CustomIcon {
		candidates = []string{"pwa-icon.png", "avatar.png"}
	}
	for _, name := range candidates {
		p := filepath.Join(appDir, "images", name)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// RenderAppleSplash 生成 iOS 启动图到 buildDir/images/splash/。
// 图片按（背景色、图标内容、画法版本）缓存在用户缓存目录，输入不变时只做拷贝，不重新编码。
func (g *PwaGenerator) RenderAppleSplash(buildDir string, setting *domain.PwaSetting) error {
	bgHex := normalizeHexColor(setting.BackgroundColor, "#ffffff")
	iconPath := splashIconSource(g.appDir, setting)

	key := sha256.New()
	fmt.Fprintf(key, "v%s|%s|", splashVersion, bgHex)
	var icon image.Image
	if iconPath != "" {
		data, err := os.ReadFile(iconPath)
		if err == nil {
			key.Write(data)
			icon, err = loadImage(iconPath)
		}
		if err != nil {
			g.logger.Warn(fmt.Sprintf("读取启动图图标失败，只用背景色: %v", err))
			icon = nil
		}
	}
	cacheKey := fmt.Sprintf("%x", key.Sum(nil))[:16]

	cacheDir, err := splashCacheDir(cacheKey)
	if err != nil {
		return err
	}
	if !splashCacheComplete(cacheDir) {
		if err := renderSplashSet(cacheDir, parseHexColor(bgHex), icon); err != nil {
			return err
		}
	}

	outDir := filepath.Join(buildDir, filepath.FromSlash(strings.Trim(splashDir, "/")))
	if err := os.MkdirAll(outDir, 0755); err != nil {
		return fmt.Errorf("创建启动图目录失败: %w", err)
	}
	for _, s := range appleSplashScreens {
		name := filepath.Base(s.Href())
		if err := g.manifest.CopyFile(filepath.Join(cacheDir, name), filepath.Join(outDir, name)); err != nil {
			return fmt.Errorf("拷贝启动图 %s 失败: %w", name, err)
		}
	}
	g.logger.Info(fmt.Sprintf("✅ 已生成 iOS 启动图 %d 张", len(appleSplashScreens)))
	return nil
}

func splashCacheDir(key string) (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		base = os.TempDir()
	}
	dir := filepath.Join(base, "gridea-pro", "splash", key)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", fmt.Errorf("创建启动图缓存目录失败: %w", err)
	}
	return dir, nil
}

// splashCacheComplete 判断缓存目录里是否已有全部尺寸（每张都是先写临时文件再改名，存在即完整）
func splashCacheComplete(dir string) bool {
	for _, s := range appleSplashScreens {
		if _, err := os.Stat(filepath.Join(dir, filepath.Base(s.Href()))); err != nil {
			return false
		}
	}
	return true
}

// renderSplashSet 并发生成全部尺寸的启动图到 dir
func renderSplashSet(dir string, bg color.Color, icon image.Image) error {
	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		firstErr error
		sem      = make(chan struct{}, 4)
	)
	for _, s := range appleSplashScreens {
		wg.Add(1)
		sem <- struct{}{}
		go func(s appleSplashScreen) {
			defer wg.Done()
			defer func() { <-sem }()
			if err := writeSplash(filepath.Join(dir, filepath.Base(s.Href())), s, bg, icon); err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				mu.Unlock()
			}
		}(s)
	}
	wg.Wait()
	return firstErr
}

// drawSplash 画一张启动图：整张背景色，中央是圆角应用图标（与主屏幕图标同样的圆角）
func drawSplash(s appleSplashScreen, bg color.Color, icon image.Image) *image.NRGBA {
	w, h := s.PixelSize()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(bg), image.Point{}, draw.Src)
	if icon != nil {
		size := splashIconPoints * s.DPR
		rounded := applyRoundedCorners(resizeImage(icon, size, size), size)
		at := image.Pt((w-size)/2, (h-size)/2)
		draw.Draw(img, image.Rectangle{Min: at, Max: at.Add(image.Pt(size, size))}, rounded, image.Point{}, draw.Over)
	}
	return img
}

func writeSplash(path string, s appleSplashScreen, bg color.Color, icon image.Image) error {
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return fmt.Errorf("创建启动图失败: %w", err)
	}
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(f, drawSplash(s, bg, icon)); err != nil {
		f.Close()
		os.Remove(tmp)
		return fmt.Errorf("编码启动图失败: %w", err)
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

// normalizeHexColor 把 #rgb / #rrggbb（可省略 #）规范成小写 #rrggbb；不合法时返回 fallback
func normalizeHexColor(s, fallback string) string {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return fallback
	}
	for _, c := range s {
		if !strings.ContainsRune("0123456789abcdefABCDEF", c) {
			return fallback
		}
	}
	return "#" + strings.ToLower(s)
}
