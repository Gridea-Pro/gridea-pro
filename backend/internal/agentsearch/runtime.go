// Package agentsearch 提供渲染和部署共用的搜索函数。
package agentsearch

import _ "embed"

const (
	Index    = "search-index.json"
	Function = "functions/.well-known/search.js"
	// EdgeOne 1.7.8 会从路由表中删除静态路径开头的点。动态段保留原值，函数内再严格匹配。
	EdgeFunction = "edge-functions/[prefix]/search.js"
)

//go:embed search.js
var source string

// WorkerRoutes 让直接在浏览器中打开的检索请求也执行函数，其他页面仍走静态资源优先。
func WorkerRoutes() []string { return []string{"/.well-known/search", "/.well-known/search/"} }

func Source() string { return source }

// Worker 复用 Pages 的检索逻辑，其他请求仍由静态资源服务处理。
func Worker() string {
	return source + `
export default {
  fetch(request, env) {
    return onRequest({ request, env });
  },
};
`
}
