package boot

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"gridea-pro/backend/internal/app"
	"gridea-pro/backend/internal/config"
	"gridea-pro/backend/internal/facade"
	"gridea-pro/backend/internal/lifecycle"
	"gridea-pro/backend/internal/localfileauth"
	versionpkg "gridea-pro/backend/internal/version"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

var appCtx context.Context

// 菜单重建所需的包级引用
var (
	menuApplication  *app.App
	menuAboutHandler func(*menu.CallbackData)
	menuQuitHandler  func(*menu.CallbackData)
	menuAppDir       string
)

// NewFileServerMiddleware 为 webview 提供两类本地文件：
//   - /post-images/<name>：文章图片，限定在 <站点>/post-images 目录内；
//   - /local-file?path=<绝对路径>：配置里的头像/特色图/主题资源等图片，只放行站点目录内的文件，
//     或用户经文件对话框主动选择并授权过的站点外文件（localfileauth）。
//
// 站点内文件一律经 os.Root 读取：由系统保证 ../ 与指向目录外的符号链接都出不去（与构建时跳过
// 主题符号链接的约定一致）。威胁模型是 webview 内的 XSS 借这两个入口外传本机文件。
func NewFileServerMiddleware(rootPath string) func(http.Handler) http.Handler {
	cleanRoot := filepath.Clean(rootPath)
	postImagesDir := filepath.Join(cleanRoot, "post-images")

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if name, ok := strings.CutPrefix(r.URL.Path, "/post-images/"); ok {
				setLocalFileSecurityHeaders(w)
				serveFromRoot(w, r, postImagesDir, filepath.FromSlash(name))
				return
			}

			if r.URL.Path != "/local-file" {
				next.ServeHTTP(w, r)
				return
			}

			requestedPath := r.URL.Query().Get("path")
			if requestedPath == "" {
				http.Error(w, "Missing path parameter", http.StatusBadRequest)
				return
			}
			absRequestedPath, err := filepath.Abs(requestedPath)
			if err != nil {
				http.Error(w, "Invalid file path", http.StatusBadRequest)
				return
			}

			// 只允许常见图片扩展名：即使路径校验有疏漏，也读不到配置、密钥等非图片文件。
			if !isServableImageExt(absRequestedPath) {
				http.Error(w, "Forbidden file type", http.StatusForbidden)
				return
			}
			setLocalFileSecurityHeaders(w)

			if rel, err := filepath.Rel(cleanRoot, absRequestedPath); err == nil && filepath.IsLocal(rel) {
				serveFromRoot(w, r, cleanRoot, rel)
				return
			}

			// 站点外：只有经 OpenImageDialog 等主动选择入口授权过的文件可读。
			f, err := localfileauth.Open(absRequestedPath)
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) {
					http.Error(w, "File not found", http.StatusNotFound)
				} else {
					http.Error(w, "Forbidden path", http.StatusForbidden)
				}
				return
			}
			defer func() { _ = f.Close() }()
			serveOpenedFile(w, r, f)
		})
	}
}

// setLocalFileSecurityHeaders：SVG 可内嵌脚本，若被直接导航/加载为文档会在应用同源执行。
// CSP 禁掉脚本与插件，不影响 <img> 内联预览。
func setLocalFileSecurityHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src 'self' data:; style-src 'unsafe-inline'; sandbox")
	w.Header().Set("X-Content-Type-Options", "nosniff")
}

func isServableImageExt(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".svg", ".ico", ".avif", ".tiff", ".tif":
		return true
	}
	return false
}

// serveFromRoot 在 dir 内打开相对路径 name 并返回。越界（../、绝对路径、指向外部的符号链接）
// 由 os.Root 拒绝，返回 403；不存在返回 404。
func serveFromRoot(w http.ResponseWriter, r *http.Request, dir, name string) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		http.Error(w, "File not found", http.StatusNotFound)
		return
	}
	defer func() { _ = root.Close() }()

	f, err := root.Open(name)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			http.Error(w, "File not found", http.StatusNotFound)
		} else {
			http.Error(w, "Forbidden path", http.StatusForbidden)
		}
		return
	}
	defer func() { _ = f.Close() }()
	serveOpenedFile(w, r, f)
}

func serveOpenedFile(w http.ResponseWriter, r *http.Request, f *os.File) {
	info, err := f.Stat()
	if err != nil {
		http.Error(w, "Error accessing file", http.StatusInternalServerError)
		return
	}
	if info.IsDir() {
		http.Error(w, "Cannot serve directories", http.StatusForbidden)
		return
	}
	http.ServeContent(w, r, info.Name(), info.ModTime(), f)
}

// openInOS 使用系统默认程序打开文件或文件夹（跨平台）
func openInOS(path string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", path)
	case "linux":
		cmd = exec.Command("xdg-open", path)
	case "windows":
		cmd = exec.Command("explorer", path)
	default:
		log.Printf("Unsupported OS for open: %s", runtime.GOOS)
		return
	}
	if err := cmd.Start(); err != nil {
		log.Printf("Failed to open path %s: %v", path, err)
	}
}

// openInTerminal 在系统终端中打开指定目录（跨平台）
func openInTerminal(path string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", "-a", "Terminal", path)
	case "linux":
		// 尝试常见的 Linux 终端模拟器
		cmd = exec.Command("x-terminal-emulator", "--working-directory", path)
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", "cmd", "/k", "cd", "/d", path)
	default:
		log.Printf("Unsupported OS for terminal: %s", runtime.GOOS)
		return
	}
	if err := cmd.Start(); err != nil {
		log.Printf("Failed to open terminal at %s: %v", path, err)
	}
}

func Run(assets embed.FS, version string, trayIcons TrayIcons) {
	// 把 main 侧 ldflags 注入的版本号写入 version 包，作为全局唯一真源
	// （main 无法直接导入 internal/version，所以由 boot 做桥接）
	if version != "" {
		versionpkg.Version = version
	}

	// 初始化 ConfigManager
	configManager, err := config.NewConfigManager()
	if err != nil {
		log.Printf("Warning: Failed to initialize config manager: %v", err)
	}

	// 初始化路径：多站点模式，优先从 Sites 列表找活跃站点
	var appDir string
	home, _ := os.UserHomeDir()
	defaultPath := filepath.Join(home, "Documents", "Gridea Pro")

	if configManager != nil {
		// 迁移旧配置 / 确保 Sites 列表存在
		sites, migrateErr := configManager.MigrateToSites(defaultPath)
		if migrateErr != nil {
			log.Printf("Warning: Failed to migrate sites: %v", migrateErr)
		}
		// 从 Sites 列表找活跃站点
		for _, s := range sites {
			if s.Active {
				if _, err := os.Stat(s.Path); err == nil {
					appDir = s.Path
				}
				break
			}
		}
	}

	// 兜底：使用默认路径
	if appDir == "" {
		appDir = defaultPath
	}

	// 在初始化 Services 前先确保站点脚手架落盘：
	// NewAppServices 会立即读取 tags.json / categories.json 做重复审计，若在 InitSite 之前执行，
	// 全新目录尚未拷贝默认文件，仓库会把空列表缓存为 loaded=true，导致首次启动读不到默认数据。
	preInitSite(assets, appDir)

	// 初始化 Services (Facade)
	services := facade.NewAppServices(appDir, assets)

	application := app.NewApp(appDir, services, version)

	// Capture context for safe shutdown
	quitHandler := func(_ *menu.CallbackData) {
		if appCtx != nil {
			lifecycle.RequestQuit(appCtx)
		} else {
			log.Println("Context missing, performing force exit")
			os.Exit(0)
		}
	}

	aboutHandler := func(_ *menu.CallbackData) {
		if appCtx != nil {
			_, _ = wailsRuntime.MessageDialog(appCtx, wailsRuntime.MessageDialogOptions{
				Type:    wailsRuntime.InfoDialog,
				Title:   T("app.about"),
				Message: "Gridea Pro\nVersion " + version + "\nCopyright © 2026 Gridea Pro",
			})
		}
	}

	// 保存菜单构建参数，用于运行时重建
	menuApplication = application
	menuAboutHandler = aboutHandler
	menuQuitHandler = quitHandler
	menuAppDir = appDir

	// Windows/Linux 使用 Frameless 窗口，前端自绘窗口控制按钮
	// macOS 保持原生标题栏 + 交通灯按钮
	frameless := runtime.GOOS != "darwin"

	var appMenu *menu.Menu
	if !frameless {
		// 仅 macOS 构建原生菜单
		appMenu = buildMenu(application, aboutHandler, quitHandler, appDir)
	}

	// Create application with options
	err = wails.Run(&options.App{
		Title:     "Gridea Pro",
		Width:     1280,
		Height:    800,
		Frameless: frameless,
		AssetServer: &assetserver.Options{
			Assets:     assets,
			Middleware: NewFileServerMiddleware(appDir), // Inject secure middleware
		},
		BackgroundColour: initialBackground(),
		// macOS 上窗口必须随启动一起显示：先隐藏、等页面就绪再显示的话，程序在无窗口期间会被系统
		// 交还前台给之前的程序，新版 macOS 又不允许程序自己抢回前台，窗口就落在别的程序后面。
		// 首帧主题由 index.html 内联脚本处理，窗口底色按系统明暗设置，避免显示瞬间闪白。
		// Windows / Linux 仍先隐藏，由前端挂载后或 OnDomReady 显示。
		StartHidden: frameless,
		// 关闭窗口不退出程序，正在进行的部署不受影响：
		// macOS 按惯例隐藏程序，留在程序坞里，点图标即恢复；⌘Q 和菜单「退出」才真正退出。
		// Windows / Linux 收进托盘（beforeClose），托盘菜单「退出」才真正退出；托盘不可见时照常退出。
		HideWindowOnClose:  !frameless,
		OnBeforeClose:      beforeClose,
		SingleInstanceLock: singleInstanceLock(frameless),
		OnStartup: func(ctx context.Context) {
			appCtx = ctx // Capture context

			// 前端可能在 Startup 期间就发出这些事件（Wails 在各平台都是 OnStartup 与页面加载并行），
			// 监听必须先于耗时的 Startup 注册，否则事件会被静默丢弃。

			// 前端未被 ErrorBoundary 消化的错误在此汇总，便于用户反馈时从应用日志取证
			wailsRuntime.EventsOn(ctx, "renderer-error", func(optionalData ...interface{}) {
				if len(optionalData) > 0 {
					log.Printf("[renderer-error] %v", optionalData[0])
				}
			})

			// 前端语言切换：macOS 重建原生菜单，Windows / Linux 更新托盘菜单
			wailsRuntime.EventsOn(ctx, "app:change-locale", func(optionalData ...interface{}) {
				if len(optionalData) == 0 {
					return
				}
				locale, ok := optionalData[0].(string)
				if !ok {
					return
				}
				SetLocale(locale)
				if frameless {
					refreshTrayLabels()
					return
				}
				newMenu := buildMenu(menuApplication, menuAboutHandler, menuQuitHandler, menuAppDir)
				wailsRuntime.MenuSetApplicationMenu(ctx, newMenu)
				wailsRuntime.MenuUpdateApplicationMenu(ctx)
			})

			startTray(ctx, trayIcons)

			services.Startup(ctx)
			application.Startup(ctx)
		},
		// StartHidden 下窗口需显式显示。前端 safeWindowShow 受 Wails 运行时注入时序影响，
		// 挂载时机早于运行时就绪时会跳过显示，导致主窗口永久隐藏（#102）。
		// OnDomReady 在运行时注入完成后才触发，在此兜底显示一次，消除该竞态。
		OnDomReady: func(ctx context.Context) {
			wailsRuntime.WindowShow(ctx)
		},
		OnShutdown: func(ctx context.Context) {
			stopTray()
			application.Shutdown(ctx)
		},
		Menu: appMenu,
		Bind: []interface{}{
			application,
			services.Category,
			services.Post,
			services.Menu,
			services.Link,
			services.Tag,
			services.Deploy,
			services.Theme,
			services.Renderer,
			services.Setting,
			services.Memo,
			services.Comment,
			services.Preview,
			services.SeoSetting,
			services.CdnSetting,
			services.CdnUpload,
			services.PwaSetting,
			services.AI,
			services.OAuth,
			services.ImageHosting,
			services.ImageOptimizeSetting,
			services.Update,
		},
		Windows: &windows.Options{
			WebviewIsTransparent:              false,
			WindowIsTranslucent:               false,
			DisableFramelessWindowDecorations: false,
			Theme:                             windows.SystemDefault,
		},
		Mac: &mac.Options{
			TitleBar:             mac.TitleBarHiddenInset(),
			WebviewIsTransparent: true,
			WindowIsTranslucent:  true,
		},
	})

	if err != nil {
		fmt.Printf("Error during application run: %v\n", err)
	}
}

// emitEvent 安全地向前端发送事件
// initialBackground 返回网页绘制前的窗口底色：macOS 深色模式下用深色，避免启动瞬间闪白。
// 颜色接近 tokens.css 中深色主题的 --background。
func initialBackground() *options.RGBA {
	if runtime.GOOS != "darwin" {
		return &options.RGBA{R: 255, G: 255, B: 255, A: 1}
	}
	if out, err := exec.Command("defaults", "read", "-g", "AppleInterfaceStyle").Output(); err == nil &&
		strings.TrimSpace(string(out)) == "Dark" {
		return &options.RGBA{R: 27, G: 27, B: 29, A: 255}
	}
	return &options.RGBA{R: 255, G: 255, B: 255, A: 255}
}

func emitEvent(event string, data ...interface{}) {
	if appCtx != nil {
		wailsRuntime.EventsEmit(appCtx, event, data...)
	}
}

// buildMenu creates the full application menu.
func buildMenu(
	application *app.App,
	aboutHandler func(*menu.CallbackData),
	quitHandler func(*menu.CallbackData),
	appDir string,
) *menu.Menu {
	appMenu := menu.NewMenu()

	// ─────────────────────────────────────────────
	// 1. 应用主菜单 (macOS only: "Gridea Pro")
	// ─────────────────────────────────────────────
	if runtime.GOOS == "darwin" {
		appSubMenu := appMenu.AddSubmenu("Gridea Pro")

		appSubMenu.AddText(T("app.about"), nil, aboutHandler)
		appSubMenu.AddSeparator()

		// Cmd+, 交给前端按编辑状态分发，保留富文本的下标快捷键。
		appSubMenu.AddText(T("app.preferences"), nil, func(_ *menu.CallbackData) {
			application.ShowPreferences()
		})

		appSubMenu.AddText(T("app.checkUpdate"), nil, func(_ *menu.CallbackData) {
			emitEvent("menu:check-update")
		})
		appSubMenu.AddSeparator()

		appSubMenu.AddText(T("app.hide"), keys.CmdOrCtrl("h"), func(_ *menu.CallbackData) {
			if appCtx != nil {
				wailsRuntime.Hide(appCtx)
			}
		})
		appSubMenu.AddText(T("app.hideOthers"), nil, nil)
		appSubMenu.AddText(T("app.showAll"), nil, func(_ *menu.CallbackData) {
			if appCtx != nil {
				wailsRuntime.Show(appCtx)
			}
		})
		appSubMenu.AddSeparator()
		appSubMenu.AddText(T("app.quit"), keys.CmdOrCtrl("q"), quitHandler)
	}

	// ─────────────────────────────────────────────
	// 2. 文件 (File)
	// ─────────────────────────────────────────────
	fileMenu := appMenu.AddSubmenu(T("file"))

	fileMenu.AddText(T("file.newPost"), keys.CmdOrCtrl("n"), func(_ *menu.CallbackData) {
		emitEvent("menu:new-post")
	})
	fileMenu.AddText(T("file.newPage"), keys.Combo("n", keys.CmdOrCtrlKey, keys.ShiftKey), func(_ *menu.CallbackData) {
		emitEvent("menu:new-page")
	})
	fileMenu.AddSeparator()

	fileMenu.AddText(T("file.openSite"), keys.CmdOrCtrl("o"), func(_ *menu.CallbackData) {
		openInOS(appDir)
	})
	fileMenu.AddText(T("file.openTerminal"), nil, func(_ *menu.CallbackData) {
		openInTerminal(appDir)
	})
	fileMenu.AddSeparator()

	fileMenu.AddText(T("file.save"), keys.CmdOrCtrl("s"), func(_ *menu.CallbackData) {
		emitEvent("menu:save")
	})
	fileMenu.AddSeparator()

	fileMenu.AddText(T("file.import"), nil, func(_ *menu.CallbackData) {
		emitEvent("menu:import")
	})
	fileMenu.AddText(T("file.export"), nil, func(_ *menu.CallbackData) {
		emitEvent("menu:export")
	})

	// Windows/Linux: 在文件菜单中也放置首选项和退出
	if runtime.GOOS != "darwin" {
		fileMenu.AddSeparator()
		fileMenu.AddText(T("app.preferences"), keys.CmdOrCtrl(","), func(_ *menu.CallbackData) {
			application.ShowPreferences()
		})
		fileMenu.AddSeparator()
		fileMenu.AddText(T("app.quit"), keys.CmdOrCtrl("q"), quitHandler)
	}

	// ─────────────────────────────────────────────
	// 3. 编辑 (Edit)
	// ─────────────────────────────────────────────
	if runtime.GOOS == "darwin" {
		// macOS: 必须使用原生 Edit 菜单，否则 WKWebView 的 Cut/Copy/Paste 无法工作
		appMenu.Append(menu.EditMenu())
	} else {
		// Windows/Linux: WebView2/WebKit2GTK 原生处理 Ctrl+C/V
		// 注：Tiptap 编辑器无内置查找/替换，故不再提供 Find/Replace 菜单项——
		// 保留会让用户按 Cmd+F 却毫无反应，反成体验缺陷。仅保留已实现的「复制 HTML」。
		editMenu := appMenu.AddSubmenu(T("edit"))
		editMenu.AddText(T("edit.copyHTML"), nil, func(_ *menu.CallbackData) {
			emitEvent("menu:copy-html")
		})
	}

	// ─────────────────────────────────────────────
	// 4. 视图 (View)
	// ─────────────────────────────────────────────
	viewMenu := appMenu.AddSubmenu(T("view"))

	if runtime.GOOS == "darwin" {
		// macOS: CopyHTML 放入 View 菜单（原生 Edit 菜单无法自定义）。
		// Find/Replace 已移除——Tiptap 无内置查找替换，保留只会让 Cmd+F 无响应误导用户。
		viewMenu.AddText(T("edit.copyHTML"), nil, func(_ *menu.CallbackData) {
			emitEvent("menu:copy-html")
		})
		viewMenu.AddSeparator()
	}

	// Cmd+B 与富文本/源码编辑器的加粗快捷键冲突，改为行业通用的 Cmd+\
	viewMenu.AddText(T("view.toggleSidebar"), keys.CmdOrCtrl("\\"), func(_ *menu.CallbackData) {
		emitEvent("menu:toggle-sidebar")
	})
	viewMenu.AddText(T("view.togglePreview"), keys.CmdOrCtrl("p"), func(_ *menu.CallbackData) {
		emitEvent("menu:toggle-preview")
	})
	viewMenu.AddSeparator()

	viewMenu.AddText(T("view.actualSize"), keys.CmdOrCtrl("0"), func(_ *menu.CallbackData) {
		emitEvent("menu:zoom-reset")
	})
	viewMenu.AddText(T("view.zoomIn"), keys.CmdOrCtrl("="), func(_ *menu.CallbackData) {
		emitEvent("menu:zoom-in")
	})
	viewMenu.AddText(T("view.zoomOut"), keys.CmdOrCtrl("-"), func(_ *menu.CallbackData) {
		emitEvent("menu:zoom-out")
	})
	viewMenu.AddSeparator()

	if runtime.GOOS == "darwin" {
		viewMenu.AddText(T("view.fullscreen"), keys.Combo("f", keys.CmdOrCtrlKey, keys.ControlKey), func(_ *menu.CallbackData) {
			if appCtx != nil {
				wailsRuntime.WindowFullscreen(appCtx)
			}
		})
	} else {
		viewMenu.AddText(T("view.fullscreen"), keys.Key("F11"), func(_ *menu.CallbackData) {
			if appCtx != nil {
				wailsRuntime.WindowFullscreen(appCtx)
			}
		})
	}
	viewMenu.AddSeparator()

	viewMenu.AddText(T("view.devTools"), keys.Combo("i", keys.CmdOrCtrlKey, keys.OptionOrAltKey), func(_ *menu.CallbackData) {
		emitEvent("menu:dev-tools")
	})

	// ─────────────────────────────────────────────
	// 5. 主题 (Theme)
	// ─────────────────────────────────────────────
	themeMenu := appMenu.AddSubmenu(T("theme"))

	themeMenu.AddText(T("theme.settings"), nil, func(_ *menu.CallbackData) {
		emitEvent("menu:navigate", "/theme")
	})
	themeMenu.AddText(T("theme.refresh"), nil, func(_ *menu.CallbackData) {
		emitEvent("menu:refresh-themes")
	})
	themeMenu.AddSeparator()

	themeMenu.AddText(T("theme.openDir"), nil, func(_ *menu.CallbackData) {
		themesDir := filepath.Join(appDir, "themes")
		openInOS(themesDir)
	})

	// ─────────────────────────────────────────────
	// 6. 站点 (Site) — 核心特色菜单
	// ─────────────────────────────────────────────
	siteMenu := appMenu.AddSubmenu(T("site"))

	siteMenu.AddText(T("site.preview"), keys.CmdOrCtrl("r"), func(_ *menu.CallbackData) {
		emitEvent("preview-site") // 复用已有事件
	})
	// 使用 Cmd+Shift+D 避免写作时误触 Cmd+D 触发全站部署
	siteMenu.AddText(T("site.deploy"), keys.Combo("d", keys.CmdOrCtrlKey, keys.ShiftKey), func(_ *menu.CallbackData) {
		emitEvent("publish-site") // 复用已有事件
	})
	siteMenu.AddSeparator()

	siteMenu.AddText(T("site.clearCache"), nil, func(_ *menu.CallbackData) {
		outputDir := filepath.Join(appDir, "output")
		if err := os.RemoveAll(outputDir); err != nil {
			log.Printf("Failed to clear cache: %v", err)
			emitEvent("app:toast", map[string]interface{}{
				"message":  T("toast.cacheClearFail") + err.Error(),
				"type":     "error",
				"duration": 3000,
			})
		} else {
			// 重新创建 output 目录
			_ = os.MkdirAll(outputDir, 0755)
			emitEvent("app:toast", map[string]interface{}{
				"message":  T("toast.cacheClearSuccess"),
				"type":     "success",
				"duration": 3000,
			})
		}
	})

	siteMenu.AddText(T("site.openOutput"), nil, func(_ *menu.CallbackData) {
		outputDir := filepath.Join(appDir, "output")
		_ = os.MkdirAll(outputDir, 0755) // 确保目录存在
		openInOS(outputDir)
	})

	// ─────────────────────────────────────────────
	// 7. 窗口 (Window) — 手动构建以支持多语言
	// ─────────────────────────────────────────────
	windowMenu := appMenu.AddSubmenu(T("window"))

	windowMenu.AddText(T("window.minimize"), keys.CmdOrCtrl("m"), func(_ *menu.CallbackData) {
		if appCtx != nil {
			wailsRuntime.WindowMinimise(appCtx)
		}
	})
	windowMenu.AddText(T("window.zoom"), nil, func(_ *menu.CallbackData) {
		if appCtx != nil {
			wailsRuntime.WindowMaximise(appCtx)
		}
	})
	windowMenu.AddSeparator()
	windowMenu.AddText(T("window.close"), keys.CmdOrCtrl("w"), func(_ *menu.CallbackData) {
		if appCtx != nil {
			wailsRuntime.Hide(appCtx)
		}
	})
	windowMenu.AddSeparator()
	windowMenu.AddText(T("window.front"), nil, func(_ *menu.CallbackData) {
		if appCtx != nil {
			wailsRuntime.WindowSetAlwaysOnTop(appCtx, true)
			wailsRuntime.WindowSetAlwaysOnTop(appCtx, false)
		}
	})

	// ─────────────────────────────────────────────
	// 8. 帮助 (Help)
	// ─────────────────────────────────────────────
	helpMenu := appMenu.AddSubmenu(T("help"))

	helpMenu.AddText(T("help.docs"), nil, func(_ *menu.CallbackData) {
		if appCtx != nil {
			wailsRuntime.BrowserOpenURL(appCtx, "https://gridea.pro")
		}
	})
	helpMenu.AddText(T("help.feedback"), nil, func(_ *menu.CallbackData) {
		if appCtx != nil {
			wailsRuntime.BrowserOpenURL(appCtx, "https://github.com/Gridea-Pro/gridea-pro/issues")
		}
	})
	helpMenu.AddSeparator()

	helpMenu.AddText(T("help.viewLogs"), nil, func(_ *menu.CallbackData) {
		configDir, err := os.UserConfigDir()
		if err != nil {
			return
		}
		logDir := filepath.Join(configDir, config.AppName)
		if _, err := os.Stat(logDir); os.IsNotExist(err) {
			_ = os.MkdirAll(logDir, 0755)
		}
		// 再次检查，确保目录存在（或已被创建）
		if _, err := os.Stat(logDir); err == nil {
			openInOS(logDir)
		} else {
			// Fallback: 如果创建失败，打开 appDir
			openInOS(appDir)
		}
	})

	// Windows/Linux: 在帮助菜单中也放置"关于"
	if runtime.GOOS != "darwin" {
		helpMenu.AddSeparator()
		helpMenu.AddText(T("app.about"), nil, aboutHandler)
	}

	return appMenu
}
