import { reactive, ref } from 'vue'

type Values = Record<string, unknown>

// 绑定创建时的站点。切站后旧请求即便迟到，也不能改用新站点的目录。
export function useSearchEditor<T extends object>(
  site: string,
  read: (site: string) => Promise<T>,
  write: (site: string, original: Values, changes: Values) => Promise<T>,
) {
  const form = reactive<Record<string, any>>({})
  const ready = ref(false)
  const saving = ref(false)
  const baseline = new Map<string, string>()
  const conflicts = reactive(new Map<string, unknown>())
  let loading: Promise<void> | undefined

  function accept(name: string, value: unknown) {
    baseline.set(name, JSON.stringify(value))
    form[name] = value
  }

  // 重新进入设置或窗口恢复焦点时，合并 MCP 等其他来源的改动。
  // 已编辑的字段保留草稿和最初的比较值，直到用户保存或双方已一致。
  function reconcile(name: string, value: unknown) {
    const current = JSON.stringify(form[name])
    const latest = JSON.stringify(value)
    if (!baseline.has(name) || current === baseline.get(name) || current === latest) {
      conflicts.delete(name)
      accept(name, value)
    } else if (conflicts.has(name)) {
      if (latest === baseline.get(name)) conflicts.delete(name)
      else conflicts.set(name, value)
    }
  }

  function load() {
    if (saving.value) return
    if (loading) return loading
    const request = read(site).then(settings => {
      // 保存开始前发出的读取可能比写入更晚返回。
      if (loading !== request) return
      if (!settings) throw new Error('Missing search settings')
      for (const [name, value] of Object.entries(settings)) reconcile(name, value)
      ready.value = true
    }).finally(() => {
      if (loading === request) loading = undefined
    })
    loading = request
    return request
  }

  function resolve(name: string, keepDraft: boolean) {
    if (!conflicts.has(name)) return
    const latest = conflicts.get(name)
    if (keepDraft) baseline.set(name, JSON.stringify(latest))
    else accept(name, latest)
    conflicts.delete(name)
  }

  async function save(names: (keyof T & string)[]) {
    if (!ready.value || saving.value || names.some(name => conflicts.has(name))) return false
    const changed = names.filter(name => JSON.stringify(form[name]) !== baseline.get(name))
    if (!changed.length) return false
    const original: Values = {}
    const patch: Values = {}
    for (const name of changed) {
      original[name] = JSON.parse(baseline.get(name)!)
      patch[name] = JSON.parse(JSON.stringify(form[name]))
    }
    loading = undefined
    saving.value = true
    try {
      const result = await write(site, original, patch)
      for (const [name, value] of Object.entries(result)) {
        // 请求发出后的输入和另一个标签的草稿都必须保留。
        const current = JSON.stringify(form[name])
        if (Object.prototype.hasOwnProperty.call(patch, name)) {
          baseline.set(name, JSON.stringify(value))
          if (current === JSON.stringify(patch[name])) form[name] = value
        } else {
          reconcile(name, value)
        }
      }
      return true
    } catch (error) {
      if (!String(error).includes('search settings conflict')) throw error
      const latest = await read(site)
      for (const name of changed) {
        const value = latest[name]
        if (JSON.stringify(value) === baseline.get(name)) continue
        if (JSON.stringify(value) === JSON.stringify(form[name])) accept(name, value)
        else conflicts.set(name, value)
      }
      if (!conflicts.size) throw error
      return false
    } finally {
      saving.value = false
    }
  }

  return { form, ready, saving, load, save, conflicts, resolve }
}
