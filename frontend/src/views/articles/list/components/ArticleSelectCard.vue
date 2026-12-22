<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Input } from '@/components/ui/input'
import { Button } from '@/components/ui/button'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'

const props = defineProps<{
  posts: { title: string; link: string }[]
  label?: string
}>()
const link = defineModel<string>()
const { t } = useI18n()
const open = ref(false)
const query = ref('')
const selected = computed(() => props.posts.find((post) => post.link === link.value?.replace(/\/?$/, '/')))
const results = computed(() => {
  const keyword = query.value.trim().toLowerCase()
  if (!keyword) return props.posts
  return props.posts.filter(
    (post) => post.title.toLowerCase().includes(keyword) || post.link.toLowerCase().includes(keyword)
  )
})

function select(url: string) {
  link.value = url
  open.value = false
}
</script>

<template>
  <div class="max-w-sm">
    <div class="flex items-center gap-2">
      <Input v-model="link" type="url" class="min-w-0 flex-1" :aria-label="label || t('article.urlPath')" />
      <Popover v-model:open="open" @update:open="query = ''">
        <PopoverTrigger as-child>
          <Button type="button" variant="outline">{{ t('settings.theme.selectPost') }}</Button>
        </PopoverTrigger>
        <PopoverContent align="end" class="w-80 p-2">
          <Input v-model="query" type="search" :placeholder="t('article.search')" :aria-label="t('article.search')" />
          <div class="mt-1 max-h-64 overflow-y-auto">
            <button
              v-for="post in results"
              :key="post.link"
              type="button"
              class="block w-full rounded-md px-2 py-2 text-left text-sm hover:bg-muted focus-visible:bg-muted"
              :class="{ 'bg-primary/10 text-primary': post.link === selected?.link }"
              :aria-pressed="post.link === selected?.link"
              @click="select(post.link)"
            >
              <span class="block truncate">{{ post.title }}</span>
              <span class="block truncate text-xs text-muted-foreground">{{ post.link }}</span>
            </button>
            <p v-if="!results.length" class="p-3 text-center text-sm text-muted-foreground" role="status">
              {{ t('settings.theme.noMatchingPosts') }}
            </p>
          </div>
        </PopoverContent>
      </Popover>
    </div>
    <div v-if="selected" class="mt-1 text-xs text-muted-foreground">{{ selected.title }}</div>
  </div>
</template>
