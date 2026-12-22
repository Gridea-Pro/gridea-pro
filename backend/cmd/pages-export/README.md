# 在本机验证多平台搜索

先用当前版本渲染站点。把 `SITE` 设为这次渲染产生的输出目录，下面的命令在仓库根目录执行。导出工具只写新目录，跳过 Git 元数据和 CNAME，不读取账号凭证。各平台独立构建，源目录保持不变。

```sh
CHECK_DIR=$(mktemp -d)
for target in cloudflare-pages cloudflare-workers edgeone; do
  go run ./backend/cmd/pages-export -source "$SITE" -target "$target" -out "$CHECK_DIR/$target" || break
done
```

## Cloudflare Pages

在导出的 cloudflare-pages 项目根目录运行 `wrangler pages dev public --ip 127.0.0.1 --port 18781 --compatibility-date=2026-01-01`。项目根包含 functions，public 只放静态文件。用 Wrangler 构建或接入 Pages Git 项目时，应按相同层级设置项目根和输出目录。仅上传 public 会缺少搜索函数。

## Cloudflare Workers

在 cloudflare-workers 目录运行 `wrangler dev --local --ip 127.0.0.1 --port 18772`。内置 Cloudflare 发布仍走 Workers 原有上传接口。只有存在当前生成器的函数及索引时才附加脚本与 ASSETS 绑定。

## EdgeOne

在 edgeone 目录运行 `env -i HOME="$HOME" PATH="$PATH" edgeone makers build`。隔离环境以免本机环境变量被编进测试产物。不要上传本地 .edgeone 调试目录。桌面端直接上传使用独立的扁平 ZIP 布局，入口首页和 edge-functions 都在 ZIP 根目录。

EdgeOne CLI 1.7.8 对静态目录 .well-known 生成的路由表会丢失开头的点。动态段匹配后，处理器检查完整路径，其余请求交回源站。验证时同时检查搜索路径与其他以 /search 结尾的页面。独立的固定前缀函数可共存。旧版 functions 目录、自定义 .well-known 和顶层动态路由需先处理冲突。

## 验收

1. 开启搜索后，访问 `/.well-known/search?q=MCP`，检查 Markdown 正文及来源网址。核对首页、普通页面与下载索引都可用。
2. 关闭搜索再渲染到新的导出目录，确认函数、索引和发现声明均消失。
3. 在仓库根运行 `go test -race ./backend/...`。部署单测使用本机模拟服务，核对 Workers 的 multipart 以及 EdgeOne ZIP。
4. 本地构建无法验证云端路由、限额和绑定域名。静态托管本身不执行函数，主域名需指向能提供搜索的入口。
