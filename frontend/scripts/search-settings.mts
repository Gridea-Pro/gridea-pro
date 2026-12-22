import assert from 'node:assert/strict'
import { useSearchEditor } from '../src/views/settings/searchEditor.ts'

let stored = { homeTitle: '首页', robotsEnabled: true, llmsTxtOptionalCategories: ['notes'], agentSearchEnabled: true }
let failRead = true
let failWrite = false
let saves = 0
const editor = useSearchEditor(async () => {
  if (failRead) throw new Error('read')
  return structuredClone(stored)
}, async settings => {
  if (failWrite) throw new Error('write')
  saves++
  stored = JSON.parse(JSON.stringify(settings))
})

await assert.rejects(editor.load()!, /read/)
assert.equal(await editor.save(['homeTitle']), false)
assert.equal(saves, 0)
failRead = false
await editor.load()
editor.form.homeTitle = '标题草稿'
await editor.load()
editor.form.agentSearchEnabled = false
editor.form.llmsTxtOptionalCategories = []
stored.robotsEnabled = false
await editor.save(['homeTitle', 'robotsEnabled'])
assert.deepEqual(stored, {
  homeTitle: '标题草稿', robotsEnabled: false, llmsTxtOptionalCategories: ['notes'], agentSearchEnabled: true,
})

const geo = ['agentSearchEnabled', 'llmsTxtOptionalCategories'] as const
failRead = true
await assert.rejects(editor.save([...geo]), /read/)
failRead = false
failWrite = true
await assert.rejects(editor.save([...geo]), /write/)
assert.equal(saves, 1)
assert.equal(editor.saving.value, false)
failWrite = false
stored.homeTitle = '其它来源的新标题'
const saving = editor.save([...geo])
assert.equal(await editor.save(['homeTitle']), false)
await saving
assert.deepEqual(stored, {
  homeTitle: '其它来源的新标题', robotsEnabled: false, llmsTxtOptionalCategories: [], agentSearchEnabled: false,
})
console.log('SEO/GEO 切换、保存隔离、重复提交与读写失败重试通过')
