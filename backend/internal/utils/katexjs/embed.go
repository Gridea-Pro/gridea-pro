// Package katexjs 内嵌 KaTeX 的 JavaScript 主文件，供后端服务端渲染使用。
//
// 当前版本：0.19.1（来自 npm registry 的 katex@0.19.1/dist/katex.min.js）。
// 升级流程：
//
//	curl -sL https://registry.npmjs.org/katex/-/katex-<版本>.tgz | tar -xz -C /tmp
//	cp /tmp/package/dist/katex.min.js backend/internal/utils/katexjs/katex.min.js
//	cp /tmp/package/LICENSE          backend/internal/utils/katexjs/LICENSE
//
// 升级后请同步 frontend/package.json 里 katex 的版本号（编辑器与发布页须同版本）。
// 发布页的 katex CSS 由 Version 驱动：engine 自动注入，或把主题自带的版本化 CDN 链接
// 对齐到此版本（0.18 起内部类名带 katex- 前缀，标记与 CSS 版本不一致会排版错乱）。
package katexjs

import _ "embed"

// Script 是 KaTeX 的完整 JS（已 minify），在 QuickJS 里 eval 后即可调用 katex.renderToString。
//
//go:embed katex.min.js
var Script string

// Version 是当前内嵌的 KaTeX 版本。
const Version = "0.19.1"
