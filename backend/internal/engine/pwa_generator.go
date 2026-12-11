package engine

import (
	"encoding/json"
	"fmt"
	"gridea-pro/backend/internal/domain"
	"log/slog"
	"path/filepath"
	"strings"
)

// PwaGenerator 生成 PWA 相关文件（manifest.json、sw.js、offline.html）
type PwaGenerator struct {
	appDir   string
	logger   *slog.Logger
	manifest *RenderManifest
}

func NewPwaGenerator(appDir string) *PwaGenerator {
	return &PwaGenerator{
		appDir: appDir,
		logger: slog.Default(),
	}
}

// SetManifest 设置渲染产物跟踪器
func (g *PwaGenerator) SetManifest(m *RenderManifest) {
	g.manifest = m
}

type manifestIcon struct {
	Src     string `json:"src"`
	Sizes   string `json:"sizes"`
	Type    string `json:"type"`
	Purpose string `json:"purpose,omitempty"`
}

type manifest struct {
	ID              string         `json:"id"`
	Name            string         `json:"name"`
	ShortName       string         `json:"short_name"`
	Description     string         `json:"description,omitempty"`
	Lang            string         `json:"lang,omitempty"`
	StartURL        string         `json:"start_url"`
	Scope           string         `json:"scope"`
	Display         string         `json:"display"`
	DisplayOverride []string       `json:"display_override,omitempty"`
	Orientation     string         `json:"orientation,omitempty"`
	BackgroundColor string         `json:"background_color"`
	ThemeColor      string         `json:"theme_color"`
	Categories      []string       `json:"categories,omitempty"`
	Icons           []manifestIcon `json:"icons,omitempty"`
}

// RenderManifest 生成 manifest.json
// language 从主题配置的站点语言获取
func (g *PwaGenerator) RenderManifest(buildDir string, setting *domain.PwaSetting, siteName, siteLanguage string) error {
	// 颜色不合法（如少一位的 #00000）时浏览器会忽略整个字段，这里退回默认值并提示
	themeColor := normalizeHexColor(setting.ThemeColor, "#ffffff")
	bgColor := normalizeHexColor(setting.BackgroundColor, "#ffffff")
	for _, c := range []struct{ label, value, used string }{
		{"主题色", setting.ThemeColor, themeColor},
		{"背景色", setting.BackgroundColor, bgColor},
	} {
		if c.value != "" && normalizeHexColor(c.value, "") == "" {
			g.logger.Warn(fmt.Sprintf("PWA %s %q 不是有效的颜色，已改用 %s", c.label, c.value, c.used))
		}
	}
	appName := setting.AppName
	if appName == "" {
		appName = siteName
	}
	shortName := setting.ShortName
	if shortName == "" {
		shortName = appName
	}
	orientation := setting.Orientation
	if orientation == "" {
		orientation = "any"
	}

	m := manifest{
		ID:              "/",
		Name:            appName,
		ShortName:       shortName,
		Description:     setting.Description,
		Lang:            siteLanguage,
		StartURL:        "/",
		Scope:           "/",
		Display:         "standalone",
		DisplayOverride: []string{"standalone", "minimal-ui"},
		Orientation:     orientation,
		BackgroundColor: bgColor,
		ThemeColor:      themeColor,
		Categories:      []string{"blog"},
	}

	// 图标处理：优先使用自定义 PWA 图标，否则从头像生成
	if setting.CustomIcon {
		// 从自定义 PWA 图标生成各尺寸
		bgParsed := parseHexColor(bgColor)
		icons, err := generateAllPwaIconsFromSource(g.appDir, buildDir, "pwa-icon.png", bgParsed)
		if err != nil {
			g.logger.Warn(fmt.Sprintf("从自定义图标生成 PWA 图标失败，尝试使用头像: %v", err))
			icons, err = generateAllPwaIcons(g.appDir, buildDir, bgParsed)
		}
		if err != nil {
			g.logger.Warn(fmt.Sprintf("生成 PWA 图标失败: %v", err))
		} else {
			g.appendIcons(&m, icons)
		}
	} else {
		// 从头像自动生成完整图标集（圆角 + maskable）
		bgParsed := parseHexColor(bgColor)
		icons, err := generateAllPwaIcons(g.appDir, buildDir, bgParsed)
		if err != nil {
			g.logger.Warn(fmt.Sprintf("从头像生成 PWA 图标失败: %v", err))
		} else {
			g.appendIcons(&m, icons)
		}
	}

	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("生成 manifest.json 失败: %w", err)
	}

	if err := g.manifest.WriteFile(filepath.Join(buildDir, "manifest.json"), data, 0644); err != nil {
		return fmt.Errorf("写入 manifest.json 失败: %w", err)
	}

	g.logger.Info("✅ 已生成 manifest.json")
	return nil
}

// appendIcons 向 manifest 添加完整图标集
func (g *PwaGenerator) appendIcons(m *manifest, icons *pwaIconSet) {
	// 圆角图标 (purpose: any)
	m.Icons = append(m.Icons,
		manifestIcon{Src: icons.Icon192, Sizes: "192x192", Type: "image/png", Purpose: "any"},
		manifestIcon{Src: icons.Icon512, Sizes: "512x512", Type: "image/png", Purpose: "any"},
	)
	// Maskable 图标 (purpose: maskable) — Android 自适应图标
	m.Icons = append(m.Icons,
		manifestIcon{Src: icons.Maskable192, Sizes: "192x192", Type: "image/png", Purpose: "maskable"},
		manifestIcon{Src: icons.Maskable512, Sizes: "512x512", Type: "image/png", Purpose: "maskable"},
	)
	g.logger.Info("✅ 已生成 PWA 图标集（圆角 + maskable）")
}

// serviceWorkerFile 是 sw.js 在站点里的路径。
const serviceWorkerFile = "sw.js"

// RenderServiceWorker 生成 sw.js。cacheVersion 应随站点内容变化、内容不变时保持不变：
// 版本一变，访客的静态资源缓存就整体作废；每次生成都变的话，没改内容的发布也会让 sw.js 不同，发布无法跳过。
func (g *PwaGenerator) RenderServiceWorker(buildDir, cacheVersion string) error {
	swContent := strings.Replace(serviceWorkerTemplate, "__CACHE_VERSION__", cacheVersion, 1)

	if err := g.manifest.WriteFile(filepath.Join(buildDir, serviceWorkerFile), []byte(swContent), 0644); err != nil {
		return fmt.Errorf("写入 sw.js 失败: %w", err)
	}

	g.logger.Info("✅ 已生成 sw.js")
	return nil
}

// serviceWorkerTemplate 是 sw.js 的内容，__CACHE_VERSION__ 在生成时替换为站点内容指纹。
//
// 页面（HTML）先等网络，但最多等 NETWORK_TIMEOUT：网络卡住时（手机刚解锁、代理还没连上）
// 先返回缓存里的页面，网络回来后在后台更新缓存。否则从主屏幕打开 PWA 会一直白屏到网络超时（可达几十秒）。
// 页面缓存跨版本保留，发布新版本后旧页面仍可兜底；静态资源缓存保留当前和上一版本，
// 当前版本没有的文件走网络，网络慢或失败时退回上一版本的同名文件。
const serviceWorkerTemplate = `// Gridea Pro PWA Service Worker
var VERSION = '__CACHE_VERSION__';
var STATIC_CACHE = 'gridea-static-' + VERSION;
var PAGE_CACHE = 'gridea-pages';
var OFFLINE_URL = '/offline.html';
var NETWORK_TIMEOUT = 2500;
var PAGE_CACHE_LIMIT = 100;

self.addEventListener('install', function (event) {
  event.waitUntil(
    caches.open(STATIC_CACHE).then(function (cache) {
      return cache.add(OFFLINE_URL);
    }).then(function () {
      return self.skipWaiting();
    })
  );
});

// 激活：只清理 Gridea 自己的旧缓存——页面缓存保留，静态缓存保留当前和上一版本
// （旧版 sw.js 的缓存名是 gridea-v<时间>，同样按静态缓存处理）
self.addEventListener('activate', function (event) {
  event.waitUntil(
    caches.keys().then(function (names) {
      var statics = names.filter(function (name) {
        return /^gridea-(static-|v)\d+$/.test(name);
      }).sort(function (a, b) {
        return versionOf(b) - versionOf(a);
      });
      var keep = [PAGE_CACHE, STATIC_CACHE];
      for (var i = 0; i < statics.length; i++) {
        if (statics[i] !== STATIC_CACHE) { keep.push(statics[i]); break; }
      }
      return Promise.all(names.filter(function (name) {
        return name.indexOf('gridea-') === 0 && keep.indexOf(name) === -1;
      }).map(function (name) {
        return caches.delete(name);
      }));
    }).then(function () {
      // 导航预加载：Service Worker 启动的同时就发出页面请求，省掉启动耗时
      if (self.registration.navigationPreload) {
        return self.registration.navigationPreload.enable();
      }
    }).then(function () {
      return self.clients.claim();
    })
  );
});

self.addEventListener('fetch', function (event) {
  var request = event.request;

  if (request.method !== 'GET') return;
  if (!request.url.startsWith(self.location.origin)) return;

  if (request.mode === 'navigate') {
    event.respondWith(handlePage(event));
    return;
  }
  if (isStaticAsset(request.url)) {
    event.respondWith(handleStatic(event));
  }
});

function handlePage(event) {
  var request = event.request;
  var network = Promise.resolve(event.preloadResponse).then(function (preloaded) {
    return preloaded || fetch(request);
  }).then(function (response) {
    if (response.ok) {
      var copy = response.clone();
      caches.open(PAGE_CACHE).then(function (cache) {
        return cache.put(request, copy).then(function () {
          return trimCache(cache, PAGE_CACHE_LIMIT);
        });
      });
    }
    return response;
  });
  event.waitUntil(network.catch(function () {}));

  function cached() {
    return caches.match(request);
  }
  return raceNetwork(network, cached, function () {
    return cached().then(function (hit) {
      return hit || caches.match(OFFLINE_URL);
    });
  });
}

function handleStatic(event) {
  var request = event.request;
  return caches.open(STATIC_CACHE).then(function (cache) {
    return cache.match(request).then(function (hit) {
      if (hit) return hit;
      var network = fetch(request).then(function (response) {
        if (response.ok) {
          cache.put(request, response.clone());
        }
        return response;
      });
      event.waitUntil(network.catch(function () {}));
      // caches.match 会查所有缓存，即上一版本缓存里的同名文件
      function older() {
        return caches.match(request);
      }
      return raceNetwork(network, older, older);
    });
  });
}

// 网络在 NETWORK_TIMEOUT 内返回就用网络结果；超时后 fallback() 有结果就先用它，没有就继续等网络；
// 网络失败时用 onError() 的结果，它也没有就把网络错误抛给浏览器
function raceNetwork(network, fallback, onError) {
  return new Promise(function (resolve, reject) {
    var settled = false;
    function finish(response) {
      if (settled || !response) return;
      settled = true;
      clearTimeout(timer);
      resolve(response);
    }
    var timer = setTimeout(function () {
      fallback().then(finish, function () {});
    }, NETWORK_TIMEOUT);
    network.then(finish, function (err) {
      clearTimeout(timer);
      if (settled) return;
      onError().then(function (response) {
        if (response) finish(response);
        else { settled = true; reject(err); }
      }, function () {
        settled = true;
        reject(err);
      });
    });
  });
}

function trimCache(cache, limit) {
  return cache.keys().then(function (keys) {
    if (keys.length <= limit) return;
    return Promise.all(keys.slice(0, keys.length - limit).map(function (key) {
      return cache.delete(key);
    }));
  });
}

function versionOf(name) {
  return parseInt(name.replace(/^\D+/, ''), 10) || 0;
}

function isStaticAsset(url) {
  return /\.(css|js|png|jpg|jpeg|gif|svg|webp|ico|woff|woff2|ttf|eot|json)(\?.*)?$/i.test(url);
}
`

// RenderOfflinePage 生成离线回退页面
func (g *PwaGenerator) RenderOfflinePage(buildDir string, siteName, themeColor string) error {
	if themeColor == "" {
		themeColor = "#6366f1"
	}

	html := fmt.Sprintf(`<!DOCTYPE html>
<html lang="zh">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>%s - 离线</title>
<style>
*{margin:0;padding:0;box-sizing:border-box}
body{font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,sans-serif;display:flex;align-items:center;justify-content:center;min-height:100vh;background:#f9fafb;color:#374151;text-align:center;padding:2rem}
.container{max-width:400px}
.icon{font-size:4rem;margin-bottom:1.5rem;opacity:.6}
h1{font-size:1.5rem;font-weight:600;margin-bottom:.75rem}
p{color:#6b7280;line-height:1.6;margin-bottom:2rem}
button{background:%s;color:#fff;border:none;padding:.75rem 2rem;border-radius:2rem;font-size:.9rem;cursor:pointer;transition:opacity .2s}
button:hover{opacity:.85}
</style>
</head>
<body>
<div class="container">
<div class="icon">📡</div>
<h1>当前无法连接网络</h1>
<p>请检查你的网络连接后重试。已访问过的页面可能仍然可用。</p>
<button onclick="location.reload()">重新加载</button>
</div>
</body>
</html>`, escapeAttr(siteName), escapeAttr(themeColor))

	if err := g.manifest.WriteFile(filepath.Join(buildDir, "offline.html"), []byte(html), 0644); err != nil {
		return fmt.Errorf("写入 offline.html 失败: %w", err)
	}

	g.logger.Info("✅ 已生成 offline.html")
	return nil
}
