import MarkdownIt from 'markdown-it'
import MarkdownItCjkFriendly from 'markdown-it-cjk-friendly'
import DOMPurify from 'dompurify'
import { parseEmoji } from '@/utils/emoji'

// 评论内容来自第三方评论平台的访客输入，完全不可信：最终输出一律经独立 DOMPurify 实例的白名单净化。
// 在 Wails 桌面环境里，评论区一旦 XSS 可调用 window.go.* 后端方法，危害等同本地任意文件读写。
//
// 各平台返回的格式不同：Waline / Twikoo / Valine / Disqus 返回已渲染的 HTML，GitHub 返回 Markdown 原文；
// 同一平台里也可能混有旧版客户端写入的 Markdown 原文。因此按内容判别：
// - 已是 HTML：直接净化，不再过 Markdown（否则标签会被转义成文字显示出来）
// - Markdown / 纯文本：解码实体后渲染（源码中的原始 HTML 不解析），再净化
// markdown-it 默认的 validateLink 已拒绝 javascript: / vbscript: / file: 及非图片 data: 链接
const commentMd = new MarkdownIt({ html: false, breaks: true, linkify: true }).use(MarkdownItCjkFriendly)

const commentPurify = DOMPurify(window)

// 平台渲染评论时会带上自己的 class（表情图、代码高亮）；其余 class 一律剥掉，
// 防止访客借应用自身的样式类（如全屏定位）伪造界面。
const COMMENT_CLASS_RE = /^(wl-|tk-|vemoji|language-|hljs)/
commentPurify.addHook('uponSanitizeAttribute', (_node, data) => {
  if (data.attrName !== 'class') return
  const kept = data.attrValue.split(/\s+/).filter((c) => COMMENT_CLASS_RE.test(c))
  if (kept.length) data.attrValue = kept.join(' ')
  else data.keepAttr = false
})

const COMMENT_PURIFY_CONFIG = {
  ALLOWED_TAGS: [
    'p', 'br', 'hr', 'span', 'div', 'a', 'img',
    'strong', 'b', 'em', 'i', 'u', 'del', 's', 'mark', 'sup', 'sub', 'small',
    'code', 'pre', 'kbd', 'blockquote', 'ul', 'ol', 'li',
    'h1', 'h2', 'h3', 'h4', 'h5', 'h6',
    'table', 'thead', 'tbody', 'tr', 'th', 'td', 'details', 'summary',
  ],
  ALLOWED_ATTR: ['href', 'src', 'alt', 'title', 'class', 'width', 'height', 'start', 'colspan', 'rowspan'],
  ALLOW_DATA_ATTR: false,
}

// 平台渲染出的 HTML 总以块级标签开头（Waline / Twikoo / Valine / Disqus 都包一层 <p> 等）；
// Markdown 原文里夹带个别标签不算，仍按 Markdown 渲染。
const RENDERED_HTML_RE = /^\s*<(p|div|ul|ol|blockquote|pre|h[1-6]|hr|table|figure)\b[^>]*>/i

function decodeEntities(s: string): string {
  const el = document.createElement('textarea')
  el.innerHTML = s
  return el.value
}

export function renderCommentContent(raw: string): string {
  if (!raw) return ''
  let html: string
  if (RENDERED_HTML_RE.test(raw)) {
    html = raw
  } else {
    // 部分平台把 Markdown 原文按 HTML 实体转义后返回；「>引用」缺空格时补上，才能识别为引用块
    const md = decodeEntities(raw).replace(/^>([^\s>])/gm, '> $1')
    html = commentMd.render(md)
  }
  return commentPurify.sanitize(parseEmoji(html), COMMENT_PURIFY_CONFIG) as string
}
