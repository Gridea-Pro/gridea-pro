// 危险协议判定：Link.configure.isAllowedUri、Markdown 链接往返、图片链接序列化共用，保证各路径口径一致。
// 前导空白/大小写/制表符都规整掉再匹配，避免 "  JavaScript:" / "java\tscript:" 之类绕过。
export function isSafeHref(url: string): boolean {
  // eslint-disable-next-line no-control-regex
  const normalized = (url || '').replace(/[\u0000-\u0020]+/g, '').toLowerCase()
  return !/^(javascript|vbscript|data|file):/.test(normalized)
}
