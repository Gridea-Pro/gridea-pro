/**
 * 应用全局快捷键 Composable
 *
 * 维护全应用唯一的 ShortcutManager 单例与 window 冒泡监听：
 * - 首个调用方挂载时自动附着 window keydown，最后一个卸载时自动摘除；
 * - 组件按自身生命周期注册/注销快捷键及作用域，防止组件卸载后残留监听。
 */

import { onActivated, onDeactivated, onMounted, onUnmounted } from 'vue'
import {
  createShortcutManager,
  isMacPlatform,
  type ShortcutBinding,
  type ShortcutManager,
  type ShortcutScope,
} from '@/helpers/shortcuts'
import { isWailsEnvironment } from '@/helpers/wailsRuntime'

let sharedManager: ShortcutManager | null = null
let activeSubscribers = 0
let detachWindowListener: (() => void) | null = null

function getSharedManager(): ShortcutManager {
  if (!sharedManager) {
    // 仅 macOS Wails 桌面环境挂载了原生菜单（见 backend/pkg/boot/boot.go）；
    // Windows/Linux（Frameless 无原生菜单）与纯浏览器开发模式均由前端统一分发。
    // 动态判定避免首屏挂载早于 Wails 运行时注入的竞态。
    sharedManager = createShortcutManager({
      hasNativeMenu: () => isMacPlatform() && isWailsEnvironment(),
    })
  }
  return sharedManager
}

export interface UseShortcutsOptions {
  /** 随组件挂载激活的作用域（如文章编辑器传 'editor'） */
  activateScope?: ShortcutScope
}

export function useShortcuts(
  bindings: ShortcutBinding[],
  options: UseShortcutsOptions = {},
) {
  let disposeBindings: (() => void) | null = null
  let leaveScope: (() => void) | null = null

  const start = () => {
    if (disposeBindings) return
    const manager = getSharedManager()
    if (activeSubscribers === 0) {
      detachWindowListener = manager.attach()
    }
    activeSubscribers += 1

    if (options.activateScope) {
      leaveScope = manager.enterScope(options.activateScope)
    }
    disposeBindings = manager.registerMany(bindings)
  }

  const stop = () => {
    if (!disposeBindings) return
    disposeBindings?.()
    disposeBindings = null
    leaveScope?.()
    leaveScope = null

    activeSubscribers = Math.max(0, activeSubscribers - 1)
    if (activeSubscribers === 0 && detachWindowListener) {
      detachWindowListener()
      detachWindowListener = null
    }
  }

  onMounted(start)
  onActivated(start)
  onDeactivated(stop)
  onUnmounted(stop)
  return getSharedManager().dispatchCommand
}
