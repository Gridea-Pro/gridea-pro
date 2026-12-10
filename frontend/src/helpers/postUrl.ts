import urlJoin from 'url-join'
import { DEFAULT_POST_PATH } from './constants'

/**
 * 文章网址，与后端 engine.sectionURL 同一规则。
 * postPath 为空串表示「精简」模式，文章直接放在站点根目录；只有缺省（undefined）时才用默认的 post。
 */
export function postUrl(base: string, postPath: string | undefined, fileName: string): string {
  return urlJoin(base || '/', postPath ?? DEFAULT_POST_PATH, fileName, '/')
}
