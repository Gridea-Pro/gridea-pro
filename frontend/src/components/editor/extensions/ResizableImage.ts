/**
 * 图片：宽度属性 + 拖拽调整大小（NodeView 注入）+ Markdown 双形态往返。
 *
 * - 行内节点：与 Markdown 语义一致（图片本就是行内元素），可与文字、其他图片同行，
 *   可出现在标题、列表、引用、表格里，可被链接包裹。独占一行的图片 = 只含一张图的段落，
 *   对齐由所在段落的 textAlign 承担（序列化同样是 align 包裹）。
 *   若改回块级，任何同行写法解析出的段落都会违反 schema，该段一编辑就抛
 *   "Invalid content for node paragraph" 导致整页崩溃。
 * - 无宽度：保持纯 markdown `![alt](src "title")`；
 * - 有宽度：序列化为 `<img src alt title width>`（goldmark WithUnsafe 原生渲染，
 *   markdown 的 ![]() 语法装不下宽度，imsize 方言 goldmark 不认）。
 * - 解析：独立成行的 <img> 是块级 html token——由 ImageHtmlParser 包成段落；
 *   行内 <img> 走 @tiptap/markdown 的行内 HTML 解析，按 parseHTML 规则落为本节点。
 * NodeView 经工厂注入，测试台不传 → renderHTML，模块无 .vue 静态依赖。
 */
/* eslint-disable @typescript-eslint/no-explicit-any */
import { Extension } from '@tiptap/core'
import Image from '@tiptap/extension-image'
import { VueNodeViewRenderer } from '@tiptap/vue-3'
import { isSafeHref } from './safeHref'

function escAttr(s: string): string {
  return String(s).replace(/&/g, '&amp;').replace(/"/g, '&quot;').replace(/</g, '&lt;')
}

export function createImage(nodeView?: unknown) {
  const config: any = {
    addAttributes() {
      return {
        ...this.parent?.(),
        /** 显示宽度（px 整数）；null = 原始大小 */
        width: {
          default: null,
          parseHTML: (el: HTMLElement) => {
            const w = el.getAttribute('width') || (el.style?.width || '').replace('px', '')
            const n = parseInt(w, 10)
            return Number.isFinite(n) && n > 0 ? n : null
          },
          renderHTML: (attrs: Record<string, any>) => (attrs.width ? { width: attrs.width } : {}),
        },
      }
    },

    renderMarkdown(node: any) {
      const { src = '', alt, title, width } = node.attrs || {}
      let md: string
      if (width) {
        const altAttr = ` alt="${alt ? escAttr(alt) : ''}"`
        const titleAttr = title ? ` title="${escAttr(title)}"` : ''
        md = `<img src="${escAttr(src)}"${altAttr}${titleAttr} width="${width}">`
      } else {
        const t = title ? ` "${title}"` : ''
        md = `![${alt || ''}](${src}${t})`
      }
      // 序列化器只为文本节点输出标记，图片上的 link 须在此自行包裹；危险协议不写成链接
      const link = (node.marks || []).find((m: any) => m?.type === 'link')
      const href = link?.attrs?.href ?? ''
      if (!link || !isSafeHref(href)) return md
      const linkTitle = link.attrs?.title
      return linkTitle ? `[${md}](${href} "${linkTitle}")` : `[${md}](${href})`
    },
  }
  if (nodeView) config.addNodeView = () => VueNodeViewRenderer(nodeView as any)
  return Image.extend(config).configure({ inline: true, allowBase64: false })
}

/**
 * 独立解析器：把「整行只有一个 <img>」的块级 html token 解析为「只含该图片的段落」。
 * 必须独立于 Image 扩展——若直接改 Image 的 markdownTokenName 为 'html'，
 * 会丢掉对标准 ![]() image token 的解析（已踩过）。注册须早于 RawHtml（null 走兜底）。
 */
export const ImageHtmlParser = Extension.create({
  name: 'imageHtmlParser',
  markdownTokenName: 'html',
  parseMarkdown(token: any, helpers: any) {
    const raw = String(token.raw ?? token.text ?? '').trim()
    if (!/^<img\s[^>]*\/?>$/i.test(raw)) return null
    // 安全：用无 browsing context 的 DOMParser 解析，不要用 document.createElement + innerHTML——
    // 后者挂在活文档上，解析出 <img> 时浏览器会立即发起加载，`<img src=x onerror=...>` 会在
    // 文档"加载"阶段就执行内联 onerror（无需任何用户交互）。DOMParser 生成惰性文档不触发加载。
    const doc = new DOMParser().parseFromString(raw, 'text/html')
    const img = doc.querySelector('img')
    if (!img || !img.getAttribute('src')) return null
    const w = parseInt(img.getAttribute('width') || '', 10)
    const image = helpers.createNode('image', {
      src: img.getAttribute('src') || '',
      alt: img.getAttribute('alt') || null,
      title: img.getAttribute('title') || null,
      width: Number.isFinite(w) && w > 0 ? w : null,
    })
    return helpers.createNode('paragraph', {}, [image])
  },
} as any)
