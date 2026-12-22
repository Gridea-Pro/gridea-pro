<script setup lang="ts">
import { computed, useId } from 'vue'
import { Upload, X } from '@lucide/vue'
import { useI18n } from 'vue-i18n'
import type { IThemeConfigArrayField } from '@/interfaces/theme'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
import { Switch } from '@/components/ui/switch'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import ArticleSelectCard from '@/views/articles/list/components/ArticleSelectCard.vue'
import { optionIndex } from './themeArray'

const props = defineProps<{
  field: IThemeConfigArrayField
  compact: boolean
  posts: { title: string; link: string }[]
  imageUrl: (path: string) => string
  pickImage: () => Promise<string | undefined>
}>()
const model = defineModel<unknown>()
const id = useId()
const { t } = useI18n()
const label = computed(() => props.field.label || props.field.name)
const options = computed(() => props.field.options ?? [])
const text = computed({
  get: () => String(model.value ?? props.field.value ?? ''),
  set: (value: string) => { model.value = value },
})
const inputClass = 'h-9 min-w-0 border-transparent bg-muted/40 px-3 transition-colors hover:border-input focus-visible:bg-background'

function selectOption(index: unknown) {
  if (typeof index !== 'string' || !index) return
  const option = options.value[Number(index)]
  if (option) model.value = option.value
}

async function upload() {
  const url = await props.pickImage()
  if (url) model.value = url
}
</script>

<template>
  <div
    class="grid min-w-0 items-start gap-1 @lg:gap-3"
    :class="{ '@lg:grid-cols-[4rem_minmax(0,1fr)]': !compact }">
    <Label
      :for="id" class="text-xs font-normal leading-snug text-muted-foreground"
      :class="compact ? 'sr-only' : 'flex min-h-8 items-center break-words pr-16 @lg:min-h-9 @lg:justify-end @lg:pr-0 @lg:text-right'">
      {{ label }}
    </Label>
    <div class="min-w-0">
      <Switch
        v-if="field.type === 'switch' || field.type === 'toggle'" :id="id"
        :checked="(model ?? field.value) === true" size="sm" class="mt-2"
        @update:checked="model = $event" />
      <ArticleSelectCard
        v-else-if="field.type === 'input' && field.card === 'post'"
        v-model="text" :input-id="id" :posts="posts" :label="label" />
      <Textarea
        v-else-if="field.type === 'textarea'" :id="id" v-model="text" :rows="3"
        class="resize-y border-transparent bg-muted/40 hover:border-input focus-visible:bg-background" />
      <Select
        v-else-if="field.type === 'select' || field.type === 'radio'"
        :model-value="optionIndex(options, model ?? field.value)"
        @update:model-value="selectOption">
        <SelectTrigger :id="id" class="h-9">
          <SelectValue :placeholder="label" />
        </SelectTrigger>
        <SelectContent>
          <SelectItem v-for="(option, i) in options" :key="i" :value="String(i)">
            {{ option.label ?? option.value }}
          </SelectItem>
        </SelectContent>
      </Select>
      <div v-else-if="['picture-upload', 'picture', 'image'].includes(field.type)" class="flex items-center gap-2">
        <button
          type="button" :aria-label="label"
          class="flex size-10 shrink-0 cursor-pointer items-center justify-center overflow-hidden rounded-lg border border-dashed border-input text-muted-foreground hover:border-primary hover:text-primary"
          @click="upload">
          <img v-if="text" :src="imageUrl(text)" alt="" class="size-full object-cover" />
          <Upload v-else class="size-4" />
        </button>
        <Input :id="id" v-model="text" :placeholder="t('settings.theme.imageUrlPlaceholder')" :class="inputClass" />
        <button
          v-if="text" type="button" :title="t('settings.theme.removeImage')" :aria-label="t('settings.theme.removeImage')"
          class="cursor-pointer rounded-full p-1 text-muted-foreground hover:text-destructive"
          @click="model = field.value ?? ''">
          <X class="size-4" />
        </button>
      </div>
      <Input v-else :id="id" v-model="text" :title="text" :placeholder="label" :class="inputClass" />
      <p v-if="field.note" class="mt-1 text-xs leading-relaxed text-muted-foreground">{{ field.note }}</p>
    </div>
  </div>
</template>
