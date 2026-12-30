/**
 * 统一前端快捷键分发与作用域管理器
 *
 * 设计原因：
 * 1. Windows/Linux 使用 Frameless 窗口（appMenu = nil），Wails 原生菜单快捷键不生效，
 *    应用级与编辑器级快捷键必须在前端统一分发。
 * 2. 快捷键按作用域（editor > global）仲裁优先级，并严格校验修饰键、输入法组合态、
 *    editable 目标与 defaultPrevented，避免跨层键位冲突（如 Ctrl+Shift+S 误触保存、
 *    编辑态误触全站部署、侧边栏快捷键抢占加粗等）。
 * 3. macOS 仍使用原生菜单：标记 nativeMenuOwned 的命令在 macOS Wails 环境下由原生菜单
 *    接管，前端自动跳过分发，避免双重触发。
 */

export type ShortcutScope = 'global' | 'editor'

export interface KeyboardEventLike {
  key: string
  code?: string
  ctrlKey: boolean
  metaKey: boolean
  shiftKey: boolean
  altKey: boolean
  isComposing?: boolean
  keyCode?: number
  defaultPrevented?: boolean
  target?: EventTarget | null
  preventDefault: () => void
}

export interface ShortcutBinding {
  id: string
  /** 单个或多个快捷键组合，如 'Mod+S'、['Mod+=', 'Mod++'] */
  keys: string | string[]
  scope: ShortcutScope
  /**
   * 焦点位于 input / textarea / select / contenteditable 内时是否仍触发。
   * 编辑器命令（如保存、预览）需设为 true；全局命令默认 false。
   */
  allowInEditable?: boolean
  /**
   * 仅对 global 作用域生效：当 editor 作用域激活时自动跳过，
   * 避免写作时误触全站操作或抢占编辑器键位。
   */
  disableInEditor?: boolean
  /**
   * 该命令是否已由 macOS 原生菜单（boot.go）绑定加速键。
   * 为 true 时在 macOS Wails 环境下跳过前端触发，防止双触发。
   */
  nativeMenuOwned?: boolean
  /** 附加激活条件（如确认弹窗未打开） */
  when?: () => boolean
  handler: () => void
}

export interface ParsedShortcut {
  key: string
  mod: boolean
  ctrl: boolean
  meta: boolean
  shift: boolean
  alt: boolean
}

export interface ShortcutManagerOptions {
  isMac?: boolean
  hasNativeMenu?: boolean | (() => boolean)
}

export interface ShortcutManager {
  register: (binding: ShortcutBinding) => () => void
  registerMany: (bindings: ShortcutBinding[]) => () => void
  enterScope: (scope: ShortcutScope) => () => void
  isScopeActive: (scope: ShortcutScope) => boolean
  dispatchCommand: (id: string) => boolean
  handleKeydown: (event: KeyboardEventLike) => boolean
  attach: (target?: Pick<Window, 'addEventListener' | 'removeEventListener'>) => () => void
}

/**
 * 判断是否为 macOS / Apple 平台（Mod 对应 Command，其余平台对应 Ctrl）
 */
export function isMacPlatform(platform?: string): boolean {
  const value = platform ?? (typeof navigator !== 'undefined' ? navigator.platform || '' : '')
  return /mac|iphone|ipad|ipod/i.test(value)
}

/**
 * 判断事件目标是否处于可输入控件或富文本/源码编辑器内
 */
export function isEditableTarget(target: EventTarget | null | undefined): boolean {
  if (!target || typeof target !== 'object') return false
  const node = target as {
    nodeType?: number
    parentElement?: HTMLElement | null
    tagName?: string
    isContentEditable?: boolean
    closest?: (selector: string) => Element | null
  }

  // 文本节点取父元素再判定
  const el = node.nodeType === 3 ? node.parentElement : node
  if (!el) return false

  const tag = el.tagName?.toUpperCase()
  if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return true
  if (el.isContentEditable) return true
  if (typeof el.closest === 'function' && el.closest('[contenteditable="true"]')) return true

  return false
}

/**
 * 解析快捷键描述串（如 'Mod+Shift+D'、'Mod+\\'、'Mod++'、'F11'）
 */
export function parseShortcut(spec: string): ParsedShortcut {
  const trimmed = spec.trim()
  let rawKey: string
  let modifierPart = ''

  // 兼容末尾为 '+' 键的写法（如 'Mod++'、'Mod+Shift++'）
  if (trimmed === '+') {
    rawKey = '+'
  } else if (trimmed.endsWith('++')) {
    rawKey = '+'
    modifierPart = trimmed.slice(0, -2)
  } else {
    const lastPlus = trimmed.lastIndexOf('+')
    if (lastPlus === -1) {
      rawKey = trimmed
    } else {
      modifierPart = trimmed.slice(0, lastPlus)
      rawKey = trimmed.slice(lastPlus + 1)
    }
  }

  const parsed: ParsedShortcut = {
    key: rawKey.trim().toLowerCase(),
    mod: false,
    ctrl: false,
    meta: false,
    shift: false,
    alt: false,
  }

  if (modifierPart) {
    for (const part of modifierPart.split('+')) {
      const token = part.trim().toLowerCase()
      if (!token) continue
      if (token === 'mod' || token === 'cmdorctrl') parsed.mod = true
      else if (token === 'ctrl' || token === 'control') parsed.ctrl = true
      else if (token === 'meta' || token === 'cmd' || token === 'command') parsed.meta = true
      else if (token === 'shift') parsed.shift = true
      else if (token === 'alt' || token === 'option') parsed.alt = true
    }
  }

  if (parsed.key === 'plus') parsed.key = '+'
  if (parsed.key === 'esc') parsed.key = 'escape'

  return parsed
}

// 中文输入法开启全角标点时，按下 Ctrl+标点 可能产出全角字符（如 '，'、'、'），
// 对固定标点快捷键补充物理键码兜底，同时保留非标点字母按逻辑键位匹配以兼容不同键盘布局。
const PUNCTUATION_CODE_FALLBACK: Record<string, string> = {
  ',': 'Comma',
  '\\': 'Backslash',
  '=': 'Equal',
  '-': 'Minus',
}

/**
 * 严格匹配键盘事件与快捷键描述串
 */
export function matchShortcut(
  event: KeyboardEventLike,
  spec: string,
  isMac = isMacPlatform(),
): boolean {
  // 输入法组合选词期间绝不拦截
  if (event.isComposing || event.keyCode === 229) return false

  const parsed = parseShortcut(spec)
  if (!parsed.key) return false

  // 1. 修饰键严格匹配
  if (parsed.mod) {
    const primaryPressed = isMac ? event.metaKey && !event.ctrlKey : event.ctrlKey && !event.metaKey
    if (!primaryPressed) return false
  } else {
    if (event.ctrlKey !== parsed.ctrl) return false
    if (event.metaKey !== parsed.meta) return false
  }

  if (event.altKey !== parsed.alt) return false

  // '+' 在主键盘需按 Shift+=，在小键盘不按 Shift，此处两种均放行；其余键位严格校验 Shift
  if (parsed.key !== '+' && event.shiftKey !== parsed.shift) {
    return false
  }

  // 2. 主键匹配
  const eventKey = (event.key || '').toLowerCase()
  if (eventKey === parsed.key) return true

  const fallbackCode = PUNCTUATION_CODE_FALLBACK[parsed.key]
  if (fallbackCode && event.code === fallbackCode) return true

  return false
}

/**
 * 创建带作用域仲裁的快捷键管理器实例
 */
export function createShortcutManager(options: ShortcutManagerOptions = {}): ShortcutManager {
  const isMac = options.isMac ?? isMacPlatform()
  const resolveHasNativeMenu =
    typeof options.hasNativeMenu === 'function'
      ? options.hasNativeMenu
      : () => options.hasNativeMenu ?? false

  const bindings: ShortcutBinding[] = []
  // 引用计数维护作用域激活状态，避免组件边界重挂时误释放
  const scopeCounts: Record<ShortcutScope, number> = {
    global: 1,
    editor: 0,
  }

  const isScopeActive = (scope: ShortcutScope): boolean => scopeCounts[scope] > 0

  const enterScope = (scope: ShortcutScope): (() => void) => {
    scopeCounts[scope] += 1
    let left = false
    return () => {
      if (left) return
      left = true
      scopeCounts[scope] = Math.max(0, scopeCounts[scope] - 1)
    }
  }

  const register = (binding: ShortcutBinding): (() => void) => {
    // 同 id 覆盖旧注册，避免重复绑定
    const existingIdx = bindings.findIndex((item) => item.id === binding.id)
    if (existingIdx !== -1) {
      bindings.splice(existingIdx, 1)
    }
    bindings.push(binding)

    let removed = false
    return () => {
      if (removed) return
      removed = true
      const idx = bindings.indexOf(binding)
      if (idx !== -1) {
        bindings.splice(idx, 1)
      }
    }
  }

  const registerMany = (list: ShortcutBinding[]): (() => void) => {
    const disposers = list.map((item) => register(item))
    return () => {
      for (const dispose of disposers) {
        dispose()
      }
    }
  }

  const matchesAnyKey = (event: KeyboardEventLike, keys: string | string[]): boolean => {
    const list = Array.isArray(keys) ? keys : [keys]
    return list.some((spec) => matchShortcut(event, spec, isMac))
  }

  // 原生菜单和 WebView 共用同一套命令可用性判断。
  const enabled = (binding: ShortcutBinding, target?: EventTarget | null) =>
    isScopeActive(binding.scope) &&
    !(binding.scope === 'global' && binding.disableInEditor && isScopeActive('editor')) &&
    (binding.allowInEditable || !isEditableTarget(target)) &&
    (!binding.when || binding.when())

  const dispatchCommand = (id: string): boolean => {
    const binding = bindings.find(item => item.id === id)
    if (!binding || !enabled(binding, typeof document === 'undefined' ? null : document.activeElement)) return false
    binding.handler()
    return true
  }

  const handleKeydown = (event: KeyboardEventLike): boolean => {
    // 已被编辑器插件或弹窗消费过的事件不再重复处理
    if (event.defaultPrevented) return false
    if (event.isComposing || event.keyCode === 229) return false

    const editorActive = isScopeActive('editor')
    // 优先级：editor 作用域高于 global 作用域
    const orderedScopes: ShortcutScope[] = editorActive ? ['editor', 'global'] : ['global']

    const hasNativeMenu = resolveHasNativeMenu()

    for (const scope of orderedScopes) {
      for (const binding of bindings) {
        if (binding.scope !== scope) continue
        if (hasNativeMenu && binding.nativeMenuOwned) continue
        if (!matchesAnyKey(event, binding.keys) || !enabled(binding, event.target)) continue

        event.preventDefault()
        binding.handler()
        return true
      }
    }

    return false
  }

  const attach = (
    target: Pick<Window, 'addEventListener' | 'removeEventListener'> | undefined = typeof window !==
    'undefined'
      ? window
      : undefined,
  ): (() => void) => {
    if (!target) return () => {}
    const listener = (event: Event) => {
      handleKeydown(event as unknown as KeyboardEventLike)
    }
    // 使用冒泡阶段监听，确保 TipTap / CodeMirror / 弹窗内部快捷键先于全局执行
    target.addEventListener('keydown', listener, false)
    return () => {
      target.removeEventListener('keydown', listener, false)
    }
  }

  return {
    register,
    registerMany,
    enterScope,
    isScopeActive,
    dispatchCommand,
    handleKeydown,
    attach,
  }
}
