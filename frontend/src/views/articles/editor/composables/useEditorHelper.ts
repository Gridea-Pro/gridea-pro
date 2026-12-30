/**
 * 编辑器交互辅助 Composable（TipTap 版）
 *
 * 职责：
 * - 插入更多分隔符 (<!-- more -->)
 * - Emoji 插入
 * - Markdown 预览 (markdown-it 渲染)
 * - 快捷键处理 / 外部链接
 *
 * 与 TiptapEditor（`@/components/editor`）通过其 defineExpose 的命令式 API 协作。
 */

import { ref } from 'vue'
import markdown from '@/helpers/markdown'
import ga from '@/helpers/analytics'
import { BrowserOpenURL } from '@/wailsjs/runtime'

/** TiptapEditor 暴露给父级的命令式 API（见 components/editor/index.vue defineExpose） */
export interface TiptapEditorExposed {
  editor: unknown
  insertImageByPath: (path: string) => void
  insertImageBytes: (file: File) => Promise<void>
  insertMore: () => void
  insertEmoji: (emoji: string) => void
  focus: () => void
}

export function useEditorHelper() {
  const tiptapEditor = ref<TiptapEditorExposed | null>(null)
  const previewHtml = ref('')

  const previewVisible = ref(false)
  const entering = ref(false)

  // ── 插入更多分隔符 ────────────────────────────────────
  const insertMore = () => {
    tiptapEditor.value?.insertMore()
    ga('Post', 'Post - click-add-more', '')
  }

  // ── Emoji 插入 ────────────────────────────────────────
  const handleEmojiSelect = (emoji: string) => {
    tiptapEditor.value?.insertEmoji(emoji)
  }

  // ── Markdown 预览 ─────────────────────────────────────
  const previewPost = (content: string) => {
    previewVisible.value = true
    previewHtml.value = markdown.render(content)
    ga('Post', 'Post - click-preview-post', '')
  }

  // ── 沉浸输入态检测 ────────────────────────────────────
  // 快捷键（Ctrl+S / Ctrl+P 等）统一由 useShortcuts 分发，此处仅在普通打字时淡出顶栏，
  // 避免按 Ctrl+S 保存后顶栏与返回按钮意外隐藏。
  const handleInputKeydown = (e: KeyboardEvent) => {
    if (e.ctrlKey || e.metaKey || e.altKey) return
    entering.value = true
  }

  const handlePageMousemove = () => {
    entering.value = false
  }

  // ── GA 辅助 ───────────────────────────────────────────
  const handleInfoClick = () => {
    ga('Post', 'Post - click-post-info', '')
  }

  const handleEmojiClick = () => {
    ga('Post', 'Post - click-emoji-card', '')
  }

  // ── 外部链接 ──────────────────────────────────────────
  const openPage = (url: string) => {
    BrowserOpenURL(url)
  }

  return {
    // 编辑器实例引用（指向 TiptapEditor 组件）
    tiptapEditor,
    previewHtml,
    previewVisible,
    entering,
    insertMore,
    handleEmojiSelect,
    previewPost,
    handleInputKeydown,
    handlePageMousemove,
    handleInfoClick,
    handleEmojiClick,
    openPage,
  }
}
