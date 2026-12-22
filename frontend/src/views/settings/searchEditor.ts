import { reactive, ref } from 'vue'

// 两个标签页共用一份站点配置。草稿的生命周期随设置页，切换标签时不丢失。
export function useSearchEditor<T extends object>(read: () => Promise<T>, write: (settings: T) => Promise<void>) {
  const form = reactive<Record<string, any>>({})
  const ready = ref(false)
  const saving = ref(false)
  const baseline = new Map<string, string>()
  let loading: Promise<void> | undefined

  function load() {
    if (ready.value) return
    loading ??= read().then((settings) => {
      if (!settings) throw new Error('Missing search settings')
      Object.assign(form, settings)
      for (const [name, value] of Object.entries(settings)) baseline.set(name, JSON.stringify(value))
      ready.value = true
    }).finally(() => { loading = undefined })
    return loading
  }

  async function save(names: (keyof T & string)[]) {
    if (!ready.value || saving.value) return false
    saving.value = true
    try {
      // 后端接收整份配置。只把当前页的字段合入最新值，另一页的草稿不随本次保存提交。
      const changed = names.filter(name => JSON.stringify(form[name]) !== baseline.get(name))
      const patch = Object.fromEntries(changed.map(name => [name, form[name]]))
      const current = await read()
      if (!current) throw new Error('Missing search settings')
      await write({ ...current, ...patch })
      for (const name of changed) baseline.set(name, JSON.stringify(patch[name]))
      return true
    } finally {
      saving.value = false
    }
  }

  return { form, ready, saving, load, save }
}
