<script setup lang="ts">
import { computed, ref } from 'vue'
import { BookOpen, Check, ChevronDown, Link2, X } from '@lucide/vue'
import { useI18n } from 'vue-i18n'
import { Input } from '@/components/ui/input'
import { Button } from '@/components/ui/button'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { findPostByLink } from '@/helpers/postUrl'

const props = defineProps<{
  posts: { title: string; link: string }[]
  label?: string
  inputId?: string
}>()
const link = defineModel<string>()
const { t } = useI18n()
const open = ref(false)
const query = ref('')
const draft = ref('')
const selected = computed(() => findPostByLink(props.posts, link.value))
const caption = computed(() => selected.value?.title || link.value || t('settings.theme.selectPost'))
const results = computed(() => {
  const keyword = query.value.trim().toLowerCase()
  if (!keyword) return props.posts
  return props.posts.filter(
    (post) => post.title.toLowerCase().includes(keyword) || post.link.toLowerCase().includes(keyword)
  )
})

function setOpen(value: boolean) {
  if (value) {
    query.value = ''
    draft.value = link.value || ''
  }
  open.value = value
}

function select(url: string) {
  link.value = url
  open.value = false
}
</script>

<template>
  <div class="min-w-0" :class="{ 'max-w-sm': !inputId }">
    <Popover :open="open" @update:open="setOpen">
      <PopoverTrigger as-child>
        <button
          :id="inputId" type="button" :title="caption"
          :aria-label="[label, caption].filter(Boolean).join(' · ')"
          class="flex w-full min-w-0 cursor-pointer items-center gap-2 rounded-md border px-3 text-left text-sm transition-colors hover:border-primary/30 focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
          :class="[
            inputId ? 'h-9 border-transparent bg-muted/40' : 'h-10 border-input bg-background',
            link ? 'text-foreground' : 'text-muted-foreground',
          ]">
          <Link2 v-if="link && !selected" class="size-4 shrink-0 text-muted-foreground" />
          <BookOpen v-else class="size-4 shrink-0 text-primary" />
          <span class="min-w-0 flex-1 truncate">{{ caption }}</span>
          <ChevronDown class="size-4 shrink-0 text-muted-foreground" />
        </button>
      </PopoverTrigger>
      <PopoverContent
        align="start" class="w-[max(20rem,var(--radix-popover-trigger-width))] max-w-[calc(100vw-2rem)] p-2">
        <div class="flex items-center gap-2">
          <Input v-model="query" type="search" class="h-9 min-w-0" :placeholder="t('article.search')" :aria-label="t('article.search')" />
          <Button
            v-if="link" type="button" variant="ghost" size="sm"
            class="h-8 shrink-0 gap-1 text-xs text-muted-foreground hover:bg-muted"
            @click="select('')">
            <X class="size-3.5" />{{ t('common.clear') }}
          </Button>
        </div>
        <div class="my-1 max-h-56 overflow-y-auto">
          <button
            v-for="post in results"
            :key="post.link"
            type="button"
            class="flex w-full cursor-pointer items-center gap-2 rounded-md p-2 text-left text-sm hover:bg-muted focus-visible:bg-muted"
            :class="{ 'bg-primary/10 text-primary': post.link === selected?.link }"
            :aria-pressed="post.link === selected?.link"
            @click="select(post.link)">
            <span class="min-w-0 flex-1">
              <span class="block truncate">{{ post.title }}</span>
              <span class="block truncate text-xs text-muted-foreground">{{ post.link }}</span>
            </span>
            <Check v-if="post.link === selected?.link" class="size-4 shrink-0" />
          </button>
          <p v-if="!results.length" class="p-3 text-center text-sm text-muted-foreground" role="status">
            {{ t('settings.theme.noMatchingPosts') }}
          </p>
        </div>
        <div class="flex items-center gap-2 border-t border-border px-1 pt-2">
          <Link2 class="size-4 shrink-0 text-muted-foreground" />
          <Input
            v-model="draft" type="url" class="h-8 min-w-0 text-xs"
            :placeholder="t('article.urlPath')" :aria-label="t('article.urlPath')"
            @keydown.enter.prevent="select(draft.trim())" />
          <Button
            type="button" size="icon" variant="ghost"
            class="size-8 shrink-0 text-primary hover:bg-primary/10 hover:text-primary"
            :aria-label="t('common.save')" :title="t('common.save')" @click="select(draft.trim())">
            <Check class="size-4" />
          </Button>
        </div>
      </PopoverContent>
    </Popover>
  </div>
</template>
