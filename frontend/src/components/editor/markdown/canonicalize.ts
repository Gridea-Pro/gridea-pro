/**
 * 把 Markdown 规整为「幂等的规范形式」：
 * - 表格：单元格最小内边距 `| a | b |`、分隔行 `---`、单元格内字面 `|` 转义为 `\|`，
 *   消除 marked 在表格列宽（尤其 CJK）上的非幂等抖动；
 * - HTML 实体：marked 序列化会把正文里的 `& < > " '` 编码成实体，这里在「非代码」区域还原为
 *   语义等价、最可读的字面（规则与安全不变量见 decodeTextEntities），避免改写用户源文件；
 * - 去行尾空白、去首尾空行。
 *
 * 全程**围栏代码块感知**（``` / ~~~）：围栏内一律原样，不做表格识别与实体反解。
 * 单元格/行内的代码跨度（`...`）也受保护。
 */

// 行首结构前缀（缩进、引用 >、列表标记）：其后的 > 会被解析成引用块，不能还原为字面。
const LINE_START_PREFIX_RE = /^\s*(?:(?:>|[*+-]|\d+[.)])\s*)*$/
// < 之后只有 = - 组成的串再接空白/行尾（a < b、x <= y、a <- b）：HTML 需紧跟字母或 ! / ?，
// 自动链接不含空白且必须以 > 结束，因此这些形态都不可能开启任何结构，可以保留字面 <。
// 不含 <：发布端 Typographer 会把相连的 << / >> 排成 « »，须转义其中第一个。
const SAFE_LT_TAIL_RE = /^[=-]*(?:\s|$)/
// &amp; 之后若紧跟实体名，还原成 & 会让字面文本 "&lt;" 在下次加载时被当成实体解码。
const ENTITY_TAIL_RE = /^(?:[a-zA-Z][a-zA-Z0-9]*|#\d+|#[xX][0-9a-fA-F]+);/

/**
 * 把序列化器输出的实体还原为最可读、且语义不变的 Markdown 字面。单遍扫描，各实体互不串扰。
 *
 * 安全不变量：输出中任何未转义的 `<` 之后只能是 `=-` 串再接空白或行尾（SAFE_LT_TAIL_RE），
 * 因而不可能开启 HTML 标签、注释、自动链接——后端发布走 goldmark.WithUnsafe() 会把原始 HTML
 * 当真渲染，`<` 一旦被还原成可开启标签的形态，"加载→保存"就能把 &lt;script&gt; 样例变成存储型 XSS。
 * - `&lt;`：后随 SAFE_LT_TAIL_RE → `<`；前一字符是 `\` → 保留实体（避免 `\\<` 把反斜杠吃掉后暴露 `<`）；
 *   其余 → `\<`（CommonMark 反斜杠转义，渲染为字面 <，编辑器重新加载也解析为 <）。
 * - `&gt;`：紧跟 `\` → 保留实体；位于行首结构前缀之后（会变引用块）或后随另一个 `>` → `\>`；
 *   其余 → `>`。
 *   `>` 自身不能开启任何 HTML 结构。
 * - `&amp;`：后随实体名 → 保留；其余 → `&`。引号实体 → 字面引号。
 */
function decodeTextEntities(s: string, atLineStart: boolean): string {
  let out = ''
  let i = 0
  while (i < s.length) {
    if (s[i] !== '&') {
      out += s[i]
      i++
      continue
    }
    const rest = s.slice(i)
    const m = rest.match(/^&(?:lt|gt|amp|quot|apos|#0?39);/)
    if (!m) {
      out += '&'
      i++
      continue
    }
    const ent = m[0]
    const after = s.slice(i + ent.length)
    const prevIsBackslash = out.endsWith('\\')
    switch (ent) {
      case '&lt;':
        if (prevIsBackslash) out += ent
        else if (SAFE_LT_TAIL_RE.test(after)) out += '<'
        else out += '\\<'
        break
      case '&gt;':
        if (prevIsBackslash) out += ent
        else if (atLineStart && LINE_START_PREFIX_RE.test(out)) out += '\\>'
        else if (/^(?:&gt;|>)/.test(after))
          out += '\\>' // >> 防 Typographer 排成 »
        else out += '>'
        break
      case '&amp;':
        out += ENTITY_TAIL_RE.test(after) ? ent : '&'
        break
      default:
        out += ent === '&quot;' ? '"' : "'"
    }
    i += ent.length
  }
  return out
}

/** 仅在非行内代码（`...`/``..``）段反解实体 */
function decodeEntitiesOutsideCode(line: string, isLine = true): string {
  const parts = line.split(/(`+)/)
  let fence = ''
  let result = ''
  for (const [idx, p] of parts.entries()) {
    if (/^`+$/.test(p)) {
      if (!fence) fence = p
      else if (p === fence) fence = ''
      result += p
      continue
    }
    result += fence ? p : decodeTextEntities(p, isLine && idx === 0)
  }
  return result
}

/** 按未转义、且不在行内代码跨度内的 `|` 切分单元格（支持多反引号 run） */
function splitRow(row: string): string[] {
  const s = row.trim().replace(/^\|/, '').replace(/\|$/, '')
  const cells: string[] = []
  let cur = ''
  let fence = ''
  let i = 0
  while (i < s.length) {
    const ch = s[i]
    // 反斜杠转义：代码 span 内只有 \| 成对（GFM 先切单元格再解析行内），其余反斜杠是字面量——
    // 否则 `C:\dir\` 结尾的 \` 会被当成转义吞掉闭合反引号，整行单元格被并成一格。
    if (ch === '\\' && i + 1 < s.length && (!fence || s[i + 1] === '|')) {
      cur += ch + s[i + 1]
      i += 2
      continue
    }
    if (ch === '`') {
      let j = i
      while (j < s.length && s[j] === '`') j++
      const run = s.slice(i, j)
      if (!fence) fence = run
      else if (run === fence) fence = ''
      cur += run
      i = j
      continue
    }
    if (ch === '|' && !fence) {
      cells.push(cur.trim())
      cur = ''
      i++
      continue
    }
    cur += ch
    i++
  }
  cells.push(cur.trim())
  return cells
}

function isSeparatorRow(row: string): boolean {
  const cells = splitRow(row)
  return cells.length > 0 && cells.every((c) => /^:?-{1,}:?$/.test(c))
}

/** 单元格内字面 | 统一转义为 \|（GFM 表格安全），幂等 */
function escapeCellPipes(c: string): string {
  return c.replace(/\\\|/g, '|').replace(/\|/g, '\\|')
}

function isTableRow(s: string | undefined): boolean {
  // 仅认定顶层（最多 3 空格缩进、无 > 前缀）的表格，避免误伤引用/列表内的伪表格
  return !!s && /^\s{0,3}\|.*\|/.test(s.trimEnd())
}

// 折叠面板 raw-html 标记行（<details>/<summary>…</summary>/</details>）：
// 这些是 HTML 而非正文，summary 里的实体是 Details.ts 刻意转义的（防 XSS / 防 <、& 破坏结构），
// 不可像正文那样反解回字面，否则会重新注入可执行 HTML。
function isRawHtmlMarkerLine(t: string): boolean {
  return /^<\/?details\b/i.test(t) || /^<summary>/i.test(t) || /<\/summary>\s*$/i.test(t)
}

// 任何含原始 HTML 标签的行都豁免实体反解。原因：反解引号实体（&quot; / &#39;）在 HTML 属性值里
// 会把转义的引号变回真引号，闭合属性并注入事件处理器，例如
// `<div title="&quot; onmouseover=alert(1) x=&quot;">` 经反解后 title 提前闭合、onmouseover 生效，
// 后端 goldmark.WithUnsafe() 当真属性渲染 → 存储型 XSS（仅"加载→保存"即触发）。
// 对 HTML 行保留实体字面即可，goldmark 会正确显示，且不可执行。
function containsRawHtmlTag(t: string): boolean {
  return /<\/?[a-zA-Z][\w-]*(?:\s|>|\/|$)/.test(t)
}

function normalizeTable(block: string[]): string[] {
  if (block.length < 2 || !isSeparatorRow(block[1])) return block
  const rows = block.map(splitRow)
  const cols = rows[0].length
  // 分隔行列数须与表头一致，否则不认定为可规整表格
  if (rows[1].length !== cols) return block
  const sep = rows[1].map((c) => `${c.startsWith(':') ? ':' : ''}---${c.endsWith(':') ? ':' : ''}`)
  const fmt = (cells: string[]) =>
    `| ${cells.map((c) => escapeCellPipes(decodeEntitiesOutsideCode(c, false))).join(' | ')} |`
  return [fmt(rows[0]), fmt(sep), ...rows.slice(2).map(fmt)]
}

export function canonicalizeMarkdown(md: string): string {
  const lines = md.replace(/\r\n/g, '\n').split('\n')
  const out: string[] = []
  let inFence = false
  let fenceChar = ''
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i]
    const fenceMatch = line.match(/^\s{0,3}(```+|~~~+)/)
    if (fenceMatch) {
      const ch = fenceMatch[1][0]
      if (!inFence) {
        inFence = true
        fenceChar = ch
        out.push(line.replace(/[ \t]+$/g, ''))
        continue
      } else if (ch === fenceChar) {
        inFence = false
        out.push(line.replace(/[ \t]+$/g, ''))
        continue
      }
    }
    if (inFence) {
      out.push(line) // 围栏内原样
      continue
    }
    // 表格块：当前行是 | 行，下一行是分隔行
    if (isTableRow(line) && i + 1 < lines.length && isSeparatorRow(lines[i + 1])) {
      const block: string[] = []
      let j = i
      while (j < lines.length && isTableRow(lines[j])) {
        block.push(lines[j])
        j++
      }
      const normalized = normalizeTable(block)
      if (normalized !== block) {
        out.push(...normalized)
        i = j - 1
        continue
      }
    }
    const stripped = line.replace(/[ \t]+$/g, '')
    const t = stripped.trim()
    // details/summary 标记行，或任何含 HTML 标签的行：一律不反解实体，防止引号实体反解注入属性。
    const skipDecode = isRawHtmlMarkerLine(t) || containsRawHtmlTag(t)
    out.push(skipDecode ? stripped : decodeEntitiesOutsideCode(stripped))
  }
  return (
    out
      .join('\n')
      .replace(/\n{3,}/g, '\n\n')
      .replace(/^(?:[ \t]*\n)+/, '')
      .replace(/\s+$/g, '') + '\n'
  )
}
