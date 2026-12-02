import { Marked, type marked } from 'marked'
import markedCjkFriendly from 'marked-cjk-friendly'

/**
 * 编辑器解析 Markdown 用的 marked 实例。
 * - breaks:true 对齐预览（helpers/markdown，markdown-it breaks:true），避免段内单换行漂移
 * - CJK 友好强调：`**一家之言。**很` 这类紧挨中文标点的强调 / 删除线按强调识别，
 *   与发布端 goldmark-cjk-friendly、预览端 markdown-it-cjk-friendly 同一套规则
 * 每个编辑器各自一个实例：MarkdownManager 会往实例上注册扩展的自定义 tokenizer。
 */
export function createEditorMarked(): typeof marked {
  const instance = new Marked({ gfm: true, breaks: true })
  instance.use(markedCjkFriendly())
  return instance as unknown as typeof marked
}
