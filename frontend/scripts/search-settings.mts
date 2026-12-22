import assert from 'node:assert/strict'
import { useSearchEditor } from '../src/views/settings/searchEditor.ts'

let stored = { homeTitle: '首页', robotsEnabled: true, llmsTxtOptionalCategories: ['notes'], agentSearchEnabled: true }
let active = 'A'
let failRead = true
let failWrite = false
let saves = 0
const read = async (site: string) => {
  if (failRead) throw new Error('read')
  if (site !== active) throw new Error('site changed')
  return structuredClone(stored)
}
const editor = useSearchEditor('A', read, async (site, original, patch) => {
  await Promise.resolve()
  const current = await read(site)
  if (failWrite) throw new Error('write')
  for (const key in patch) {
    if (JSON.stringify(current[key]) !== JSON.stringify(original[key])) throw new Error('search settings conflict')
  }
  saves++
  stored = { ...current, ...patch }
  return structuredClone(stored)
})

await assert.rejects(editor.load()!, /read/)
assert.equal(await editor.save(['homeTitle']), false)
failRead = false
await editor.load()
assert.equal(await editor.save(['homeTitle']), false)
assert.equal(saves, 0)
editor.form.homeTitle = '标题草稿'
await editor.load()
editor.form.agentSearchEnabled = false
editor.form.llmsTxtOptionalCategories = []
stored.robotsEnabled = false
await editor.save(['homeTitle', 'robotsEnabled'])
assert.deepEqual(stored, {
  homeTitle: '标题草稿', robotsEnabled: false, llmsTxtOptionalCategories: ['notes'], agentSearchEnabled: true,
})
assert.equal(editor.form.robotsEnabled, false)
assert.equal(editor.form.agentSearchEnabled, false)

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
editor.form.llmsTxtOptionalCategories = ['later']
assert.equal(await editor.save(['homeTitle']), false)
await saving
assert.deepEqual(stored, {
  homeTitle: '其它来源的新标题', robotsEnabled: false, llmsTxtOptionalCategories: [], agentSearchEnabled: false,
})
assert.deepEqual(editor.form.llmsTxtOptionalCategories, ['later'])

editor.form.homeTitle = '本地标题'
stored.homeTitle = '外部修改'
assert.equal(await editor.save(['homeTitle']), false)
assert.equal(editor.conflicts.get('homeTitle'), '外部修改')
assert.equal(editor.form.homeTitle, '本地标题')
assert.equal(await editor.save(['homeTitle']), false)
editor.resolve('homeTitle', true)
assert.equal(await editor.save(['homeTitle']), true)
assert.equal(stored.homeTitle, '本地标题')
stored.homeTitle = '另一标题'
editor.form.homeTitle = '放弃这次修改'
await editor.save(['homeTitle'])
editor.resolve('homeTitle', false)
assert.equal(editor.form.homeTitle, '另一标题')
const stale = editor.save([...geo])
active = 'B'
await assert.rejects(stale, /site changed/)
assert.deepEqual(stored.llmsTxtOptionalCategories, [])
console.log('SEO/GEO 草稿隔离、并发修改、切站保护与失败重试通过')

// 恢复焦点时只更新未编辑项。外部改动与草稿一致时无需再次写入。
active = 'A'
stored.homeTitle = 'MCP 更新标题'
await editor.load()
assert.equal(editor.form.homeTitle, 'MCP 更新标题')
assert.deepEqual(editor.form.llmsTxtOptionalCategories, ['later'])
stored.llmsTxtOptionalCategories = ['later']
await editor.load()
assert.equal(await editor.save([...geo]), false)
editor.form.homeTitle = '桌面草稿'
stored.homeTitle = '同时修改'
await editor.load()
assert.equal(editor.form.homeTitle, '桌面草稿')
assert.equal(await editor.save(['homeTitle']), false)
assert.equal(editor.conflicts.get('homeTitle'), '同时修改')
stored.homeTitle = '桌面草稿'
await editor.load()
assert.equal(editor.conflicts.size, 0)
assert.equal(await editor.save(['homeTitle']), false)

// 保存过程中即使旧读取迟到，也不能让刚保存的字段回退。
let releaseRead: (() => void) | undefined
let delayed = false
const racing = useSearchEditor('A', async () => {
  const snapshot = structuredClone(stored)
  if (delayed) await new Promise<void>(resolve => { releaseRead = resolve })
  return snapshot
}, async (_, __, patch) => {
  stored = { ...stored, ...patch }
  return structuredClone(stored)
})
await racing.load()
delayed = true
const pending = racing.load()
assert.equal(pending, racing.load())
racing.form.homeTitle = '保存后保留'
assert.equal(await racing.save(['homeTitle']), true)
releaseRead!()
await pending
assert.equal(racing.form.homeTitle, '保存后保留')
assert.equal(await racing.save(['homeTitle']), false)
console.log('外部刷新、相同修改自动收敛与读取迟到保护通过')
