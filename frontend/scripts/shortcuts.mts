/**
 * 统一快捷键分发与作用域仲裁单元测试。
 *
 * 用法：npx tsx scripts/shortcuts.mts
 */
import { JSDOM } from 'jsdom'

const dom = new JSDOM('<!doctype html><html><body><input id="title" /><div id="rich" contenteditable="true"><span id="inner">text</span></div><div id="plain">plain</div></body></html>', {
  url: 'http://localhost',
})
for (const k of ['window', 'document', 'navigator', 'HTMLElement', 'Element', 'Node', 'KeyboardEvent']) {
  Object.defineProperty(globalThis, k, {
    value: (dom.window as unknown as Record<string, unknown>)[k],
    configurable: true,
    writable: true,
  })
}

const {
  createShortcutManager,
  isEditableTarget,
  matchShortcut,
  parseShortcut,
} = await import('../src/helpers/shortcuts')

type TestCase = { name: string; run: () => void }

function assert(cond: unknown, msg: string): void {
  if (!cond) throw new Error(msg)
}

function makeEvent(
  overrides: Partial<{
    key: string
    code: string
    ctrlKey: boolean
    metaKey: boolean
    shiftKey: boolean
    altKey: boolean
    isComposing: boolean
    keyCode: number
    defaultPrevented: boolean
    target: EventTarget | null
  }> = {},
) {
  let prevented = overrides.defaultPrevented ?? false
  return {
    key: overrides.key ?? '',
    code: overrides.code ?? '',
    ctrlKey: overrides.ctrlKey ?? false,
    metaKey: overrides.metaKey ?? false,
    shiftKey: overrides.shiftKey ?? false,
    altKey: overrides.altKey ?? false,
    isComposing: overrides.isComposing ?? false,
    keyCode: overrides.keyCode ?? 0,
    get defaultPrevented() {
      return prevented
    },
    target: overrides.target ?? dom.window.document.getElementById('plain'),
    preventDefault() {
      prevented = true
    },
  }
}

const cases: TestCase[] = [
  {
    name: 'parseShortcut 正确解析常规键与末尾 + 键',
    run: () => {
      const save = parseShortcut('Mod+S')
      assert(save.mod && save.key === 's' && !save.shift && !save.alt, 'Mod+S 解析失败')

      const zoomPlus = parseShortcut('Mod++')
      assert(zoomPlus.mod && zoomPlus.key === '+', 'Mod++ 解析失败')

      const sidebar = parseShortcut('Mod+\\')
      assert(sidebar.mod && sidebar.key === '\\', 'Mod+\\ 解析失败')

      const f11 = parseShortcut('F11')
      assert(!f11.mod && f11.key === 'f11', 'F11 解析失败')
    },
  },
  {
    name: '跨平台 Mod 映射：Windows 仅匹配 Ctrl，macOS 仅匹配 Meta',
    run: () => {
      const ctrlS = makeEvent({ key: 's', ctrlKey: true })
      const metaS = makeEvent({ key: 's', metaKey: true })
      assert(matchShortcut(ctrlS, 'Mod+S', false), 'Win 下 Ctrl+S 应命中 Mod+S')
      assert(!matchShortcut(metaS, 'Mod+S', false), 'Win 下 Meta+S 不应命中 Mod+S')
      assert(matchShortcut(metaS, 'Mod+S', true), 'macOS 下 Cmd+S 应命中 Mod+S')
      assert(!matchShortcut(ctrlS, 'Mod+S', true), 'macOS 下 Ctrl+S 不应命中 Mod+S')
    },
  },
  {
    name: '修饰键严格隔离：Ctrl+Shift+S（删除线）与 Ctrl+Alt+S 不误触 Mod+S 保存',
    run: () => {
      const strike = makeEvent({ key: 'S', ctrlKey: true, shiftKey: true })
      const altS = makeEvent({ key: 's', ctrlKey: true, altKey: true })
      const capsS = makeEvent({ key: 'S', ctrlKey: true, shiftKey: false })
      assert(!matchShortcut(strike, 'Mod+S', false), 'Ctrl+Shift+S 不得触发保存')
      assert(!matchShortcut(altS, 'Mod+S', false), 'Ctrl+Alt+S 不得触发保存')
      assert(matchShortcut(capsS, 'Mod+S', false), '开启 CapsLock 按 Ctrl+S 应正常触发保存')
    },
  },
  {
    name: '中文输入法组合态（isComposing / keyCode=229）不拦截快捷键',
    run: () => {
      assert(!matchShortcut(makeEvent({ key: 's', ctrlKey: true, isComposing: true }), 'Mod+S', false), 'isComposing 应跳过')
      assert(!matchShortcut(makeEvent({ key: 's', ctrlKey: true, keyCode: 229 }), 'Mod+S', false), 'keyCode=229 应跳过')
    },
  },
  {
    name: '中文全角标点模式下 Ctrl+\\ 与 Ctrl+, 通过物理键码兜底命中',
    run: () => {
      const cnBackslash = makeEvent({ key: '、', code: 'Backslash', ctrlKey: true })
      const cnComma = makeEvent({ key: '，', code: 'Comma', ctrlKey: true })
      assert(matchShortcut(cnBackslash, 'Mod+\\', false), '全角顿号应命中 Mod+\\')
      assert(matchShortcut(cnComma, 'Mod+,', false), '全角逗号应命中 Mod+,')
    },
  },
  {
    name: '缩放快捷键兼容主键盘 Shift+=（+）与小键盘 +',
    run: () => {
      assert(matchShortcut(makeEvent({ key: '=', ctrlKey: true }), 'Mod+=', false), 'Ctrl+= 应命中')
      assert(matchShortcut(makeEvent({ key: '+', ctrlKey: true, shiftKey: true }), 'Mod++', false), '主键盘 Ctrl+Shift+= 应命中 Mod++')
      assert(matchShortcut(makeEvent({ key: '+', ctrlKey: true, shiftKey: false }), 'Mod++', false), '小键盘 Ctrl++ 应命中 Mod++')
    },
  },
  {
    name: 'isEditableTarget 识别 input、contenteditable 及其内部文本节点',
    run: () => {
      const input = dom.window.document.getElementById('title')
      const rich = dom.window.document.getElementById('rich')
      const inner = dom.window.document.getElementById('inner')
      const plain = dom.window.document.getElementById('plain')
      assert(isEditableTarget(input), 'input 应识别为 editable')
      assert(isEditableTarget(rich), 'contenteditable 应识别为 editable')
      assert(isEditableTarget(inner), 'contenteditable 子元素应识别为 editable')
      assert(isEditableTarget(inner?.firstChild), 'contenteditable 内部文本节点应识别为 editable')
      assert(!isEditableTarget(plain), '普通 div 不应识别为 editable')
    },
  },
  {
    name: 'editor 作用域优先级高于 global，并屏蔽 disableInEditor 全局快捷键',
    run: () => {
      const calls: string[] = []
      const mgr = createShortcutManager({ isMac: false, hasNativeMenu: false })
      mgr.registerMany([
        {
          id: 'global:suppress-save',
          keys: 'Mod+S',
          scope: 'global',
          allowInEditable: true,
          disableInEditor: true,
          handler: () => calls.push('global:save'),
        },
        {
          id: 'global:deploy',
          keys: 'Mod+Shift+D',
          scope: 'global',
          disableInEditor: true,
          handler: () => calls.push('global:deploy'),
        },
        {
          id: 'global:prefs',
          keys: 'Mod+,',
          scope: 'global',
          disableInEditor: true,
          handler: () => calls.push('global:prefs'),
        },
        {
          id: 'editor:save',
          keys: 'Mod+S',
          scope: 'editor',
          allowInEditable: true,
          handler: () => calls.push('editor:save'),
        },
      ])

      // 进入编辑器作用域
      const leaveEditor = mgr.enterScope('editor')
      const evSaveInTitle = makeEvent({
        key: 's',
        ctrlKey: true,
        target: dom.window.document.getElementById('title'),
      })
      assert(mgr.handleKeydown(evSaveInTitle), '编辑态 Ctrl+S 应命中')
      assert(evSaveInTitle.defaultPrevented, '命中后应调用 preventDefault')
      assert(calls.join(',') === 'editor:save', `期望触发 editor:save，实际为 ${calls.join(',')}`)

      // 编辑态按 Ctrl+Shift+D 与 Ctrl+, 不触发全局命令（释放给编辑器下标/防误触部署）
      assert(!mgr.handleKeydown(makeEvent({ key: 'd', ctrlKey: true, shiftKey: true })), '编辑态不应触发全局部署')
      assert(!mgr.handleKeydown(makeEvent({ key: ',', ctrlKey: true })), '编辑态不应触发全局首选项')

      // 离开编辑器作用域后恢复全局快捷键
      leaveEditor()
      assert(mgr.handleKeydown(makeEvent({ key: 'd', ctrlKey: true, shiftKey: true })), '非编辑态应触发全局部署')
      assert(mgr.handleKeydown(makeEvent({ key: ',', ctrlKey: true })), '非编辑态应触发全局首选项')
      assert(calls.join(',') === 'editor:save,global:deploy,global:prefs', `实际调用序列: ${calls.join(',')}`)
    },
  },
  {
    name: '已被编辑器消费（defaultPrevented=true）的事件不再重复分发',
    run: () => {
      let triggered = false
      const mgr = createShortcutManager({ isMac: false, hasNativeMenu: false })
      mgr.register({
        id: 'global:prefs',
        keys: 'Mod+,',
        scope: 'global',
        allowInEditable: true,
        handler: () => {
          triggered = true
        },
      })
      const ev = makeEvent({ key: ',', ctrlKey: true, defaultPrevented: true })
      assert(!mgr.handleKeydown(ev), '已 defaultPrevented 的事件应忽略')
      assert(!triggered, 'handler 不应被调用')
    },
  },
  {
    name: 'macOS 原生菜单环境跳过 nativeMenuOwned 绑定，防止双重触发',
    run: () => {
      let count = 0
      let nativeMenuReady = false
      const mgr = createShortcutManager({
        isMac: true,
        hasNativeMenu: () => nativeMenuReady,
      })
      mgr.enterScope('editor')
      mgr.register({
        id: 'editor:save',
        keys: 'Mod+S',
        scope: 'editor',
        allowInEditable: true,
        nativeMenuOwned: true,
        handler: () => {
          count += 1
        },
      })

      // 浏览器模式 / 原生菜单未接管时仍可用
      assert(mgr.handleKeydown(makeEvent({ key: 's', metaKey: true })), '无原生菜单时 Cmd+S 应由前端接管')
      assert(count === 1, '期望触发 1 次')

      // Wails macOS 原生菜单就绪后自动退让，避免双触发
      nativeMenuReady = true
      assert(!mgr.handleKeydown(makeEvent({ key: 's', metaKey: true })), '有原生菜单时应跳过 nativeMenuOwned')
      assert(count === 1, '不应再次触发')
    },
  },
  {
    name: 'editable 目标内默认禁用 allowInEditable=false 的全局快捷键',
    run: () => {
      let count = 0
      const mgr = createShortcutManager({ isMac: false, hasNativeMenu: false })
      mgr.register({
        id: 'global:new-post',
        keys: 'Mod+N',
        scope: 'global',
        handler: () => {
          count += 1
        },
      })

      const inInput = makeEvent({
        key: 'n',
        ctrlKey: true,
        target: dom.window.document.getElementById('title'),
      })
      assert(!mgr.handleKeydown(inInput), '输入框内不应触发 allowInEditable=false 的命令')
      assert(count === 0, '期望未触发')

      assert(mgr.handleKeydown(makeEvent({ key: 'n', ctrlKey: true })), '非输入框内应触发')
      assert(count === 1, '期望触发 1 次')
    },
  },
  {
    name: 'window.attach / detach 完整绑定并清理 DOM 监听',
    run: () => {
      let count = 0
      const mgr = createShortcutManager({ isMac: false, hasNativeMenu: false })
      const leave = mgr.enterScope('editor')
      const unregister = mgr.register({
        id: 'editor:save',
        keys: 'Mod+S',
        scope: 'editor',
        allowInEditable: true,
        handler: () => {
          count += 1
        },
      })
      const detach = mgr.attach(dom.window)

      dom.window.dispatchEvent(new dom.window.KeyboardEvent('keydown', { key: 's', ctrlKey: true, cancelable: true }))
      assert(count === 1, 'attach 后应响应 window keydown')

      unregister()
      dom.window.dispatchEvent(new dom.window.KeyboardEvent('keydown', { key: 's', ctrlKey: true, cancelable: true }))
      assert(count === 1, 'unregister 后不应再响应')

      leave()
      detach()
    },
  },
]

let failed = 0
for (const c of cases) {
  try {
    c.run()
    console.log(`✓ ${c.name}`)
  } catch (e) {
    failed++
    console.log(`✗ ${c.name}\n    ${e instanceof Error ? e.message : String(e)}`)
  }
}

console.log(`\n${cases.length - failed}/${cases.length} 通过`)
process.exit(failed ? 1 : 0)
