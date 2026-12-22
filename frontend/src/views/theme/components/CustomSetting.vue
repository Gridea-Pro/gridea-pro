<template>
  <div class="pb-24 pt-4 md:pl-32">
    <div v-if="currentThemeConfig.length > 0">
      <div class="flex flex-col md:flex-row gap-8">
        <!-- Sidebar -->
        <aside v-if="groups.length > 0" class="w-full md:w-48 flex-shrink-0 md:border-r md:border-border md:pr-6">
          <nav class="space-y-1 sticky top-0">
            <button v-for="group in groups" :key="group" :class="[
              'w-full h-12 text-left px-3 py-2 text-sm rounded-md transition-colors',
              activeGroup === group
                ? 'text-primary bg-primary/10 font-medium cursor-pointer'
                : 'text-muted-foreground hover:bg-primary/10 hover:text-foreground cursor-pointer'
            ]" @click="activeGroup = group">
              {{ group }}
            </button>
          </nav>
        </aside>

        <!-- Right Content -->
        <div class="flex-1 min-w-0">
          <div class="space-y-6 m-0">
            <template v-for="item in activeFields" :key="item.name">
              <ThemeArrayEditor
                v-if="item.type === 'array'" v-model="form[item.name]" :item="item"
                :posts="postsWithLink" :image-url="getImageUrl" :pick-image="pickImage" />
              <div v-else class="space-y-2">
                <div class="flex justify-between items-center"
                  :class="{ 'max-w-sm': item.type === 'switch' || item.type === 'toggle' }">
                  <label class="text-sm font-medium text-foreground">{{ item.label }}</label>
                  <div v-if="item.type === 'switch' || item.type === 'toggle'">
                    <Switch v-model:checked="form[item.name]" size="sm" />
                  </div>
                </div>

                <div v-if="item.note" class="text-xs text-muted-foreground mb-2">{{ item.note }}</div>

                <!-- Input -->
                <div v-if="item.type === 'input' && !item.card" class="max-w-sm">
                  <Input v-model="form[item.name]" />
                </div>

                <!-- Color Input -->
                <div v-if="item.type === 'input' && item.card === 'color'" class="relative max-w-sm">
                  <Popover>
                    <PopoverTrigger as-child>
                      <button
                        class="flex items-center w-full px-3 py-2 border border-input rounded-md bg-background text-sm focus:outline-none focus:ring-2 focus:ring-ring text-left">
                        <div v-if="form[item.name]" class="w-4 h-4 rounded-full mr-2 border border-border"
                          :style="{ backgroundColor: form[item.name] }"></div>
                        <span v-else class="text-muted-foreground">{{ t('settings.theme.selectColor') }}</span>
                        <span class="flex-1">{{ form[item.name] }}</span>
                      </button>
                    </PopoverTrigger>
                    <PopoverContent class="w-auto p-3">
                      <color-card @change="form[item.name] = $event"></color-card>
                    </PopoverContent>
                  </Popover>
                </div>

                <ArticleSelectCard
                  v-if="item.type === 'input' && item.card === 'post'"
                  v-model="form[item.name]" :posts="postsWithLink" :label="item.label" />

                <!-- Select -->
                <div v-if="item.type === 'select' && item.options" class="max-w-sm">
                  <Select :model-value="String(form[item.name] || '')" @update:model-value="(v) => form[item.name] = v">
                    <SelectTrigger>
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem v-for="option in item.options" :key="String(option.value)"
                        :value="String(option.value)">
                        {{ option.label }}
                      </SelectItem>
                    </SelectContent>
                  </Select>
                </div>

                <!-- Select (was Radio) -->
                <div v-if="item.type === 'radio' && item.options">
                  <div class="w-full max-w-sm">
                    <Select :model-value="String(form[item.name] || '')"
                      @update:model-value="(v) => form[item.name] = v">
                      <SelectTrigger>
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem v-for="option in item.options" :key="String(option.value)"
                          :value="String(option.value)">
                          {{ option.label }}
                        </SelectItem>
                      </SelectContent>
                    </Select>
                  </div>
                </div>

                <!-- Textarea -->
                <div v-if="item.type === 'textarea'" class="max-w-sm">
                  <Textarea v-model="form[item.name]" rows="4" />
                </div>

                <!-- Picture Upload -->
                <div v-if="['picture-upload', 'picture', 'image'].includes(item.type)" class="space-y-3">
                  <Input v-model="form[item.name]" :placeholder="t('settings.theme.imageUrlPlaceholder')" class="max-w-sm" />
                  <div class="flex items-start gap-4">
                    <div
                      class="w-24 h-24 border border-dashed border-input rounded-lg flex items-center justify-center cursor-pointer hover:border-primary transition-colors relative overflow-hidden bg-background shrink-0"
                      @mouseenter="($event.currentTarget as HTMLElement).querySelector('.delete-btn')?.classList.remove('hidden')"
                      @mouseleave="($event.currentTarget as HTMLElement).querySelector('.delete-btn')?.classList.add('hidden')"
                      @click="handleImageUpload(item.name)">
                      <img v-if="form[item.name]" :src="getImageUrl(form[item.name])"
                        class="w-full h-full object-cover" />
                      <div v-else class="flex flex-col items-center text-muted-foreground">
                        <Upload class="w-6 h-6 mb-1" />
                      </div>
                      <!-- 悬浮删除/重置按钮 -->
                      <div v-if="form[item.name]"
                        class="delete-btn hidden absolute top-1 right-1 bg-destructive hover:bg-destructive/90 text-white rounded-full w-5 h-5 flex items-center justify-center z-10 shadow-sm border border-white transition-colors cursor-pointer"
                        :title="t('settings.theme.removeImage')" @click.stop="resetFormItem(item.name)">
                        <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20" fill="currentColor"
                          class="w-3.5 h-3.5">
                          <path
                            d="M6.28 5.22a.75.75 0 00-1.06 1.06L8.94 10l-3.72 3.72a.75.75 0 101.06 1.06L10 11.06l3.72 3.72a.75.75 0 101.06-1.06L11.06 10l3.72-3.72a.75.75 0 00-1.06-1.06L10 8.94 6.28 5.22z" />
                        </svg>
                      </div>
                    </div>
                  </div>
                </div>

                <!-- Markdown：复用编辑器的 CodeMirror 源码栏（此前是 Monaco，
                     为一个零主题使用的字段类型扛了 154 MB 依赖，已移除）。
                     SourceEditor 高度为 100%，需由外层给定高度。 -->
                <div v-if="item.type === 'markdown'"
                  class="border border-input rounded-lg overflow-hidden shadow-sm h-80">
                  <SourceEditor v-model:value="form[item.name]" />
                </div>

              </div>
            </template>
          </div>
        </div>
      </div>

      <footer-box>
        <div class="flex justify-between w-full">
          <Button variant="ghost" size="icon" class="h-8 w-8" :title="t('settings.theme.resetToDefaults')" @click="resetThemeCustomConfig">
            <RotateCcw class="w-4 h-4" />
          </Button>
          <Button variant="default"
            class="w-18 h-8 text-xs justify-center rounded-full bg-primary text-background hover:bg-primary/90 cursor-pointer"
            @click="saveThemeCustomConfig">
            {{ t('common.save') }}
          </Button>
        </div>
      </footer-box>
    </div>

    <div v-else class="flex flex-col items-center justify-center py-20 text-muted-foreground">
      <img class="w-32 h-32 mb-4 opacity-50" src="@/assets/images/graphic-empty-box.svg" alt="">
      <div class="text-lg">{{ t('settings.theme.noCustomConfig') }}</div>
    </div>
  </div>
</template>

<script lang="ts" setup>
import { ref, reactive, computed, onMounted, watch } from 'vue'
import { Upload, RotateCcw } from '@lucide/vue'
import type { IThemeConfigItem } from '@/interfaces/theme'
import { useI18n } from 'vue-i18n'
import { saveErrorMessage } from '@/helpers/error-i18n'
import { useSiteStore } from '@/stores/site'
import { toast } from '@/helpers/toast'
import { postUrl } from '@/helpers/postUrl'
import SourceEditor from '@/components/editor/SourceEditor.vue'
import FooterBox from '@/components/FooterBox/index.vue'
import ColorCard from '@/components/ColorCard/index.vue'
import ArticleSelectCard from '@/views/articles/list/components/ArticleSelectCard.vue'
import ThemeArrayEditor from './ThemeArrayEditor.vue'
import { Input } from '@/components/ui/input'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { SaveThemeCustomConfigFromFrontend, UploadThemeCustomConfigImage } from '@/wailsjs/go/facade/ThemeFacade'

// Modal logic replacement
const confirmReset = (callback: () => void) => {
  if (confirm(t('settings.theme.resetConfirm'))) {
    callback()
  }
}

const { t } = useI18n()
const siteStore = useSiteStore()
// 表单所属的站点与主题，保存时交给后端核对：保存只作用于当前站点的当前主题
const formSiteDir = siteStore.site.appDir
const formThemeName = siteStore.site.themeConfig?.themeName || ''

const form = reactive<Record<string, any>>({})

const currentThemeConfig = computed<IThemeConfigItem[]>(() => {
  const val = siteStore.site.currentThemeConfig
  return Array.isArray(val) ? val : []
})

const groupName = (item: IThemeConfigItem) => item.group || t('settings.theme.customConfig')
const groups = computed(() => {
  const items = currentThemeConfig.value
  return items.some(item => item.group) ? [...new Set(items.map(groupName))] : []
})
const activeGroup = ref('')
const activeFields = computed(() => currentThemeConfig.value.filter(
  item => !groups.value.length || groupName(item) === activeGroup.value
))

watch(groups, (newVal) => {
  if (newVal.length > 0 && !newVal.includes(activeGroup.value)) {
    activeGroup.value = newVal[0]
  }
}, { immediate: true })

const postsWithLink = computed(() => siteStore.posts
  .filter((post) => post.published && post.fileName)
  .map((post) => ({
    title: post.title,
    link: postUrl(siteStore.currentDomain, siteStore.themeConfig.postPath, post.fileName).replace(/\/?$/, '/'),
  })))

const getImageUrl = (path: string) => {
  if (!path) return ''
  if (path.startsWith('http') || path.startsWith('data:')) return path

  let fullPath = path
  if (path.startsWith('/media/')) {
    fullPath = `${siteStore.site.appDir}/themes/${siteStore.site.themeConfig.themeName}/assets${path}`
  } else if (path.startsWith('/images/')) {
    fullPath = `${siteStore.site.appDir}${path}`
  }

  return `/local-file?path=${encodeURIComponent(fullPath)}`
}

// 表单和站点配置保留独立快照，避免保存失败或重置时复用未保存的值。
const copyConfig = <T,>(value: T): T => JSON.parse(JSON.stringify(value))

const loadCustomConfig = () => {
  Object.assign(form, copyConfig(siteStore.themeCustomConfig))
  currentThemeConfig.value.forEach((item) => {
    if (form[item.name] === undefined && item.value !== undefined) {
      form[item.name] = copyConfig(item.value)
    }
  })
}

onMounted(() => {
  loadCustomConfig()
})

const saveThemeCustomConfig = async () => {
  try {
    const saved = copyConfig(form)
    await SaveThemeCustomConfigFromFrontend(saved, formSiteDir, formThemeName)
    if (siteStore.appDir === formSiteDir && siteStore.themeConfig.themeName === formThemeName) {
      siteStore.themeCustomConfig = saved
    }
    toast.success(t('settings.theme.configSaved'))
  } catch (e) {
    console.error(e)
    toast.error(saveErrorMessage(e, t))
  }
}

const resetThemeCustomConfig = () => {
  confirmReset(async () => {
    try {
      await SaveThemeCustomConfigFromFrontend({}, formSiteDir, formThemeName)
      if (siteStore.appDir !== formSiteDir || siteStore.themeConfig.themeName !== formThemeName) return
      siteStore.themeCustomConfig = {}
      Object.keys(form).forEach(key => {
        delete form[key]
      })
      loadCustomConfig()
      toast.success(t('settings.theme.resetSuccess'))
    } catch (e) {
      console.error(e)
      toast.error(t('settings.theme.resetFailed'))
    }
  })
}

const pickImage = async () => {
  try {
    const filePath = await (window as any).go.app.App.OpenImageDialog()
    if (filePath) return await UploadThemeCustomConfigImage(filePath)
  } catch (error) {
    toast.error(`${t('settings.theme.uploadFailed')}: ${error}`)
  }
}

const handleImageUpload = async (name: string) => {
  const url = await pickImage()
  if (url) form[name] = url
}

const resetFormItem = (name: string) => {
  const original = currentThemeConfig.value.find(item => item.name === name)
  if (original) form[name] = original.value
}
</script>
