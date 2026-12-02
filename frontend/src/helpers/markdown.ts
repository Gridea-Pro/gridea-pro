import MarkdownIt from 'markdown-it'
import type { MarkdownIt as MarkdownItInstance } from 'markdown-it'
import MarkdownItKatex from '@iktakahiro/markdown-it-katex'
import MarkdownItCjkFriendly from 'markdown-it-cjk-friendly'
import MarkdownItTaskLists from 'markdown-it-task-lists'
import MarkdownItMark from 'markdown-it-mark'
import MarkdownItSup from 'markdown-it-sup'
import MarkdownItSub from 'markdown-it-sub'
import MarkdownItAbbr from 'markdown-it-abbr'
import MarkdownItFootnote from 'markdown-it-footnote'
import { full as MarkdownItEmoji } from 'markdown-it-emoji'
import MarkdownItImplicitFigures from 'markdown-it-implicit-figures'

/**
 * 给标题加 id，规则与发布端 goldmark 的 AutoHeadingID 一致，预览 / 复制 HTML 的锚点才和网站相同：
 * 取标题源码（多行取最后一行），只留 ASCII 字母数字并转小写，空白、`-`、`_` 记作 `-`，其余丢弃；
 * 结果为空时用 `heading`；同一文档内重复时依次加 `-1`、`-2`。
 */
function goldmarkHeadingIds(md: MarkdownItInstance) {
  md.core.ruler.push('goldmark_heading_ids', (state) => {
    const used = new Set<string>()
    const counters = new Map<string, number>()
    const tokens = state.tokens
    for (let i = 0; i < tokens.length - 1; i++) {
      if (tokens[i].type !== 'heading_open') continue
      const source = tokens[i + 1].content.split('\n').pop()!.trim()
      let id = ''
      for (const ch of source) {
        if (/^[A-Za-z0-9]$/.test(ch)) id += ch.toLowerCase()
        else if (/^[ \t\n\v\f\r_-]$/.test(ch)) id += '-'
      }
      if (!id) id = 'heading'
      if (used.has(id)) {
        let n = counters.get(id) ?? 0
        let candidate: string
        do candidate = `${id}-${++n}`
        while (used.has(candidate))
        counters.set(id, n)
        id = candidate
      }
      used.add(id)
      tokens[i].attrSet('id', id)
    }
  })
}

const markdownIt = new MarkdownIt({
  html: true,
  breaks: true,
})

const BAD_PROTO_RE = /^(vbscript|javascript|data):/
const GOOD_DATA_RE = /^data:image\/(gif|png|jpeg|webp);/

markdownIt.validateLink = function (url) {
  url = url.trim().toLowerCase()

  return BAD_PROTO_RE.test(url) ? (!!GOOD_DATA_RE.test(url)) : true
}

// 紧挨中文标点的 ** / ~~ 按强调识别，与发布端 goldmark-cjk-friendly 同规则
markdownIt.use(MarkdownItCjkFriendly)
markdownIt.use(MarkdownItKatex)
markdownIt.use(goldmarkHeadingIds)
markdownIt.use(MarkdownItTaskLists, {
  label: true,
  labelAfter: true,
})
markdownIt.use(MarkdownItMark)
markdownIt.use(MarkdownItSup)
markdownIt.use(MarkdownItSub)
markdownIt.use(MarkdownItAbbr)
markdownIt.use(MarkdownItFootnote)
markdownIt.use(MarkdownItEmoji)
markdownIt.use(MarkdownItImplicitFigures, {
  dataType: true, // <figure data-type="image">, default: false
  figcaption: false, // <figcaption>alternative text</figcaption>, default: false
  tabindex: true, // <figure tabindex="1+n">..., default: false
  link: false, // <a href="img.png"><img src="img.png"></a>, default: false
})

export default markdownIt
