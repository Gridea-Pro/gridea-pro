/**
 * 评论内容渲染测试：各评论平台返回的 HTML / Markdown 原文都要正确显示，且访客输入不能带来 XSS。
 *
 * 用法：npx tsx scripts/comment-render.mts
 */
import { JSDOM } from 'jsdom'

const dom = new JSDOM('<!doctype html><html><body></body></html>', { url: 'http://localhost' })
for (const k of ['window', 'document', 'navigator', 'HTMLElement', 'Element', 'Node', 'DocumentFragment', 'DOMParser']) {
  Object.defineProperty(globalThis, k, {
    value: (dom.window as unknown as Record<string, unknown>)[k],
    configurable: true,
    writable: true,
  })
}

const { renderCommentContent } = await import('../src/helpers/commentContent')

type Case = { name: string; input: string; want?: string[]; notWant?: string[] }

const cases: Case[] = [
  {
    name: 'Markdown 里夹带标签仍按 Markdown 渲染',
    input: '**粗体**<br>换行',
    want: ['<strong>粗体</strong>'],
  },
  {
    name: 'Waline 返回的 HTML 不再显示标签',
    input: '<p>Gridea又能复活了</p>\n',
    want: ['<p>Gridea又能复活了</p>'],
    notWant: ['&lt;p&gt;'],
  },
  {
    name: 'HTML 中的转义文字保持为文字',
    input: '<p>用 <code>&lt;div&gt;</code> 包起来</p>',
    want: ['<code>&lt;div&gt;</code>'],
  },
  {
    name: 'Markdown 原文渲染',
    input: '**粗体** 和 `代码`\n\n> 引用\n\n- 列表',
    want: ['<strong>粗体</strong>', '<code>代码</code>', '<blockquote>', '<li>列表</li>'],
  },
  {
    name: '紧挨中文标点的粗体',
    input: '**一家之言。**很有道理',
    want: ['<strong>一家之言。</strong>很有道理'],
  },
  {
    name: '「>引用」缺空格也识别为引用',
    input: '>被引用的话\n\n回复',
    want: ['<blockquote>'],
  },
  {
    name: '按实体转义返回的 Markdown 原文',
    input: '&gt; 引用\n\n**粗体**',
    want: ['<blockquote>', '<strong>粗体</strong>'],
  },
  {
    name: '表情短码渲染为表情图',
    input: '<p>好耶 :doge:</p>',
    want: ['class="wl-emoji"', 'weibo_doge.png'],
  },
  {
    name: 'HTML 中的脚本与事件属性被清除',
    input: '<p>hi<script>alert(1)</script><img src="x" onerror="alert(1)"></p>',
    want: ['<img src="x">'],
    notWant: ['<script', 'onerror'],
  },
  {
    name: 'javascript: 链接被清除',
    input: '<p><a href="javascript:alert(1)">点我</a></p>',
    notWant: ['javascript:'],
  },
  {
    name: 'Markdown 中的原始 HTML 不解析',
    input: '**粗体** <img src=x onerror=alert(1)>',
    want: ['<strong>粗体</strong>', '&lt;img'],
    notWant: ['<img'],
  },
  {
    name: '只保留平台自带的 class，剥掉应用样式类',
    input: '<p class="fixed inset-0 z-50">盖住界面</p><img class="wl-emoji big" src="a.png">',
    want: ['<p>盖住界面</p>', 'class="wl-emoji"'],
    notWant: ['fixed', 'inset-0', 'big'],
  },
  {
    name: '内联样式与表单元素被清除',
    input: '<p style="position:fixed">x</p><form><input></form><iframe src="https://a.com"></iframe>',
    notWant: ['style=', '<form', '<input', '<iframe'],
  },
]

let failed = 0
for (const c of cases) {
  const out = renderCommentContent(c.input)
  const problems = [
    ...(c.want ?? []).filter((w) => !out.includes(w)).map((w) => `缺少 ${w}`),
    ...(c.notWant ?? []).filter((w) => out.includes(w)).map((w) => `不应包含 ${w}`),
  ]
  if (problems.length) {
    failed++
    console.log(`✗ ${c.name}\n    ${problems.join('；')}\n    输出：${out}`)
  } else {
    console.log(`✓ ${c.name}`)
  }
}
console.log(`\n${cases.length - failed}/${cases.length} 通过`)
process.exit(failed ? 1 : 0)
