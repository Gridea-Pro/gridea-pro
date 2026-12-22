import urlJoin from 'url-join'
import { DEFAULT_POST_PATH } from './constants'

// 与后端 domain.SiteURL 一致，平台提供的地址可能与公开网址不同。
export function postBaseUrl(themeDomain: string | undefined, cname: string, platformDomain: string): string {
  if (themeDomain) return themeDomain
  const base = cname || platformDomain
  return base && !/^https?:\/\//i.test(base) ? `https://${base}` : base
}

/**
 * 文章网址，与后端 engine.sectionURL 同一规则。
 * postPath 为空串表示「精简」模式，文章直接放在站点根目录；只有缺省（undefined）时才用默认的 post。
 */
export function postUrl(base: string, postPath: string | undefined, fileName: string): string {
  return urlJoin(base || '/', postPath ?? DEFAULT_POST_PATH, fileName, '/')
}

// 允许同站相对路径和省略末尾斜线的旧链接。外部网址不能只按路径匹配本站文章。
export function findPostByLink<T extends { link: string }>(posts: T[], link?: string): T | undefined {
  if (!link) return
  const normalize = (url: string) => url.replace(/\/$/, '')
  const key = normalize(link)
  const relative = link.startsWith('/') && !link.startsWith('//')
  return posts.find((post) => {
    const url = relative ? post.link.replace(/^https?:\/\/[^/]+/i, '') : post.link
    return normalize(url) === key
  })
}
