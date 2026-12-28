<p align="center">
  <img src="build/appicon.png" alt="Gridea Pro app icon" width="100">
</p>

<h1 align="center">Gridea Pro: open-source desktop client for writing static blogs</h1>

<p align="center">
  Write in Markdown and publish to GitHub Pages, Vercel or Netlify in one click — blogging as easy as using Notion.
</p>

<p align="center">
  <a href="https://github.com/Gridea-Pro/gridea-pro/releases/latest"><img src="https://img.shields.io/github/v/release/Gridea-Pro/gridea-pro?color=brightgreen&label=release" alt="Latest release"></a>
  <a href="https://github.com/Gridea-Pro/gridea-pro/releases"><img src="https://img.shields.io/github/downloads/Gridea-Pro/gridea-pro/total?label=downloads&color=orange" alt="Downloads"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-GPL--3.0-blue.svg" alt="GPL-3.0 license"></a>
  <img src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-lightgrey.svg" alt="Runs on macOS, Windows and Linux">
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/Gridea-Pro/gridea-pro?color=00ADD8" alt="Go version"></a>
</p>

<p align="center">
  <a href="https://gridea.pro/en/"><b>Website</b></a> ·
  <a href="https://gridea.pro/download/">Download</a> ·
  <a href="https://gridea.pro/docs/">Docs (Chinese)</a> ·
  <a href="https://gridea.pro/themes/">Themes</a> ·
  <a href="https://gridea.pro/changelog/">Changelog</a> ·
  <a href="#faq">FAQ</a> ·
  <a href="README.md">简体中文</a>
</p>

---

**Gridea Pro** is a free, open-source, cross-platform desktop client for writing and publishing static blogs on macOS, Windows and Linux. It is created and maintained by [Eliauk](https://are.ink/) (GitHub: [@Tespera](https://github.com/Tespera)), with contributions from the community. Built from scratch with Go, Wails and Vue 3, Gridea Pro is a rewrite of [Gridea](https://github.com/getgridea/gridea), the open-source blog client by [EryouHao](https://github.com/EryouHao) that has been unmaintained since 2022. It is compatible with existing Gridea sites and themes, and is licensed under GPL-3.0.

> [!NOTE]
> **How Gridea Pro relates to Gridea**: Gridea (10k+ stars on GitHub) stopped receiving updates after v0.9.3 in May 2022. Gridea Pro is an independent, ground-up rewrite and is not made by the original Gridea team. Existing Gridea users can migrate directly, and site data and themes remain compatible; see [Migrating from Gridea](#migrating-from-gridea). Many thanks to EryouHao for creating Gridea and helping countless people start their blogs.

Example site: [Shu'er (are.ink)](https://are.ink/), the blog of Gridea Pro's author, is built and published with Gridea Pro.

> The app interface is available in 11 languages, including English. The documentation is currently in Chinese.

## Screenshots

<p align="center">
  <img src="images/showcase-hero.png" alt="Gridea Pro main window: post list on the left, WYSIWYG editor on the right" width="100%">
</p>

<p align="center">
  <img src="images/showcase-features.png" alt="Gridea Pro screens: memos, themes, comments, categories, tags and links" width="100%">
</p>

> The screenshots show the Chinese interface; English is one of the 11 available interface languages.

## Why Gridea Pro

Hugo, Hexo and Jekyll are excellent static site generators, but they are built for developers: you install a runtime, work in a terminal, edit configuration files and set up deployment yourself. Publii is also a desktop app, with a focus on visual editing and managing several sites. Gridea Pro makes a different trade-off: **download and start writing. Writing, theme settings and publishing all happen in a graphical app, with AI built in and Chinese-language writers well supported.**

| | **Gridea Pro** | Publii | Hugo | Hexo | Jekyll |
|---|:---:|:---:|:---:|:---:|:---:|
| 🧭 Type | **Desktop app** | Desktop app | CLI | CLI | CLI |
| ⚙️ Runtime | **Ready to use** | Ready to use | Single binary | Node.js | Ruby |
| ✍️ Editor | **WYSIWYG + Markdown source** | Visual / block / Markdown | Your own | Your own | Your own |
| 🎨 Theme settings | **In-app forms** | In-app forms | Config files | Config files | Config files |
| 🧩 Template engines | **Jinja2 / Go / EJS** | Handlebars | Go Templates | EJS / Nunjucks etc. | Liquid |
| 🚀 Publishing | **✅ One click, many targets at once** | ✅ One click | CLI / CI | CLI / CI | CLI / CI |
| 💬 Memos & comments | **✅** | — | — | — | — |
| 🤖 AI (MCP) | **✅** | — | — | — | — |
| 🔁 Migrate from Gridea | **✅** | — | — | — | — |
| 📄 License | **GPL-3.0** | GPL-3.0 | Apache-2.0 | MIT | MIT |

- **Publishing targets**: Gridea Pro supports GitHub Pages, Netlify, Vercel, Coding Pages and SFTP / FTP; Publii supports GitHub Pages, Netlify, Amazon S3, Google Cloud, SFTP and more; Jekyll is built natively by GitHub Pages.
- **Runtime**: Gridea Pro uses Go and the system WebView, Publii uses Electron; neither needs a separate runtime.
- **Which to choose**: Hugo, Hexo and Jekyll suit developers comfortable with terminals and code; Publii suits people who prefer WYSIWYG editing or run several sites; Gridea Pro is for writers who want to focus on Markdown and let AI help look after their blog.

## Features

### Writing

- WYSIWYG editor built on **TipTap**: type `/` to insert blocks, select text for a formatting menu, drag to reorder paragraphs
- Switch to a **CodeMirror** source mode at any time to edit Markdown directly, with synced scrolling in split view
- Edit KaTeX math, Mermaid diagrams, footnotes, collapsible blocks, tables, task lists and emoji right in the document
- Drag to resize and align images; code blocks are syntax-highlighted and follow the app's color scheme
- AI continuation and AI-generated summaries
- Accurate word counts for Chinese, Japanese and Korean, plus reading-time estimates

### Content

- Posts with tags, categories, pinning, drafts, custom URLs and featured images
- Category landing pages and category covers (since v1.3)
- **Memos**: short notes with `#tags`, image attachments and an activity heatmap
- Friend links and navigation menus
- Comment management: reply to and delete comments in the app (requires a comment system)
- Full-text search in the app

### Themes

- Ships with Flavor, Amore, iNotes, Notes, Fly, Simple and more, switchable in one click
- The [official theme repository](https://github.com/Gridea-Pro/gridea-pro-themes) offers 30+ themes; preview them in the [theme gallery](https://gridea.pro/themes/)
- Three template engines: **Jinja2 (Pongo2, recommended)**, **Go Templates** and **EJS**
- Theme settings are declared in the theme's `config.json` and shown as a visual form in the app
- Compatible with legacy Gridea themes, including LESS stylesheets

### Publishing

- Publish in one click to **GitHub Pages, Netlify, Vercel, Coding Pages**, or your own server over **SFTP / FTP**; enable several targets at once
- OAuth sign-in for GitHub, Netlify and Vercel; tokens and passwords are stored in the system keychain
- Built-in Git engine written in pure Go, so **no system Git is required**
- Image CDN: images are uploaded to a CDN on publish, keeping the site repository small
- Custom domains (CNAME)
- Automatic app updates

### SEO

- Per-post SEO descriptions; a separate home page title and site SEO description, independent of the tagline your theme displays
- Tag, category and archive pages get descriptions generated from their actual content
- Generates `sitemap.xml` (with image data), `robots.txt` and RSS / Atom feeds
- Generates [`llms.txt`](https://llmstxt.org/), a site guide for AI readers
- Open Graph and Twitter Card tags, plus JSON-LD structured data
- Google Analytics, Baidu Analytics and Google Search Console verification (meta tag or HTML file)
- Files in the site's `static` folder are published as-is to the site root, e.g. verification files
- Custom `<head>` code injection

### Comments

Seven comment systems, each enabled with a checkbox: Gitalk, Giscus, Disqus, Valine, Waline, Twikoo and Cusdis.

### AI integration (MCP)

Gridea Pro includes an [MCP (Model Context Protocol)](https://modelcontextprotocol.io/) server, so AI assistants such as Claude and Cursor can manage your blog directly.

**42 MCP tools** covering the whole workflow:

| Area | Capabilities |
|------|--------------|
| Posts | List, read, create, update, delete; cover image, pin, hide from lists, publish date, rename |
| Images | Add local images using the same rules as the editor (image host when enabled, otherwise saved into the site and converted to WebP per your settings) |
| Memos | List, create, update, delete, heatmap stats, rename and remove memo tags |
| Tags / categories | Full CRUD |
| Menus / links | Full CRUD |
| Comments | List, reply, delete |
| Themes | List and switch themes, read and update site info and the theme's own settings |
| Site & settings | Global settings plus SEO, CDN, PWA, image optimization, image hosting and comment settings (tokens and passwords are shown as `***`) |
| Render & publish | Trigger rendering; trigger publishing (must be enabled explicitly), exactly like the app's Deploy button: every enabled platform in parallel, credentials read from the system keychain, unchanged platforms skipped |

**5 built-in workflow prompts**: writing assistant, turning memos into a post, content review, site health check and post translation.

**MCP configuration example** (Windows):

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

- `command` points to the **standalone `gridea-pro-mcp` program**, which ships alongside the GUI app. On macOS it is at `/Applications/Gridea Pro.app/Contents/MacOS/gridea-pro-mcp`.
- `SOURCE_DIR` is your Gridea Pro site directory. It is optional: when omitted, MCP uses the site currently open in the app.
- With `DEPLOY_ENABLED=true` the AI can trigger publishing. It is off by default.
- MCP responses can arrive out of order; match them by JSON-RPC `id`. See [#118](https://github.com/Gridea-Pro/gridea-pro/issues/118).

**Model providers**: a built-in free model (20 requests per day) works without an API key. You can also connect OpenAI, Anthropic, Gemini, DeepSeek, Kimi, Qwen, GLM, Doubao, Mistral, xAI, OpenRouter, TrustedRouter, MartLLM or any OpenAI-compatible service.

### PWA and languages

- Turn your blog into a PWA in one click, with configurable name, icons and theme color
- The app interface is available in 11 languages: Simplified Chinese, Traditional Chinese, English, Japanese, Korean, German, Spanish, French, Italian, Portuguese (Brazil) and Russian

## Download

Get the installer for your platform from the [download page](https://gridea.pro/download/) or [GitHub Releases](https://github.com/Gridea-Pro/gridea-pro/releases/latest):

| Platform | Package | Requirements |
|----------|---------|--------------|
| macOS | `.dmg` (Apple silicon / Intel) | macOS 12 or later |
| Windows | Installer or portable `.exe` (x64 / ARM64) | Windows 10 or later with the WebView2 runtime |
| Linux | `.deb` / `.rpm` / `.AppImage` (x86_64) | deb: Ubuntu 24.04+; rpm: Fedora 39+; AppImage needs WebKit2GTK 4.1 |

> [!TIP]
> - macOS says the app "is damaged and can't be opened": run `xattr -cr "/Applications/Gridea Pro.app"` in Terminal, then open it again.
> - Windows SmartScreen blocks the installer: click "More info" → "Run anyway" (installers are not yet code-signed).
> - The AppImage asks for FUSE: run `sudo dnf install fuse-libs` on Fedora or `sudo apt install libfuse2` on Ubuntu.

### Migrating from Gridea

Point the site directory in Gridea Pro at your existing Gridea data directory. The migration runs automatically on launch. Back up first; see the [migration guide](https://gridea.pro/docs/getting-started/migration/) (Chinese).

## Theme development

Gridea Pro supports three template engines; Jinja2 (Pongo2) is recommended. Theme layout:

```
my-theme/
├── config.json          # Theme settings schema (rendered as a form in the app)
├── templates/
│   ├── index.html       # Home page
│   ├── post.html        # Post page (related posts available as post.relatedPosts)
│   ├── archives.html    # Archives
│   ├── tags.html        # All tags
│   ├── tag.html         # Single tag
│   ├── categories.html  # All categories
│   ├── category.html    # Single category
│   ├── memos.html       # Memos
│   ├── links.html       # Links
│   ├── 404.html         # 404 page
│   ├── pages/           # Standalone pages, e.g. pages/about.html → /about/
│   └── partials/        # Reusable partials
└── assets/
    ├── styles/
    └── scripts/
```

- Site search: the build writes `/api/search.json`; each entry has a `type` field, `post` or `memo`. Memo entries link to `/memos/#memo-<id>`, so the memos template should give each memo `id="memo-{{ memo.id }}"` and keep every memo in the DOM on page load (not only behind "load more") for the link to land on it
- Docs (Chinese): [theme guide](https://gridea.pro/docs/themes/) · [template variables](https://gridea.pro/docs/themes/variables/) · [config schema](https://gridea.pro/docs/themes/config-schema/)
- Submit a theme: [Gridea-Pro/gridea-pro-themes](https://github.com/Gridea-Pro/gridea-pro-themes)
- Build themes with AI: [theme-builder-skill](https://github.com/Gridea-Pro/theme-builder-skill)

## FAQ

### What is Gridea Pro?

Gridea Pro is a free, open-source, cross-platform desktop client for writing static blogs. You write in Markdown on your own computer; Gridea Pro generates a static website and publishes it to GitHub Pages, Netlify, Vercel or your own server in one click.

### Who develops Gridea Pro?

Gridea Pro is created and maintained by [Eliauk](https://are.ink/) (GitHub: [@Tespera](https://github.com/Tespera)), with contributions from the community.

### How is Gridea Pro related to Gridea?

Gridea Pro is an independent, ground-up rewrite of Gridea and is not made by the original Gridea team. It is compatible with Gridea sites and themes, and can migrate an existing Gridea site directly.

### Is Gridea Pro free?

Yes, completely. The source code is licensed under GPL-3.0. The built-in free AI model allows 20 requests per day; connecting your own model provider removes the limit.

### Where is my data stored?

Everything stays in your local site directory (`~/Documents/Gridea Pro` by default). Publishing uploads only the generated static files to the platforms you choose. Gridea Pro runs no servers of its own; when you use AI features, the relevant content is sent to the model provider you select.

### More questions

See the [FAQ](https://gridea.pro/docs/faq/) (Chinese) or ask in [Discussions](https://github.com/Gridea-Pro/gridea-pro/discussions).

## Community

Report bugs and request features in [Issues](https://github.com/Gridea-Pro/gridea-pro/issues), and ask questions in [Discussions](https://github.com/Gridea-Pro/gridea-pro/discussions). Chinese-speaking users can also join the WeChat group via the QR code in the [Chinese README](README.md#社区).

## Contributing

Issues and pull requests are welcome. Please read [CONTRIBUTING.en.md](CONTRIBUTING.en.md) first.

### Build from source

Requirements: Go 1.26+, Node.js 22.22+ (24 LTS recommended), [Wails v2](https://wails.io/)

```bash
git clone https://github.com/Gridea-Pro/gridea-pro.git
cd gridea-pro
cd frontend && npm install --force && cd ..

# Development mode with hot reload
wails dev

# Production build
wails build
```

## Further reading

The product thinking, architecture and technical trade-offs behind Gridea Pro are written up on the blog [Shu'er](https://are.ink/). The articles below are in Chinese.

**Articles bundled with the app**

- [念念不忘，必有回响 —— Gridea Pro，我们回来了](https://are.ink/post/hello-gridea-pro/)
- [Gridea Pro 完全上手指南 —— 从写作到发布，一篇搞定](https://are.ink/post/quick-start/)
- [我为什么复活了 Gridea —— 每个想写点什么的人，都值得一个更简单的开始](https://are.ink/post/why-i-revived-gridea/)
- [都 2026 年了，我们为什么还要写博客](https://are.ink/post/why-we-write/)
- [独立博客没有死，正在死的是平庸的博客](https://are.ink/post/indie-blog-is-not-dead/)

**Design and implementation notes**

- [Gridea Pro 后端架构深度解析：一个桌面端静态博客系统的工程哲学](https://are.ink/post/gridea-pro-backend-architecture-deep-dive/)
- [Gridea Pro MCP 的设计理念与技术取舍](https://are.ink/post/gridea-pro-mcp-design-philosophy/)
- [从零实现 CDN 图床：Gridea Pro 如何让图片管理彻底自动化](https://are.ink/post/gridea-pro-cdn/)
- [Gridea Pro vs Hexo vs Hugo — 深度对比分析报告](https://are.ink/post/gridea-pro-vs-hexo-vs-hugo/)
- [从 Gridea 迁移到 Gridea Pro：零风险完整指南](https://are.ink/post/migrating-from-gridea-to-gridea-pro/)

## Acknowledgements

- All [contributors](https://github.com/Gridea-Pro/gridea-pro/graphs/contributors)
- [Gridea](https://github.com/getgridea/gridea), the original project by [@EryouHao](https://github.com/EryouHao)
- [Wails](https://wails.io/), Go desktop app framework
- [Vue 3](https://vuejs.org/), frontend framework
- [TipTap](https://tiptap.dev/), WYSIWYG editor
- [CodeMirror](https://codemirror.net/), source editor
- [Pongo2](https://github.com/flosch/pongo2), Jinja2 template engine for Go
- [KaTeX](https://katex.org/), math rendering
- [Tailwind CSS](https://tailwindcss.com/), CSS framework

## Star history

<a href="https://www.star-history.com/#Gridea-Pro/gridea-pro&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=Gridea-Pro/gridea-pro&type=Date&theme=dark" />
    <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=Gridea-Pro/gridea-pro&type=Date" />
    <img alt="Gridea Pro GitHub star history chart" src="https://api.star-history.com/svg?repos=Gridea-Pro/gridea-pro&type=Date" />
  </picture>
</a>

## License

[GPL-3.0](LICENSE) © 2026 Eliauk and Gridea Pro contributors
