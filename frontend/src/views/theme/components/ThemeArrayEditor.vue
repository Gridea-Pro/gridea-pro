<script setup lang="ts">
import { computed, nextTick, ref, toRaw } from 'vue'
import { Plus, Trash2 } from '@lucide/vue'
import { useI18n } from 'vue-i18n'
import { Button } from '@/components/ui/button'
import type { IThemeConfigItem } from '@/interfaces/theme'
import ThemeArrayField from './ThemeArrayField.vue'
import { newThemeRow, type ThemeRow } from './themeArray'

const props = defineProps<{
  item: IThemeConfigItem
  posts: { title: string; link: string }[]
  imageUrl: (path: string) => string
  pickImage: () => Promise<string | undefined>
}>()
const model = defineModel<ThemeRow[]>()
const { t } = useI18n()
const fields = computed(() => props.item.arrayItems ?? [])
const rows = computed(() => Array.isArray(model.value) ? model.value : [])
const list = ref<HTMLOListElement>()

// 行标识仅用于保留插入、删除前的焦点和弹层状态，不能写入主题数据。
const keys = new WeakMap<ThemeRow, number>()
let sequence = 0
function rowKey(row: ThemeRow) {
  const raw = toRaw(row)
  if (!keys.has(raw)) keys.set(raw, ++sequence)
  return keys.get(raw)!
}

function edit(row: ThemeRow, name: string, value: unknown) {
  const index = rows.value.indexOf(row)
  if (index === -1) return
  const updated = { ...row, [name]: value }
  keys.set(updated, rowKey(row))
  const result = rows.value.slice()
  result[index] = updated
  model.value = result
}

async function insert(index = rows.value.length) {
  const result = rows.value.slice()
  result.splice(index, 0, newThemeRow(fields.value))
  model.value = result
  await nextTick()
  list.value?.children[index]?.querySelector<HTMLElement>('input, textarea, button')?.focus()
}
</script>

<template>
  <section class="space-y-2">
    <div class="flex items-center justify-between gap-3">
      <h2 class="min-w-0 border-l-[3px] border-primary pl-3 text-sm font-medium leading-4 text-primary">
        {{ item.label || item.name }}
      </h2>
      <Button
        type="button" variant="outline" size="sm" :disabled="!fields.length"
        class="h-7 shrink-0 rounded-full border-primary/20 px-3 text-xs text-primary hover:bg-primary/5 hover:text-primary"
        @click="insert()">
        <Plus class="mr-1.5 size-3.5" />{{ t('settings.theme.addItem') }}
      </Button>
    </div>
    <p v-if="item.note" class="pb-2 text-xs leading-relaxed text-muted-foreground">{{ item.note }}</p>
    <ol
      v-if="rows.length && fields.length" ref="list" :aria-label="item.label || item.name"
      class="@container divide-y divide-border/70 rounded-xl border border-primary/15 bg-card">
      <li
        v-for="(row, index) in rows" :key="rowKey(row)"
        class="group relative grid grid-cols-[auto_minmax(0,1fr)_auto] items-start gap-x-2 px-2 py-3 transition-colors first:rounded-t-xl last:rounded-b-xl hover:bg-primary/2 focus-within:bg-primary/2 @lg:gap-x-3 @lg:px-4">
        <span aria-hidden="true" class="mt-1.5 flex h-6 min-w-6 items-center justify-center rounded-full bg-primary/10 px-1 text-xs font-medium tabular-nums text-primary">
          {{ String(index + 1).padStart(2, '0') }}
        </span>
        <div class="min-w-0 space-y-2" :class="{ '@max-lg:col-span-2': fields.length > 1 }">
          <ThemeArrayField
            v-for="field in fields" :key="field.name"
            :field="field" :compact="fields.length === 1 && field.type === 'input'"
            :posts="posts" :image-url="imageUrl" :pick-image="pickImage"
            :model-value="row[field.name]"
            @update:model-value="edit(row, field.name, $event)" />
        </div>
        <div
          class="mt-0.5 flex items-center text-muted-foreground"
          :class="{ '@max-lg:absolute @max-lg:right-2 @max-lg:top-2': fields.length > 1 }">
          <Button
            type="button" size="icon" variant="ghost"
            class="size-8 rounded-full hover:bg-primary/10 hover:text-primary"
            :title="t('settings.theme.addItem')" :aria-label="t('settings.theme.addItem') + ' · ' + (index + 1)"
            @click="insert(index + 1)">
            <Plus class="size-4" />
          </Button>
          <Button
            type="button" size="icon" variant="ghost"
            class="size-8 rounded-full hover:bg-destructive/10 hover:text-destructive"
            :title="t('common.delete')" :aria-label="t('common.delete') + ' · ' + (index + 1)"
            @click="model = rows.filter((_, i) => i !== index)">
            <Trash2 class="size-3.5" />
          </Button>
        </div>
      </li>
    </ol>
  </section>
</template>
