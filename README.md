<p align="center">
  <img src="build/appicon.png" alt="Gridea Pro 应用图标" width="100">
</p>

<h1 align="center">Gridea Pro：开源的桌面端静态博客写作客户端</h1>

<p align="center">
  用 Markdown 写作，一键发布到 GitHub Pages、Vercel、Netlify —— 像用 Notion 一样写博客。
</p>

<p align="center">
  <a href="https://github.com/Gridea-Pro/gridea-pro/releases/latest"><img src="https://img.shields.io/github/v/release/Gridea-Pro/gridea-pro?color=brightgreen&label=release" alt="最新版本"></a>
  <a href="https://github.com/Gridea-Pro/gridea-pro/releases"><img src="https://img.shields.io/github/downloads/Gridea-Pro/gridea-pro/total?label=downloads&color=orange" alt="下载次数"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-GPL--3.0-blue.svg" alt="GPL-3.0 协议"></a>
  <img src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-lightgrey.svg" alt="支持 macOS、Windows、Linux">
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/Gridea-Pro/gridea-pro?color=00ADD8" alt="Go 版本"></a>
</p>

<p align="center">
  <a href="https://gridea.pro/"><b>官网</b></a> ·
  <a href="https://gridea.pro/download/">下载</a> ·
  <a href="https://gridea.pro/docs/">使用文档</a> ·
  <a href="https://gridea.pro/themes/">主题画廊</a> ·
  <a href="https://gridea.pro/changelog/">更新日志</a> ·
  <a href="#常见问题">常见问题</a> ·
  <a href="README-en.md">English</a>
</p>

---

**Gridea Pro** 是一款开源、免费、跨平台的桌面端静态博客写作客户端，支持 macOS、Windows 与 Linux。它由 [Eliauk](https://are.ink/)（GitHub：[@Tespera](https://github.com/Tespera)）创建并主导维护，社区贡献者共同参与。Gridea Pro 基于 Go、Wails 与 Vue 3 从零重写了自 2022 年起停止维护的开源博客客户端 [Gridea](https://github.com/getgridea/gridea)（原作者 [EryouHao](https://github.com/EryouHao)），兼容 Gridea 的站点数据与主题，以 GPL-3.0 协议开源。

> [!NOTE]
> **Gridea Pro 与 Gridea 的关系**：Gridea（GitHub 10k+ Star）在 2022 年 5 月发布 v0.9.3 后停止更新。Gridea Pro 是对它的从零重写，独立开发，并非 Gridea 原团队出品。原有 Gridea 用户可以直接迁移，站点数据与主题保持兼容，详见[从 Gridea 迁移](#从-gridea-迁移)。感谢原作者 EryouHao 创造了 Gridea，帮助无数人建立了自己的博客。

示例站点：Gridea Pro 作者博客 [述尔（are.ink）](https://are.ink/) 即由 Gridea Pro 生成与发布。

## 软件截图

<p align="center">
  <img src="images/showcase-hero.png" alt="Gridea Pro 主界面：左侧为文章列表，右侧为所见即所得编辑器" width="100%">
</p>

<p align="center">
  <img src="images/showcase-features.png" alt="Gridea Pro 功能界面：闪念、主题、评论、分类、标签、友链" width="100%">
</p>

## 为什么选择 Gridea Pro

Hugo、Hexo、Jekyll 都是优秀的静态网站生成器，但它们面向开发者：需要安装运行环境、使用命令行、编辑配置文件并自行配置部署流程。Publii 同样是桌面客户端，侧重可视化编辑与多站点管理。Gridea Pro 的取舍是：**下载即用，写作、主题配置与发布都在图形界面里完成，同时内置 AI 能力，并照顾中文写作者的使用习惯。**

| | **Gridea Pro** | Publii | Hugo | Hexo | Jekyll |
|---|:---:|:---:|:---:|:---:|:---:|
| 🧭 形态 | **桌面客户端** | 桌面客户端 | 命令行 | 命令行 | 命令行 |
| ⚙️ 运行环境 | **下载即用** | 下载即用 | 单个可执行文件 | Node.js | Ruby |
| ✍️ 编辑器 | **所见即所得 + Markdown 源码** | 可视化 / 区块 / Markdown | 外部编辑器 | 外部编辑器 | 外部编辑器 |
| 🎨 主题设置 | **应用内表单** | 应用内表单 | 配置文件 | 配置文件 | 配置文件 |
| 🧩 模板引擎 | **Jinja2 / Go / EJS** | Handlebars | Go Templates | EJS / Nunjucks 等 | Liquid |
| 🚀 发布 | **✅ 一键，多平台同时** | ✅ 一键 | 命令行 / CI | 命令行 / CI | 命令行 / CI |
| 💬 闪念与评论管理 | **✅** | — | — | — | — |
| 🤖 AI 集成（MCP） | **✅** | — | — | — | — |
| 🔁 从 Gridea 迁移 | **✅** | — | — | — | — |
| 📄 开源协议 | **GPL-3.0** | GPL-3.0 | Apache-2.0 | MIT | MIT |

- **发布平台**：Gridea Pro 支持 GitHub Pages、Netlify、Vercel、Coding Pages 与 SFTP / FTP；Publii 支持 GitHub Pages、Netlify、Amazon S3、Google Cloud、SFTP 等；Jekyll 由 GitHub Pages 原生支持构建。
- **运行环境**：Gridea Pro 基于 Go 与系统自带的 WebView，Publii 基于 Electron，两者都无需另装运行环境。
- **怎么选**：Hugo、Hexo、Jekyll 适合熟悉终端与代码的开发者；Publii 适合偏好所见即所得编辑、或需要管理多个站点的用户；Gridea Pro 面向希望专注写作、用 Markdown 记录、并让 AI 帮忙打理博客的写作者。

## 核心功能

### 写作与编辑

- 基于 **TipTap** 的所见即所得编辑器：输入 `/` 插入各类内容块，选中文字弹出格式菜单，拖拽调整段落顺序
- 随时切换到 **CodeMirror** 源码模式直接编辑 Markdown，双栏模式两侧同步滚动
- 正文中直接编辑 KaTeX 数学公式、Mermaid 图表、脚注、折叠块、表格、任务列表与表情
- 图片拖拽缩放与对齐，代码块语法高亮并跟随界面配色
- AI 续写与 AI 摘要
- 中日韩文字精确字数统计与阅读时间估算

### 内容管理

- 文章：标签、分类、置顶、草稿、自定义 URL、特色图片
- 分类落地页与分类封面（v1.3 起）
- **闪念**：以短笔记随手记录灵感，支持 `#标签`、图片附件与热力图
- 友情链接与导航菜单管理
- 评论管理：在应用内回复与删除评论（需启用评论系统）
- 客户端全文搜索

### 主题

- 内置 Flavor、Amore、iNotes、Notes、Fly、Simple 等多款主题，一键切换
- [官方主题仓库](https://github.com/Gridea-Pro/gridea-pro-themes)已收录 30 余款主题，可在[主题画廊](https://gridea.pro/themes/)预览
- 三种模板引擎：**Jinja2（Pongo2，推荐）**、**Go Templates**、**EJS**
- 主题参数由主题的 `config.json` 声明，在应用内以表单形式可视化配置
- 兼容旧版 Gridea 主题，支持编译 LESS 样式

### 发布

- 一键发布到 **GitHub Pages、Netlify、Vercel、Coding Pages**，或通过 **SFTP / FTP** 发布到自有服务器；可同时启用多个平台
- GitHub、Netlify、Vercel 支持 OAuth 授权登录，令牌与密码保存在系统钥匙串
- 内置纯 Go 实现的 Git 引擎，**无需安装系统 Git**
- CDN 图床：发布时自动把图片上传至 CDN，保持站点仓库轻量
- 支持自定义域名（CNAME）
- 客户端自动更新

### SEO

- 每篇文章可单独设置 SEO 描述；首页标题与站点 SEO 描述可单独设置，与主题展示的站点标语分开
- 标签、分类、归档等列表页按页面内容自动生成描述
- 自动生成 `sitemap.xml`（含图片信息）、`robots.txt` 与 RSS / Atom 订阅
- 自动生成供 AI 阅读的站点导航 [`llms.txt`](https://llmstxt.org/)
- Open Graph、Twitter Card 社交分享标签与 JSON-LD 结构化数据
- 支持 Google Analytics、百度统计与 Google Search Console 验证（meta 标签或 HTML 文件）
- 站点目录下的 `static` 文件夹原样发布到网站根目录，适合放验证文件等
- 自定义 `<head>` 代码注入

### 评论系统

内置七种评论系统，勾选即可启用：Gitalk、Giscus、Disqus、Valine、Waline、Twikoo、Cusdis。

### AI 集成（MCP）

Gridea Pro 内置 [MCP（Model Context Protocol）](https://modelcontextprotocol.io/) 服务，Claude、Cursor 等 AI 助手可以直接管理你的博客。

**42 个 MCP 工具**，覆盖博客管理全流程：

| 类别 | 能力 |
|------|------|
| 文章 | 列表、查看、创建、更新、删除；封面图、置顶、在列表中隐藏、改发布日期、重命名 |
| 图片 | 上传本地图片，和编辑器插图同一规则（开了图床就传图床，否则存进站点并按设置转 WebP） |
| 闪念 | 列表、创建、更新、删除、热力图统计，闪念标签重命名与删除 |
| 标签 / 分类 | 增删改查 |
| 菜单 / 友链 | 增删改查 |
| 评论 | 列表、回复、删除 |
| 主题 | 查看主题列表、切换主题、查看与更新站点信息和主题自定义设置 |
| 站点与设置 | 全局设置，以及 SEO、CDN、PWA、图片优化、图床、评论设置（令牌、密码等只显示为 `***`） |
| 渲染与发布 | 触发渲染；触发发布（需显式开启），与应用里的「发布」按钮完全一致：同时发布到所有已开启的平台，凭证从系统钥匙串读取，内容未变的平台自动跳过 |

**5 个内置工作流提示词**：写作助手、闪念整理成文、内容审查、站点健康检查、文章翻译。

**MCP 配置示例**（Windows）：

```json
{
  "mcpServers": {
    "gridea-pro": {
      "command": "C:\\Program Files\\Gridea Pro\\gridea-pro-mcp.exe",
      "env": {
        "SOURCE_DIR": "C:\\Users\\<you>\\Documents\\Gridea Pro",
        "DEPLOY_ENABLED": "false"
      }
    }
  }
}
```

- `command` 指向**独立的 `gridea-pro-mcp` 程序**（与 GUI 客户端是两个程序，安装包会一起提供），macOS 上位于 `/Applications/Gridea Pro.app/Contents/MacOS/gridea-pro-mcp`。
- `SOURCE_DIR` 是 Gridea Pro 的站点数据目录，可以不填：不填时跟随应用里当前打开的站点。
- `DEPLOY_ENABLED=true` 时 AI 可以直接触发发布，默认关闭。
- MCP 响应可能乱序到达，请按 JSON-RPC `id` 匹配响应，详见 [#118](https://github.com/Gridea-Pro/gridea-pro/issues/118)。

**模型服务**：内置免费模型（每日 20 次），无需配置 API Key；也可接入 OpenAI、Anthropic、Gemini、DeepSeek、Kimi、Qwen、GLM、豆包、Mistral、xAI、OpenRouter、TrustedRouter、MartLLM 或自定义的 OpenAI 兼容服务。

### PWA 与多语言

- 一键为博客开启 PWA，可配置应用名称、图标、主题色等，访客可将博客安装到桌面或手机
- 客户端界面支持 11 种语言：简体中文、繁體中文、English、日本語、한국어、Deutsch、Español、Français、Italiano、Português (BR)、Русский

## 下载安装

前往[官网下载页](https://gridea.pro/download/)或 [GitHub Releases](https://github.com/Gridea-Pro/gridea-pro/releases/latest) 下载对应平台的安装包：

| 平台 | 安装包 | 系统要求 |
|------|--------|----------|
| macOS | `.dmg`（Apple 芯片 / Intel） | macOS 12 或更高版本 |
| Windows | 安装版 / 便携版 `.exe`（x64 / ARM64） | Windows 10 或更高版本，需要 WebView2 运行时 |
| Linux | `.deb` / `.rpm` / `.AppImage`（x86_64） | deb：Ubuntu 24.04+；rpm：Fedora 39+；AppImage 需 WebKit2GTK 4.1 |

> [!TIP]
> - macOS 提示「已损坏，无法打开」：在终端执行 `xattr -cr "/Applications/Gridea Pro.app"` 后重新打开。
> - Windows SmartScreen 拦截：点击「更多信息」→「仍要运行」（安装包暂未签名）。
> - AppImage 提示需要 FUSE：Fedora 执行 `sudo dnf install fuse-libs`，Ubuntu 执行 `sudo apt install libfuse2`。

### 从 Gridea 迁移

在应用中将「站点目录」指向原有的 Gridea 数据目录，启动后自动完成迁移，无需手动操作。迁移前建议先备份，完整说明见[迁移指南](https://gridea.pro/docs/getting-started/migration/)。

## 主题开发

Gridea Pro 支持三种模板引擎，推荐使用 Jinja2（Pongo2）。主题目录结构：

```
my-theme/
├── config.json          # 主题配置声明（自动生成可视化配置表单）
├── templates/
│   ├── index.html       # 首页
│   ├── post.html        # 文章页（可使用推荐阅读 post.relatedPosts）
│   ├── archives.html    # 归档页
│   ├── tags.html        # 标签总览页
│   ├── tag.html         # 单个标签页
│   ├── categories.html  # 分类总览页
│   ├── category.html    # 单个分类页
│   ├── memos.html       # 闪念页
│   ├── links.html       # 友链页
│   ├── 404.html         # 404 页
│   ├── pages/           # 独立页面，如 pages/about.html 生成到 /about/
│   └── partials/        # 可复用片段
└── assets/
    ├── styles/
    └── scripts/
```

- 站内搜索：生成站点时会输出 `/api/search.json`，每个条目带 `type` 字段区分文章（`post`）和闪念（`memo`）。闪念条目的链接形如 `/memos/#memo-<id>`，主题需在闪念页给每条闪念加上 `id="memo-{{ memo.id }}"`，并让所有闪念在页面加载时就存在于 DOM 中（不要只靠"加载更多"），跳转才能定位到对应闪念
- 开发文档：[主题开发指南](https://gridea.pro/docs/themes/) · [模板变量](https://gridea.pro/docs/themes/variables/) · [配置 Schema](https://gridea.pro/docs/themes/config-schema/)
- 提交主题：[Gridea-Pro/gridea-pro-themes](https://github.com/Gridea-Pro/gridea-pro-themes)
- 用 AI 开发主题：[theme-builder-skill](https://github.com/Gridea-Pro/theme-builder-skill)

## 常见问题

### Gridea Pro 是什么？

Gridea Pro 是一款开源、免费、跨平台的桌面端静态博客写作客户端。你在本地用 Markdown 写作，Gridea Pro 生成静态网站，并一键发布到 GitHub Pages、Netlify、Vercel 或自有服务器。

### Gridea Pro 由谁开发？

Gridea Pro 由 [Eliauk](https://are.ink/)（GitHub：[@Tespera](https://github.com/Tespera)）创建并主导维护，社区贡献者共同参与。

### Gridea Pro 和 Gridea 是什么关系？

Gridea Pro 是 Gridea 的从零重写版本，独立开发，并非 Gridea 原团队出品。它兼容 Gridea 的站点数据与主题，可以直接从 Gridea 迁移。

### Gridea Pro 收费吗？

完全免费，源代码以 GPL-3.0 协议开源。内置的免费 AI 模型每日可用 20 次，接入自有模型服务则不受此限制。

### 我的数据存放在哪里？

全部数据保存在本地的站点目录中（默认为 `~/Documents/Gridea Pro`），发布时只把生成的静态文件上传到你选择的平台。Gridea Pro 不运营任何自有服务器；使用 AI 功能时，相关内容会发送到你所选的模型服务。

### 更多问题

参见官网的[常见问题](https://gridea.pro/docs/faq/)，或在 [Discussions](https://github.com/Gridea-Pro/gridea-pro/discussions) 提问。

## 社区

问题反馈与功能建议请提交 [Issue](https://github.com/Gridea-Pro/gridea-pro/issues)，使用交流请到 [Discussions](https://github.com/Gridea-Pro/gridea-pro/discussions)，也可以扫码加入微信交流群：

<p align="center">
  <img src="images/wechatgroup.jpg" alt="Gridea Pro 微信交流群二维码" width="260">
</p>

> 二维码有效期为 7 天，过期后请提交 Issue 获取最新二维码。

## 参与贡献

欢迎提交 Issue 与 Pull Request，参与前请阅读 [CONTRIBUTING.md](CONTRIBUTING.md)。

### 从源码构建

前置要求：Go 1.26+、Node.js 22.22+（推荐 24 LTS）、[Wails v2](https://wails.io/)

```bash
git clone https://github.com/Gridea-Pro/gridea-pro.git
cd gridea-pro
cd frontend && npm install --force && cd ..

# 开发模式（热重载）
wails dev

# 构建生产版本
wails build
```

## 延伸阅读

Gridea Pro 的产品思考、架构设计与技术取舍记录在博客[「述尔」](https://are.ink/)。

**随客户端预置的文章**

- [念念不忘，必有回响 —— Gridea Pro，我们回来了](https://are.ink/post/hello-gridea-pro/)
- [Gridea Pro 完全上手指南 —— 从写作到发布，一篇搞定](https://are.ink/post/quick-start/)
- [我为什么复活了 Gridea —— 每个想写点什么的人，都值得一个更简单的开始](https://are.ink/post/why-i-revived-gridea/)
- [都 2026 年了，我们为什么还要写博客](https://are.ink/post/why-we-write/)
- [独立博客没有死，正在死的是平庸的博客](https://are.ink/post/indie-blog-is-not-dead/)

**设计与实现记录**

- [Gridea Pro 后端架构深度解析：一个桌面端静态博客系统的工程哲学](https://are.ink/post/gridea-pro-backend-architecture-deep-dive/)
- [Gridea Pro MCP 的设计理念与技术取舍](https://are.ink/post/gridea-pro-mcp-design-philosophy/)
- [从零实现 CDN 图床：Gridea Pro 如何让图片管理彻底自动化](https://are.ink/post/gridea-pro-cdn/)
- [Gridea Pro vs Hexo vs Hugo — 深度对比分析报告](https://are.ink/post/gridea-pro-vs-hexo-vs-hugo/)
- [从 Gridea 迁移到 Gridea Pro：零风险完整指南](https://are.ink/post/migrating-from-gridea-to-gridea-pro/)

## 致谢

- 所有[贡献者](https://github.com/Gridea-Pro/gridea-pro/graphs/contributors)
- [Gridea](https://github.com/getgridea/gridea) —— 原版项目，感谢 [@EryouHao](https://github.com/EryouHao)
- [Wails](https://wails.io/) —— Go 桌面应用框架
- [Vue 3](https://vuejs.org/) —— 前端框架
- [TipTap](https://tiptap.dev/) —— 所见即所得编辑器
- [CodeMirror](https://codemirror.net/) —— 源码编辑器
- [Pongo2](https://github.com/flosch/pongo2) —— Go 实现的 Jinja2 模板引擎
- [KaTeX](https://katex.org/) —— 数学公式渲染
- [Tailwind CSS](https://tailwindcss.com/) —— CSS 框架

## Star 趋势

<a href="https://www.star-history.com/#Gridea-Pro/gridea-pro&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=Gridea-Pro/gridea-pro&type=Date&theme=dark" />
    <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=Gridea-Pro/gridea-pro&type=Date" />
    <img alt="Gridea Pro GitHub Star 趋势图" src="https://api.star-history.com/svg?repos=Gridea-Pro/gridea-pro&type=Date" />
  </picture>
</a>

## 开源协议

[GPL-3.0](LICENSE) © 2026 Eliauk 及 Gridea Pro 贡献者
