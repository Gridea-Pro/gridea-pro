/**
 * 无头 Markdown 往返测试台。
 *
 * 走的是 @tiptap/markdown 的 MarkdownManager —— 与生产环境
 * editor.getMarkdown() / setContent(md,'markdown') 完全同一条 parse/serialize 管线、
 * 同一套扩展 markdown 钩子，因此结论对生产忠实；但不创建 EditorView/插件，规避 jsdom 视图问题。
 *
 * 用法：
 *   npx tsx scripts/md-roundtrip.mts            # 合成方言样例
 *   npx tsx scripts/md-roundtrip.mts --posts    # 叠加真实 posts/*.md
 *   npx tsx scripts/md-roundtrip.mts --posts --verbose
 *
 * 通过判定：md -> parse -> serialize 与原文一致（按白名单规范化后）。
 */
import { JSDOM } from 'jsdom'
import fs from 'node:fs'
import path from 'node:path'

// ── jsdom 全局（DOMParser 等），必须在引入 @tiptap 之前 ──────────
const dom = new JSDOM('<!doctype html><html><body></body></html>', { url: 'http://localhost' })
const win = dom.window
for (const k of [
  'window', 'document', 'navigator', 'HTMLElement', 'Element', 'Node', 'DocumentFragment',
  'Text', 'Comment', 'DOMParser', 'XMLSerializer', 'getComputedStyle', 'NodeFilter', 'Range',
]) {
  const value = (win as unknown as Record<string, unknown>)[k]
  if (value === undefined) continue
  try {
    Object.defineProperty(globalThis, k, { value, configurable: true, writable: true })
  } catch {
    /* getter-only & non-configurable — skip */
  }
}

const { MarkdownManager } = await import('@tiptap/markdown')
const { buildExtensions } = await import('../src/components/editor/extensions/index.ts')
const { canonicalizeMarkdown } = await import('../src/components/editor/markdown/canonicalize.ts')
const { foldDetailsContent, foldAlignContent } = await import('../src/components/editor/markdown/foldDetails.ts')

const { createEditorMarked } = await import('../src/components/editor/markdown/marked.ts')

// 与生产 Markdown.configure 同一个 marked 配置（breaks + CJK 友好强调）
const manager = new (MarkdownManager as unknown as {
  new (o: { extensions: unknown[]; marked: unknown }): { parse(md: string): unknown; serialize(json: unknown): string }
})({
  extensions: buildExtensions({ content: '', placeholder: '', upload: async () => '' }),
  marked: createEditorMarked(),
})

// 结构合规：解析结果（含生产 setMarkdown 的 details/对齐折叠）必须满足编辑器 schema。
// 不合规的文档能显示、能序列化，但该段任何编辑（打字、删字、插图）都会抛
// "Invalid content for node ..." 并让整页崩溃——往返比对发现不了，必须单独校验。
const { getSchema } = await import('@tiptap/core')
const schema = getSchema(buildExtensions({ content: '', placeholder: '', upload: async () => '' }) as never)
function schemaError(md: string): string | null {
  const doc = manager.parse(md) as { content?: never[] }
  const d = foldDetailsContent(doc.content || [])
  const a = foldAlignContent(d.content)
  try {
    schema.nodeFromJSON({ type: 'doc', content: a.content }).check()
    return null
  } catch (e) {
    return (e as Error).message
  }
}

// 与生产 getMarkdown 同一条规范化管线
function roundtrip(md: string): string {
  const json = manager.parse(md)
  return canonicalizeMarkdown(manager.serialize(json))
}

/**
 * 白名单规范化（canonical form）——吸收 marked 序列化器确定性、幂等的良性改写，
 * 使比较只反映「语义漂移」。白名单项：尾空白、空行折叠、表格单元格内边距与分隔行、
 * 有序列表标记间距、无序列表标记 *|+ → -、主题分割线 ***|___ → ---。
 */
function canon(s: string): string {
  return normalizeColorTokens(s)
    .replace(/\r\n/g, '\n')
    .split('\n')
    .map((line) => {
      let l = line.replace(/[ \t]+$/g, '')
      // 主题分割线
      if (/^\s*([*_-])[ \t]*(\1[ \t]*){2,}$/.test(l)) return '---'
      // 表格行：裁剪单元格内边距 + 规范分隔行 dash 数
      if (/^\s*\|.*\|\s*$/.test(l)) {
        const cells = l.trim().replace(/^\||\|$/g, '').split('|').map((c) => {
          const t = c.trim()
          const m = t.match(/^(:?)-+(:?)$/)
          return m ? `${m[1]}---${m[2]}` : t
        })
        return `|${cells.join('|')}|`
      }
      // 有序列表标记间距：N.   x -> N. x
      l = l.replace(/^(\s*\d+[.)])[ \t]+/, '$1 ')
      // 无序列表标记统一为 -
      l = l.replace(/^(\s*)[*+][ \t]+/, '$1- ').replace(/^(\s*)-[ \t]+/, '$1- ')
      return l
    })
    .join('\n')
    .replace(/\n{3,}/g, '\n\n')
    .replace(/\n+$/g, '')
    .trim()
}
const norm = canon

function firstDiff(a: string, b: string): string {
  const la = a.split('\n')
  const lb = b.split('\n')
  const n = Math.max(la.length, lb.length)
  for (let i = 0; i < n; i++) {
    if (la[i] !== lb[i]) {
      return `  line ${i + 1}:\n    expect: ${JSON.stringify(la[i])}\n    actual: ${JSON.stringify(lb[i])}`
    }
  }
  return '  (only trailing differences)'
}

// expect 缺省时期望与 md 一致；给出 expect 表示「可接受的确定性规范化形态」
const SAMPLES: Array<{ name: string; md: string; expect?: string }> = [
  { name: 'heading', md: '# H1\n\n## H2\n\n### H3' },
  { name: 'emphasis', md: 'a **bold** and *italic* and `code` and ~~strike~~ text' },
  { name: 'cjk-bold-punct', md: '他说**一家之言。**很有道理' },
  { name: 'cjk-bold-quote', md: '这是**“引用”**吧' },
  { name: 'cjk-strike-punct', md: '~~删掉。~~后面' },
  { name: 'highlight', md: 'a ==marked== word' },
  { name: 'highlight-spaces', md: 'a ==b and c== word' },
  { name: 'subsup', md: 'H~2~O and x^2^' },
  { name: 'inline-math', md: 'inline $E=mc^2$ here' },
  { name: 'block-math', md: '$$\n\\int_0^1 x dx\n$$' },
  { name: 'emoji-unicode', md: 'hello 😄 ❤️ 🚀 world' },
  { name: 'emoji-shortcode', md: 'hello :smile: world', expect: 'hello 😄 world' },
  { name: 'more-break', md: 'intro\n\n<!-- more -->\n\nbody' },
  { name: 'footnote', md: 'text with note[^1]\n\n[^1]: the note' },
  { name: 'footnote-dup-ref', md: 'see[^1] and again[^1] here\n\n[^1]: shared note' },
  { name: 'task-list', md: '- [ ] todo\n- [x] done' },
  { name: 'bullet-list', md: '- one\n- two\n  - nested' },
  { name: 'ordered-list', md: '1. one\n2. two' },
  { name: 'blockquote', md: '> quoted line' },
  { name: 'code-block', md: '```js\nconst a = 1\n```' },
  { name: 'mermaid', md: '```mermaid\ngraph TD\n  A --> B\n```' },
  { name: 'link', md: 'see [Gridea](https://gridea.pro)' },
  { name: 'image', md: '![alt](/post-images/x.png)' },
  // 与文字/其他图片同行的图片（Markdown 图片是行内元素）：必须可编辑、原样往返
  { name: 'image-inline-text', md: '文字 ![图标](https://e.com/x.png) 文字' },
  { name: 'image-side-by-side', md: '![a](/post-images/a.png) ![b](/post-images/b.png)' },
  { name: 'image-caption-next-line', md: '![照片](/post-images/x.png)\n图：说明文字' },
  { name: 'image-linked', md: '[![徽章](https://e.com/badge.svg)](https://e.com)' },
  { name: 'image-in-heading', md: '## 标题 ![图标](https://e.com/x.png)' },
  { name: 'image-in-list', md: '- 项目 ![图标](https://e.com/x.png)' },
  { name: 'image-in-quote', md: '> 引用 ![图标](https://e.com/x.png) 文字' },
  { name: 'image-in-table', md: '| a | b |\n| --- | --- |\n| ![图](/post-images/x.png) | 2 |' },
  { name: 'image-width-inline-text', md: '文字 <img src="/post-images/x.png" alt="" width="64"> 文字' },
  // 同一链接里的文字 + 图片：序列化器只为文本输出链接标记，图片由自身包裹，故拆成两个同址链接（无损、稳定）
  { name: 'image-linked-with-text', md: '[看图 ![图](/post-images/x.png)](https://e.com)', expect: '[看图](https://e.com) [![图](/post-images/x.png)](https://e.com)' },
  { name: 'image-linked-title', md: '[![图](/post-images/x.png "说明")](https://e.com "链接标题")' },
  // 危险协议的图片链接：链接丢弃，图片保留
  // 行内代码与其他格式叠加：必须结构合规，且代码保持在最内层
  { name: 'code-in-bold', md: '加粗 **前 `代码` 后** 文字' },
  { name: 'code-bold-only', md: '**`main.less`**' },
  { name: 'code-in-italic', md: '*`斜体代码`*' },
  { name: 'code-in-strike', md: '~~`删除代码`~~' },
  { name: 'code-in-highlight', md: '==`高亮代码`==' },
  { name: 'code-in-link', md: '[`代码链接`](https://e.com)' },
  { name: 'image-linked-unsafe', md: '[![图](/post-images/x.png)](javascript:alert(1))', expect: '![图](/post-images/x.png)' },
  // 带宽度图片：序列化为 <img>（goldmark unsafe 可发布），无宽度保持 ![]()
  { name: 'image-width', md: '<img src="/post-images/x.png" alt="截图" width="640">' },
  // 居中图片：对齐包裹（manager 直通路径走 raw-html 三段式）
  { name: 'image-center', md: '<div style="text-align: center">\n\n![图](/post-images/x.png)\n\n</div>' },
  { name: 'hr', md: 'a\n\n---\n\nb' },
  { name: 'table', md: '| a | b |\n| --- | --- |\n| 1 | 2 |' },
  { name: 'table-pipe', md: '| a | `x \\| y` | b |\n| --- | --- | --- |\n| 1 | 2 | 3 |' },
  // 单元格里的反斜杠与竖线组合：竖线转义只处理 |，转义反斜杠（\\）必须原样保留且幂等
  { name: 'table-backslash', md: '| path | note |\n| --- | --- |\n| C:\\\\dir\\\\ | a \\\\ b |' },
  { name: 'table-backslash-pipe', md: '| a | b |\n| --- | --- |\n| x \\\\\\| y | z |' },
  { name: 'table-code-backslash', md: '| a | b |\n| --- | --- |\n| `C:\\dir\\` | `\\|` |' },
  { name: 'soft-break', md: 'line one\nline two' },
  { name: 'raw-html', md: '<div class="x">raw block</div>' },
  // 颜色/字号/带色高亮：内联 HTML 往返（textStyle/highlight 序列化层）
  { name: 'color-span', md: '带 <span style="color: #f5222d">红色</span> 文本' },
  { name: 'fontsize-span', md: '字号 <span style="font-size: 20px">大字</span> 文本' },
  { name: 'color-fontsize-span', md: '组合 <span style="color: #1890ff; font-size: 18px">蓝大</span> 文本' },
  { name: 'mark-color', md: '高亮 <mark style="background-color: #ffff00">黄底</mark> 文本' },
  { name: 'gradient-span', md: '渐变 <span style="background-image: linear-gradient(132deg, rgb(36, 73, 254) 0%, rgb(202, 75, 167) 100%); -webkit-background-clip: text; background-clip: text; -webkit-text-fill-color: transparent; color: transparent">文字</span> 后' },
  { name: 'gradient-mark', md: '渐变高亮 <mark style="background-image: linear-gradient(132deg, rgb(255, 65, 108) 0%, rgb(255, 75, 43) 100%);">文字</mark> 后' },
  // 对齐包裹（manager 直通路径走 raw-html 三段式）
  { name: 'align-center', md: '<div style="text-align: center">\n\n居中 **段落** 内容\n\n</div>' },
  { name: 'align-right-heading', md: '<div style="text-align: right">\n\n## 右对齐标题\n\n</div>' },
  // details 在 manager 直通路径（无折叠）下的 raw-html 三段式往返
  { name: 'details-raw', md: '<details>\n<summary>T</summary>\n\nbody\n\n</details>' },
  // 转义保真：转义字符不得丢失（反斜杠会规范化掉，字面字符保留）
  { name: 'escape-dollar', md: 'it costs \\$5 and \\$6 total', expect: 'it costs $5 and $6 total' },
  { name: 'escape-pipe', md: 'a \\| b \\| c', expect: 'a | b | c' },
  // Tiptap 3.30+ 序列化保留源码里的反斜杠转义（3.24 会改写为 C:\temp\x，且会丢掉 \* 这类必要转义）
  { name: 'escape-backslash', md: 'path C:\\\\temp\\\\x' },
  { name: 'escape-punct', md: 'a \\* b and \\_c\\_' },
  // HTML 实体：正文中的 < > & 不得被编码为实体
  { name: 'entities', md: 'if a < b && c > d then' },
  // < 后随字母时以 \< 存储：原文 `<T>` 在 CommonMark 里是原始 HTML 标签（发布后被吞掉），
  // 编辑器却按字面显示；\< 让发布结果与编辑器所见一致，且不可开启标签
  { name: 'entities-generic', md: 'List<T> and Map<K, V> generics', expect: 'List\\<T> and Map\\<K, V> generics' },
  { name: 'entities-generic-escaped', md: 'List\\<T> and a<b' , expect: 'List\\<T> and a\\<b' },
  { name: 'entities-compare-eol', md: 'x >= 1 and y <= 2 and z <' },
  // 相连的 << / >> 须转义第一个，否则发布端 Typographer 排成 « »
  { name: 'entities-arrows', md: 'a <- b, c << d, e<=f, g >> h', expect: 'a <- b, c \\<< d, e\\<=f, g \\>> h' },
  // 字面实体文本须原样往返，不得在下次加载时被解码成 < &
  { name: 'entities-literal-text', md: 'write &amp;lt; or &amp;amp; to escape' },
  { name: 'entities-ampersand', md: 'Tom & Jerry, R&D, a && b' },
  // 行首字面 > 须保持转义，否则变成引用块
  { name: 'gt-line-start', md: '\\> not a quote' },
  { name: 'gt-list-item', md: '- \\> item text' },
  { name: 'entity-in-code', md: 'use `a < b` inline code' },
  // flanking：成对比较运算符不得被误判为方言
  { name: 'eq-compare', md: 'assert a == b and c == d here' },
  // 单 ~ 含空格不再被误判为下标（flanking 修复）；注意 marked 会把它当删除线（见 spec-notes 已知边界），
  // 与 Gridea 的「字面」有分歧，但无损、稳定。
  { name: 'tilde-spaces', md: 'range ~a to b~ text', expect: 'range ~~a to b~~ text' },
  { name: 'caret-spaces', md: 'use ^a or b^ text' },
  // 围栏内的表格状文本不得被规整
  { name: 'fenced-table', md: '```\n| not | a | table |\n|-----|---|-------|\n```' },
]

const usePosts = process.argv.includes('--posts')
const verbose = process.argv.includes('--verbose')

const cases = [...SAMPLES]
if (usePosts) {
  const dir = '/Users/eric/Documents/Gridea Pro/posts'
  if (fs.existsSync(dir)) {
    for (const f of fs.readdirSync(dir).filter((x) => x.endsWith('.md'))) {
      let body = fs.readFileSync(path.join(dir, f), 'utf8')
      const m = body.match(/^---\n[\s\S]*?\n---\n?/)
      if (m) body = body.slice(m[0].length)
      cases.push({ name: `post:${f}`, md: body.trim() })
    }
  }
}

/** 词/URL 级 token（须含字母或数字），用于检测真实内容丢失（对重排/重格式化不敏感） */
function words(s: string): string[] {
  // 先去掉 Markdown 反斜杠转义（list\_posts ≡ list_posts，渲染结果相同），否则会把补转义误报为丢字
  s = s.replace(/\\([\\`*_{}[\]()#+\-.!|~<>])/g, '$1')
  return (s.match(/[\p{L}\p{N}_./:@#$<>&-]{1,}/gu) || []).filter((w) => /[\p{L}\p{N}]/u.test(w))
}
const ENTITY_RE = /&(amp|lt|gt|quot|apos|#0?39);/g
function entityCount(s: string): number {
  return (s.match(ENTITY_RE) || []).length
}
/**
 * rgb(r, g, b) → #rrggbb。序列化侧统一把颜色规范成小写 hex
 * （见 RichTextStyle.ts 的 normalizeCssColor），因为 DOM 的 style getter 读出来
 * 一律是 rgb()，不转回去的话用户设的 hex 颜色每开一次文章就漂移一次。
 * 存量 .md 里的 rgb 写法会被一次性归一化成 hex——等价改写，不是内容丢失。
 */
function normalizeColorTokens(s: string): string {
  return s.replace(
    /rgb\(\s*(\d+)\s*,\s*(\d+)\s*,\s*(\d+)\s*\)/g,
    (_m, r: string, g: string, b: string) =>
      `#${[r, g, b].map((n) => (+n).toString(16).padStart(2, '0')).join('')}`,
  )
}

function missingWords(from: string, to: string): string[] {
  const count = (arr: string[]) => {
    const m = new Map<string, number>()
    for (const w of arr) m.set(w, (m.get(w) || 0) + 1)
    return m
  }
  const a = count(words(normalizeColorTokens(from)))
  const b = count(words(normalizeColorTokens(to)))
  const miss: string[] = []
  for (const [w, c] of a) {
    const c2 = b.get(w) || 0
    for (let i = 0; i < c - c2; i++) miss.push(w)
  }
  return miss
}

let idem1 = 0 // 一次保存即稳定（out1===out2）
let stable = 0 // 收敛到不动点（out2===out3）——至多重格式化一次后永久稳定
let lossless = 0
let exactPass = 0
const fails: Array<{ name: string; kind: string; detail: string }> = []
for (const c of cases) {
  let out1: string
  let out2: string
  let out3: string
  try {
    out1 = roundtrip(c.md)
    out2 = roundtrip(out1)
    out3 = roundtrip(out2)
  } catch (e) {
    fails.push({ name: c.name, kind: 'THREW', detail: `  ${(e as Error).message}` })
    continue
  }
  const invalid = schemaError(c.md)
  if (invalid) {
    fails.push({ name: c.name, kind: 'INVALID-SCHEMA', detail: `  ${invalid.slice(0, 160)}` })
    continue
  }
  const isSample = !c.name.startsWith('post:')
  const target = c.expect ?? c.md
  const onePass = out1 === out2
  const converged = out2 === out3
  const miss = missingWords(isSample && c.expect ? target : c.md, out1)
  const addedEntities = entityCount(out1) - entityCount(c.md)
  const exact = norm(out1) === norm(target)
  if (onePass) idem1++
  if (converged) stable++
  if (!miss.length && addedEntities <= 0) lossless++
  if (exact) exactPass++
  // 合成样例：要求精确匹配 expect（dialect 正确性）；真实 posts：要求无丢失/无新增实体 + 稳定
  if (!converged) fails.push({ name: c.name, kind: 'UNSTABLE', detail: firstDiff(out2, out3) })
  else if (miss.length) fails.push({ name: c.name, kind: 'CONTENT-LOSS', detail: `  missing(${miss.length}): ${miss.slice(0, 10).join(' · ')}` })
  else if (addedEntities > 0) fails.push({ name: c.name, kind: 'ENTITY-ENCODED', detail: `  +${addedEntities} HTML 实体被引入: ${(out1.match(ENTITY_RE) || []).slice(0, 6).join(' ')}` })
  else if (isSample && !exact) fails.push({ name: c.name, kind: 'DIALECT', detail: firstDiff(norm(target), norm(out1)) })
  else if (!onePass && verbose) fails.push({ name: c.name, kind: 'reformat-once', detail: firstDiff(out1, out2) })
  else if (!exact && verbose) fails.push({ name: c.name, kind: 'reformat', detail: firstDiff(norm(target), norm(out1)) })
}

// ── Details 折叠/序列化幂等测试（编辑器 I/O 路径，无需 EditorView）──────────
// manager 往返本身走 raw-html 形态（在上面的 SAMPLES 里已覆盖）；这里额外验证
// 「折叠成 details 节点 → 序列化回 <details> → 再解析折叠」整条编辑器链路幂等且无损。
function testDetails() {
  const cases = [
    {
      name: 'details-basic',
      md: '<details open>\n<summary>注意</summary>\n\n正文段落\n\n- 项目 A\n- 项目 B\n\n</details>',
    },
    {
      name: 'details-closed',
      md: '<details>\n<summary>展开看代码</summary>\n\n```js\nconst a = 1\n```\n\n</details>',
    },
    // summary 含 HTML 实体（已转义形态）：折叠解码 → 再序列化转义 应稳定回到同一形态
    {
      name: 'details-summary-entities',
      md: '<details>\n<summary>Title with &lt;tag&gt; &amp; x</summary>\n\nbody\n\n</details>',
    },
    // 多行 summary（marked 仍作单个 html token，OPEN_RE 的 [\\s\\S]*? 跨行匹配）
    {
      name: 'details-summary-multiline',
      md: '<details>\n<summary>第一行\n第二行</summary>\n\nbody\n\n</details>',
    },
  ]
  for (const c of cases) {
    try {
      // 1) manager 解析 → rawHtml(开)+正文+rawHtml(闭)
      const doc1 = manager.parse(c.md) as any
      // 2) 折叠成 details 节点
      const { content, changed } = foldDetailsContent(doc1.content || [])
      if (!changed) {
        fails.push({ name: c.name, kind: 'DETAILS', detail: '  未折叠出 details 节点（开/闭标签匹配失败）' })
        continue
      }
      const detailsNode = content.find((n: any) => n.type === 'details')
      if (!detailsNode) {
        fails.push({ name: c.name, kind: 'DETAILS', detail: '  折叠结果中无 details 节点' })
        continue
      }
      // 3) 序列化折叠后的文档 → <details> 文本（用生产 canonicalizeMarkdown，忠实于 getMarkdown，
      //    以捕捉实体反解等规范化交互；harness 局部 canon 不解码实体，会漏掉该类问题）
      const out1 = canonicalizeMarkdown(manager.serialize({ type: 'doc', content }))
      // 4) 再解析 + 折叠 + 序列化 → 幂等
      const doc2 = manager.parse(out1) as any
      const fold2 = foldDetailsContent(doc2.content || [])
      const out2 = canonicalizeMarkdown(manager.serialize({ type: 'doc', content: fold2.content }))
      if (out1 !== out2) {
        fails.push({ name: c.name, kind: 'DETAILS', detail: firstDiff(out1, out2) })
        continue
      }
      // 5) 无损：原文词级 token 不得丢失
      const miss = missingWords(c.md, out1)
      if (miss.length) {
        fails.push({ name: c.name, kind: 'DETAILS', detail: `  missing(${miss.length}): ${miss.slice(0, 8).join(' · ')}` })
        continue
      }
      // 6) 必须仍是 <details> HTML（可被 goldmark unsafe 发布）
      if (!/<details[^>]*>[\s\S]*<\/details>/.test(out1)) {
        fails.push({ name: c.name, kind: 'DETAILS', detail: '  序列化结果不含 <details> 标签' })
        continue
      }
    } catch (e) {
      fails.push({ name: c.name, kind: 'DETAILS', detail: `  ${(e as Error).message}` })
    }
  }

  // XSS 防护断言：summary 属性里的脚本必须被转义，绝不能原样进入 <summary>
  try {
    const malicious = `<script>alert('xss')</script>`
    const docJson = {
      type: 'doc',
      content: [
        {
          type: 'details',
          attrs: { summary: malicious, open: true },
          content: [{ type: 'paragraph', content: [{ type: 'text', text: 'body' }] }],
        },
      ],
    }
    // 必须走生产 canonicalizeMarkdown：它会反解正文实体，但 summary 标记行须豁免，否则转义被撤销
    const serialized = canonicalizeMarkdown(manager.serialize(docJson))
    if (serialized.includes('<script>')) {
      fails.push({ name: 'details-xss-escape', kind: 'DETAILS', detail: '  canonicalize 后 summary 仍含可执行 <script>，存在已发布页面 XSS' })
    }
    if (!serialized.includes('&lt;script&gt;')) {
      fails.push({ name: 'details-xss-escape', kind: 'DETAILS', detail: '  summary 未保持 &lt;script&gt; 转义形态' })
    }
  } catch (e) {
    fails.push({ name: 'details-xss-escape', kind: 'DETAILS', detail: `  ${(e as Error).message}` })
  }
}
testDetails()

// ── 正文实体还原的 XSS 不变量 ──────────
// 后端发布走 goldmark.WithUnsafe()，正文里任何能开启 HTML 的未转义 < 都是存储型 XSS。
// 正文文本节点（用户在编辑器里敲的字面）经 serialize → canonicalize 后不得出现可开启标签的 <，
// 且重新解析须得到同样的文本。
function testEntityXss() {
  const texts = [
    `<script>alert('xss')</script>`,
    `<img src=x onerror=alert(1)>`,
    `\\<script>alert(1)</script>`, // 字面反斜杠 + 标签：不得变成 \\<script>（转义反斜杠后暴露 <）
    `a <!-- comment --> b`,
    `<https://evil.example>`,
    `</p><script>x</script>`,
  ]
  const OPENER_RE = /(?:^|[^\\])(?:\\\\)*<[A-Za-z!/?]/
  for (const text of texts) {
    const name = `entity-xss: ${text}`
    try {
      const docJson = { type: 'doc', content: [{ type: 'paragraph', content: [{ type: 'text', text }] }] }
      const out = canonicalizeMarkdown(manager.serialize(docJson))
      if (OPENER_RE.test(out)) {
        fails.push({ name, kind: 'DETAILS', detail: `  输出含可开启 HTML 的未转义 <：${JSON.stringify(out)}` })
        continue
      }
      const back = (manager.parse(out) as any).content?.[0]?.content?.map((n: any) => n.text).join('')
      if (back !== text) {
        fails.push({ name, kind: 'DETAILS', detail: `  重新解析不一致：${JSON.stringify(back)}` })
      }
    } catch (e) {
      fails.push({ name, kind: 'DETAILS', detail: `  ${(e as Error).message}` })
    }
  }
}
testEntityXss()

// ── 对齐折叠/序列化幂等测试（编辑器 I/O 路径）──────────
function testAlign() {
  const cases = [
    { name: 'align-fold-center', md: '<div style="text-align: center">\n\n居中段落 **加粗**\n\n</div>', align: 'center', type: 'paragraph' },
    { name: 'align-fold-heading', md: '<div style="text-align: right">\n\n## 右对齐标题\n\n</div>', align: 'right', type: 'heading' },
  ]
  for (const c of cases) {
    try {
      const doc1 = manager.parse(c.md) as any
      const { content, changed } = foldAlignContent(doc1.content || [])
      if (!changed) {
        fails.push({ name: c.name, kind: 'DETAILS', detail: '  未折叠出对齐属性（开/闭 div 匹配失败）' })
        continue
      }
      const block = content.find((n: any) => n.type === c.type)
      if (!block || block.attrs?.textAlign !== c.align) {
        fails.push({ name: c.name, kind: 'DETAILS', detail: `  折叠后 ${c.type}.textAlign=${block?.attrs?.textAlign}，期望 ${c.align}` })
        continue
      }
      const out1 = canonicalizeMarkdown(manager.serialize({ type: 'doc', content }))
      const doc2 = manager.parse(out1) as any
      const fold2 = foldAlignContent(doc2.content || [])
      const out2 = canonicalizeMarkdown(manager.serialize({ type: 'doc', content: fold2.content }))
      if (out1 !== out2) {
        fails.push({ name: c.name, kind: 'DETAILS', detail: firstDiff(out1, out2) })
        continue
      }
      const miss = missingWords(c.md, out1)
      if (miss.length) {
        fails.push({ name: c.name, kind: 'DETAILS', detail: `  missing: ${miss.slice(0, 8).join(' · ')}` })
        continue
      }
      if (!/text-align:\s*(center|right)/.test(out1)) {
        fails.push({ name: c.name, kind: 'DETAILS', detail: '  序列化结果未保留 text-align 包裹' })
      }
    } catch (e) {
      fails.push({ name: c.name, kind: 'DETAILS', detail: `  ${(e as Error).message}` })
    }
  }
}
testAlign()

// ── CJK 友好强调：紧挨中文标点的 ** / ~~ 必须解析成强调，而不是字面星号 ──
function testCjkEmphasis() {
  const cases = [
    { name: 'cjk-bold-mark', md: '他说**一家之言。**很有道理', mark: 'bold', text: '一家之言。' },
    { name: 'cjk-bold-quote-mark', md: '这是**“引用”**吧', mark: 'bold', text: '“引用”' },
    { name: 'cjk-italic-mark', md: '*斜体。*后', mark: 'italic', text: '斜体。' },
    { name: 'cjk-strike-mark', md: '~~删掉。~~后面', mark: 'strike', text: '删掉。' },
    // 拉丁文仍按 CommonMark：不应被识别为强调
    { name: 'latin-bold-unchanged', md: 'a **b.**c', mark: null, text: 'a **b.**c' },
  ]
  for (const c of cases) {
    const doc = manager.parse(c.md) as any
    const inline: any[] = doc.content?.[0]?.content ?? []
    const hit = c.mark
      ? inline.find((n) => n.text === c.text && n.marks?.some((m: any) => m.type === c.mark))
      : inline.length === 1 && inline[0].text === c.text && !inline[0].marks?.length
    if (!hit) {
      fails.push({ name: c.name, kind: 'DIALECT', detail: `  解析结果：${JSON.stringify(inline)}` })
    }
  }
}
testCjkEmphasis()

// ── 编辑器交互产物的序列化健壮性（markdown 解析不会产生这些形态，必须单独构造）──
// 空段落曾触发 renderChildren(node) 无 content 时的无限递归（栈溢出 → getMarkdown 返回空）
try {
  const out = manager.serialize({
    type: 'doc',
    content: [
      { type: 'paragraph' },
      { type: 'image', attrs: { src: '/post-images/x.png', alt: null, title: null } },
      { type: 'paragraph' },
      { type: 'heading', attrs: { level: 2 } },
    ],
  })
  if (typeof out !== 'string') {
    fails.push({ name: 'empty-block-serialize', kind: 'DETAILS', detail: '  序列化返回非字符串' })
  }
} catch (e) {
  fails.push({ name: 'empty-block-serialize', kind: 'DETAILS', detail: `  ${(e as Error).message}` })
}

// 硬门槛：无 THREW/UNSTABLE/CONTENT-LOSS/ENTITY-ENCODED/DIALECT/DETAILS。1-pass/exact 仅信息性。
const GATING = new Set(['INVALID-SCHEMA', 'THREW', 'UNSTABLE', 'CONTENT-LOSS', 'ENTITY-ENCODED', 'DIALECT', 'DETAILS'])
const blocking = fails.filter((f) => GATING.has(f.kind))
console.log(
  `\n==== stable ${stable}/${cases.length} | lossless ${lossless}/${cases.length} | 1-pass-idempotent ${idem1}/${cases.length} | exact ${exactPass}/${cases.length} ====`,
)
for (const f of fails) console.log(`\n✗ [${f.kind}] ${f.name}\n${f.detail}`)
console.log(`\n${blocking.length ? `FAIL: ${blocking.length} blocking issue(s)` : 'PASS: no blocking issues'}`)
process.exit(blocking.length ? 1 : 0)
