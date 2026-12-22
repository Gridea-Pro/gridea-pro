<script setup lang="ts">
import { Upload, X } from '@lucide/vue'
import { useI18n } from 'vue-i18n'
import { Input } from '@/components/ui/input'

const props = defineProps<{
  inputId?: string
  label: string
  defaultValue?: unknown
  imageUrl: (path: string) => string
  pickImage: () => Promise<string | undefined>
}>()
const model = defineModel<string>()
const { t } = useI18n()

async function upload() {
  const url = await props.pickImage()
  if (url) model.value = url
}
</script>

<template>
  <div class="min-w-0 space-y-3">
    <Input
      :id="inputId" v-model="model" :aria-label="label" :title="model"
      :placeholder="t('settings.theme.imageUrlPlaceholder')" />
    <div class="group/image relative size-24">
      <button
        type="button" :aria-label="label"
        class="flex size-full cursor-pointer items-center justify-center overflow-hidden rounded-lg border border-dashed border-input bg-background text-muted-foreground transition-colors hover:border-primary hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        @click="upload">
        <img v-if="model" :src="imageUrl(model)" alt="" class="size-full object-cover" />
        <Upload v-else class="size-6" />
      </button>
      <button
        v-if="model" type="button" :title="t('settings.theme.removeImage')" :aria-label="t('settings.theme.removeImage')"
        class="absolute top-1 right-1 flex size-5 cursor-pointer items-center justify-center rounded-full border border-white bg-destructive text-white shadow-sm transition-opacity hover:bg-destructive/90 focus-visible:ring-2 focus-visible:ring-ring [@media(hover:hover)]:opacity-0 group-hover/image:opacity-100 group-focus-within/image:opacity-100"
        @click="model = String(defaultValue ?? '')">
        <X class="size-3.5" />
      </button>
    </div>
  </div>
</template>
