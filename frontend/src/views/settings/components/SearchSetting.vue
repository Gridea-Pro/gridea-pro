<template>
  <p v-if="loadFailed" role="alert" class="p-6 text-sm text-destructive">{{ t('settings.loadFailedNoSave') }}</p>
  <div v-else-if="ready" class="@container flex h-full flex-col">
    <div class="mx-auto flex min-h-0 w-full max-w-4xl flex-1 flex-col @lg:flex-row">
      <nav
        :aria-label="t(`settings.${section}.title`)"
        class="my-6 hidden w-36 shrink-0 flex-col gap-1 overflow-y-auto border-r border-border px-3 @lg:flex @2xl:my-8 @2xl:w-48 @2xl:px-5">
        <button
          v-for="g in groups" :key="g.key" type="button"
          :aria-current="activeGroup === g.key ? 'true' : undefined"
          class="flex min-h-10 shrink-0 cursor-pointer items-center justify-between gap-1 rounded-md px-2 py-2 text-left text-sm [overflow-wrap:anywhere] transition-colors @2xl:gap-2 @2xl:px-3"
          :class="activeGroup === g.key
            ? 'bg-primary/10 font-medium text-primary'
            : 'text-muted-foreground hover:bg-primary/10 hover:text-foreground'"
          @click="activeGroup = g.key">
          {{ g.label }}
          <AlertCircle
            v-if="conflictGroups.has(g.key)" class="size-3.5 shrink-0 text-destructive"
            :aria-label="t('settings.searchConflict')" />
        </button>
      </nav>

      <div class="px-5 pt-5 @lg:hidden">
        <DropdownMenu>
          <DropdownMenuTrigger
            class="flex max-w-full cursor-pointer items-center gap-1.5 rounded-sm text-sm font-medium text-primary focus-visible:ring-2 focus-visible:ring-ring">
            {{ groups.find(g => g.key === activeGroup)?.label }}
            <ChevronDown class="size-4 shrink-0" />
            <AlertCircle v-if="conflictGroups.size" class="size-3.5 text-destructive" :aria-label="t('settings.searchConflict')" />
          </DropdownMenuTrigger>
          <DropdownMenuContent align="start" class="min-w-44">
            <DropdownMenuItem
              v-for="g in groups" :key="g.key" class="cursor-pointer gap-3 py-2"
              :class="{ 'text-primary font-medium': activeGroup === g.key }"
              @select="activeGroup = g.key">
              <span class="flex-1">{{ g.label }}</span>
              <AlertCircle v-if="conflictGroups.has(g.key)" class="size-3.5 text-destructive" :aria-label="t('settings.searchConflict')" />
              <Check v-if="g.key === activeGroup" class="size-4" />
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>

      <div ref="content" class="min-w-0 flex-1 overflow-y-auto px-5 py-5 @lg:py-6 @2xl:px-9 @2xl:py-8">
        <div class="space-y-6">
          <div v-for="field in activeFields" :key="field.name" class="min-w-0 space-y-2">
            <div class="flex items-center justify-between gap-4">
              <label :id="field.name + '-label'" :for="field.name" class="text-sm font-medium">
                {{ field.label }}
              </label>
              <Switch
                v-if="field.type === 'switch'" :id="field.name" size="sm"
                :checked="!!form[field.name]" :aria-labelledby="field.name + '-label'"
                @update:checked="(v: boolean) => form[field.name] = v" />
            </div>

            <Input
              v-if="field.type === 'input' || field.type === 'picture-upload'"
              :id="field.name" v-model="form[field.name]" :placeholder="field.placeholder"
              :type="field.name === 'agentSearchUrl' ? 'url' : 'text'"
              :aria-invalid="field.name === 'agentSearchUrl' && invalidUrl"
              :aria-describedby="field.name + '-help'"
              @update:model-value="invalidUrl = false" />
            <Textarea
              v-else-if="field.type === 'textarea'" :id="field.name" v-model="form[field.name]"
              :placeholder="field.placeholder" :rows="field.rows || 4" />
            <template v-else-if="field.type === 'category-multi'">
              <div
                v-if="siteStore.site.categories.length" role="group" :aria-labelledby="field.name + '-label'"
                class="flex flex-wrap gap-x-5 gap-y-2">
                <label
                  v-for="c in siteStore.site.categories" :key="c.id"
                  class="flex cursor-pointer items-center gap-2 text-sm">
                  <Checkbox
                    :checked="(form[field.name] || []).includes(c.slug)"
                    @update:checked="(v: boolean) => toggleSlug(field.name, c.slug, v)" />
                  {{ c.name }}
                </label>
              </div>
              <p v-else class="text-xs text-muted-foreground">{{ t('settings.geo.llmsTxtOptionalEmpty') }}</p>
            </template>
            <template v-if="field.type === 'picture-upload'">
              <div class="flex items-start gap-4">
                <div
                  class="w-24 h-24 border border-dashed border-input rounded-lg flex items-center justify-center cursor-pointer hover:border-primary transition-colors relative overflow-hidden bg-background shrink-0"
                  @mouseenter="($event.currentTarget as HTMLElement).querySelector('.delete-btn')?.classList.remove('hidden')"
                  @mouseleave="($event.currentTarget as HTMLElement).querySelector('.delete-btn')?.classList.add('hidden')"
                  @click="handleImageUpload(field.name)">
                  <img v-if="form[field.name]" :src="getImageUrl(form[field.name])"
                    class="w-full h-full object-cover" />
                  <div v-else class="flex flex-col items-center text-muted-foreground">
                    <Upload class="w-6 h-6 mb-1" />
                  </div>
                  <div v-if="form[field.name]"
                    class="delete-btn hidden absolute top-1 right-1 bg-destructive hover:bg-destructive/90 text-white rounded-full w-5 h-5 flex items-center justify-center z-10 shadow-sm border border-white transition-colors cursor-pointer"
                    :title="t('settings.theme.removeImage')" @click.stop="form[field.name] = ''">
                    <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20" fill="currentColor" class="w-3.5 h-3.5">
                      <path d="M6.28 5.22a.75.75 0 00-1.06 1.06L8.94 10l-3.72 3.72a.75.75 0 101.06 1.06L10 11.06l3.72 3.72a.75.75 0 101.06-1.06L11.06 10l3.72-3.72a.75.75 0 00-1.06-1.06L10 8.94 6.28 5.22z" />
                    </svg>
                  </div>
                </div>
              </div>
            </template>

            <p
              v-if="field.desc" :id="field.name + '-help'" class="text-xs leading-relaxed break-words"
              :class="field.name === 'agentSearchUrl' && invalidUrl ? 'text-destructive' : 'text-muted-foreground'">
              {{ field.desc }}
            </p>
            <div
              v-if="editor.conflicts.has(field.name)" role="alert" data-search-conflict
              class="space-y-2 border-l-2 border-primary pl-3 text-xs">
              <p class="font-medium">{{ t('settings.searchConflict') }}</p>
              <p class="max-h-24 overflow-auto break-words whitespace-pre-wrap text-muted-foreground select-text">{{ conflictValue(field.name) }}</p>
              <div class="flex flex-wrap gap-2">
                <Button
                  size="sm" variant="outline" class="h-7 rounded-full text-xs"
                  @click="editor.resolve(field.name, false)">{{ t('settings.useLatest') }}</Button>
                <Button
                  size="sm" variant="outline" class="h-7 rounded-full text-xs"
                  @click="editor.resolve(field.name, true)">{{ t('settings.keepDraft') }}</Button>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>

    <footer class="flex shrink-0 justify-end border-t border-border bg-background px-6 py-3">
      <Button
        :disabled="saving" class="h-8 min-w-18 cursor-pointer rounded-full text-xs"
        @click="submit">
        {{ t('common.save') }}
      </Button>
    </footer>
  </div>
</template>

<script lang="ts" setup>
import { ref, computed, onMounted, onActivated, onDeactivated, onUnmounted, nextTick, watch } from 'vue'
import { AlertCircle, Check, ChevronDown, Upload } from '@lucide/vue'
import { useI18n } from 'vue-i18n'
import { toast } from '@/helpers/toast'
import { Input } from '@/components/ui/input'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { Checkbox } from '@/components/ui/checkbox'
import type { useSearchEditor } from '../searchEditor'
import { UploadThemeCustomConfigImage } from '@/wailsjs/go/facade/ThemeFacade'
import type { domain } from '@/wailsjs/go/models'
import { useSiteStore } from '@/stores/site'

const props = defineProps<{
  section: 'seo' | 'geo'
  editor: ReturnType<typeof useSearchEditor<domain.SeoSetting>>
}>()
const { form, ready, saving } = props.editor
const { t } = useI18n()
const siteStore = useSiteStore()

type FieldType = 'switch' | 'input' | 'textarea' | 'picture-upload' | 'category-multi'
interface FieldDef {
  group: string
  name: keyof domain.SeoSetting
  type: FieldType
  label: string
  placeholder?: string
  desc?: string
  rows?: number
}

const groups = computed(() => props.section === 'geo' ? [
  { key: 'llms', label: t('settings.geo.groupLlms') },
  { key: 'agent', label: t('settings.geo.groupAgent') },
] : [
  { key: 'basic', label: t('settings.seo.groupBasic') },
  { key: 'social', label: t('settings.seo.groupSocial') },
  { key: 'jsonld', label: t('settings.seo.groupJsonLd') },
  { key: 'verification', label: t('settings.seo.groupVerification') },
  { key: 'analytics', label: t('settings.seo.groupAnalytics') },
  { key: 'indexing', label: t('settings.seo.groupIndexing') },
  { key: 'custom', label: t('settings.seo.groupCustom') },
])

const fields = computed<FieldDef[]>(() => props.section === 'geo' ? [
  { group: 'llms', name: 'llmsTxtEnabled', type: 'switch',
    label: t('settings.geo.llmsTxtEnabled'), desc: t('settings.geo.llmsTxtEnabledDesc') },
  { group: 'llms', name: 'llmsTxtExtra', type: 'textarea', rows: 8,
    label: t('settings.geo.llmsTxtExtra'), placeholder: t('settings.geo.llmsTxtExtraPlaceholder'),
    desc: t('settings.geo.llmsTxtExtraDesc') },
  { group: 'llms', name: 'llmsTxtOptionalCategories', type: 'category-multi',
    label: t('settings.geo.llmsTxtOptional'), desc: t('settings.geo.llmsTxtOptionalDesc') },
  { group: 'agent', name: 'agentSearchEnabled', type: 'switch',
    label: t('settings.geo.agentSearchEnabled'), desc: t('settings.geo.agentSearchEnabledDesc') },
  { group: 'agent', name: 'agentSearchUrl', type: 'input',
    label: t('settings.geo.agentSearchUrl'), placeholder: 'https://agent.example.com/.well-known/search',
    desc: t('settings.geo.agentSearchUrlDesc') },
] : [
  // —— 基础 SEO ——
  { group: 'basic', name: 'homeTitle', type: 'input',
    label: t('settings.seo.homeTitle'), placeholder: t('settings.seo.homeTitlePlaceholder'),
    desc: t('settings.seo.homeTitleDesc') },
  { group: 'basic', name: 'metaDescription', type: 'textarea', rows: 3,
    label: t('settings.seo.metaDescription'), placeholder: t('settings.seo.metaDescriptionPlaceholder'),
    desc: t('settings.seo.metaDescriptionDesc') },
  { group: 'basic', name: 'metaKeywords', type: 'input',
    label: t('settings.seo.metaKeywords'), placeholder: t('settings.seo.metaKeywordsPlaceholder'),
    desc: t('settings.seo.metaKeywordsDesc') },
  { group: 'basic', name: 'enableCanonicalURL', type: 'switch',
    label: t('settings.seo.canonicalURL'), desc: t('settings.seo.canonicalURLDesc') },
  { group: 'basic', name: 'ogDefaultImage', type: 'picture-upload',
    label: t('settings.seo.ogDefaultImage'), placeholder: t('settings.seo.ogDefaultImagePlaceholder'),
    desc: t('settings.seo.ogDefaultImageDesc') },

  // —— 社交分享 ——
  { group: 'social', name: 'enableOpenGraph', type: 'switch',
    label: t('settings.seo.openGraph'), desc: t('settings.seo.openGraphDesc') },
  { group: 'social', name: 'twitterSite', type: 'input',
    label: t('settings.seo.twitterSite'), placeholder: '@yoursite', desc: t('settings.seo.twitterSiteDesc') },
  { group: 'social', name: 'twitterCreator', type: 'input',
    label: t('settings.seo.twitterCreator'), placeholder: '@author', desc: t('settings.seo.twitterCreatorDesc') },

  // —— 结构化数据 ——
  { group: 'jsonld', name: 'enableJsonLD', type: 'switch',
    label: t('settings.seo.jsonLD'), desc: t('settings.seo.jsonLDDesc') },

  // —— 站长平台验证 ——
  { group: 'verification', name: 'googleSearchConsoleCode', type: 'input',
    label: t('settings.seo.googleSearchConsole'), placeholder: t('settings.seo.googleSearchConsolePlaceholder'),
    desc: t('settings.seo.googleSearchConsoleDesc') },
  { group: 'verification', name: 'bingVerificationCode', type: 'input',
    label: t('settings.seo.bingVerification'), desc: t('settings.seo.bingVerificationDesc') },
  { group: 'verification', name: 'baiduVerificationCode', type: 'input',
    label: t('settings.seo.baiduVerification'), desc: t('settings.seo.baiduVerificationDesc') },
  { group: 'verification', name: '360VerificationCode', type: 'input',
    label: t('settings.seo.so360Verification'), desc: t('settings.seo.so360VerificationDesc') },
  { group: 'verification', name: 'yandexVerificationCode', type: 'input',
    label: t('settings.seo.yandexVerification'), desc: t('settings.seo.yandexVerificationDesc') },

  // —— 网站分析统计 ——
  { group: 'analytics', name: 'googleAnalyticsId', type: 'input',
    label: t('settings.seo.googleAnalytics'), placeholder: 'G-XXXXXXXXXX',
    desc: t('settings.seo.googleAnalyticsDesc') },
  { group: 'analytics', name: 'baiduAnalyticsId', type: 'input',
    label: t('settings.seo.baiduAnalytics'), placeholder: t('settings.seo.baiduAnalyticsPlaceholder'),
    desc: t('settings.seo.baiduAnalyticsDesc') },
  { group: 'analytics', name: 'plausibleDomain', type: 'input',
    label: t('settings.seo.plausibleDomain'), placeholder: 'example.com',
    desc: t('settings.seo.plausibleDomainDesc') },
  { group: 'analytics', name: 'umamiWebsiteId', type: 'input',
    label: t('settings.seo.umamiWebsiteId'), desc: t('settings.seo.umamiWebsiteIdDesc') },
  { group: 'analytics', name: 'umamiScriptUrl', type: 'input',
    label: t('settings.seo.umamiScriptUrl'), placeholder: 'https://analytics.example.com/script.js',
    desc: t('settings.seo.umamiScriptUrlDesc') },
  { group: 'analytics', name: 'cloudflareWebAnalyticsToken', type: 'input',
    label: t('settings.seo.cloudflareWebAnalytics'), desc: t('settings.seo.cloudflareWebAnalyticsDesc') },

  // —— 站点索引 ——
  { group: 'indexing', name: 'sitemapEnabled', type: 'switch',
    label: t('settings.seo.sitemapEnabled'), desc: t('settings.seo.sitemapEnabledDesc') },
  { group: 'indexing', name: 'robotsEnabled', type: 'switch',
    label: t('settings.seo.robotsEnabled'), desc: t('settings.seo.robotsEnabledDesc') },
  { group: 'indexing', name: 'robotsCustom', type: 'textarea', rows: 6,
    label: t('settings.seo.robotsCustom'), placeholder: t('settings.seo.robotsCustomPlaceholder'),
    desc: t('settings.seo.robotsCustomDesc') },

  // —— 自定义代码 ——
  { group: 'custom', name: 'customHeadCode', type: 'textarea',
    label: t('settings.seo.customHeadCode'), placeholder: t('settings.seo.customHeadCodePlaceholder'),
    desc: t('settings.seo.customHeadCodeDesc') },
  { group: 'custom', name: 'customBodyStartCode', type: 'textarea',
    label: t('settings.seo.customBodyStartCode'), placeholder: t('settings.seo.customBodyStartCodePlaceholder'),
    desc: t('settings.seo.customBodyStartCodeDesc') },
  { group: 'custom', name: 'customBodyEndCode', type: 'textarea',
    label: t('settings.seo.customBodyEndCode'), placeholder: t('settings.seo.customBodyEndCodePlaceholder'),
    desc: t('settings.seo.customBodyEndCodeDesc') },
])

const activeGroup = ref(groups.value[0].key)
const activeFields = computed(() => fields.value.filter(f => f.group === activeGroup.value))

const content = ref<HTMLElement | null>(null)
const conflictGroups = computed(() => new Set(
  fields.value.filter(field => props.editor.conflicts.has(field.name)).map(field => field.group),
))
watch(activeGroup, () => {
  content.value?.scrollTo(0, 0)
  refresh()
})

const conflictValue = (name: string) => {
  const value = props.editor.conflicts.get(name)
  if (typeof value === 'boolean') return t(value ? 'settings.network.enabled' : 'settings.network.disabled')
  if (Array.isArray(value)) {
    return value.map(slug => siteStore.site.categories.find(c => c.slug === slug)?.name ?? slug).join(', ') || '—'
  }
  return value || '—'
}

const invalidUrl = ref(false)
const loadFailed = ref(false)

let listening = false
async function refresh() {
  try {
    await props.editor.load()
    loadFailed.value = false
  } catch (e) {
    // 刷新失败仍保留可见草稿，保存时仓库会再次比对最新值。
    console.error('Failed to load search settings', e)
    if (!ready.value) {
      loadFailed.value = true
      toast.error(t('settings.loadFailedNoSave'))
    }
  }
}

function startRefresh() {
  if (listening) return
  listening = true
  window.addEventListener('focus', refresh)
  refresh()
}
function stopRefresh() {
  listening = false
  window.removeEventListener('focus', refresh)
}
onMounted(startRefresh)
onActivated(startRefresh)
onDeactivated(stopRefresh)
onUnmounted(stopRefresh)

const submit = async () => {
  try {
    if (props.section === 'geo') form.agentSearchUrl = (form.agentSearchUrl ?? '').trim()
    if (await props.editor.save(fields.value.map(field => field.name))) {
      toast.success(t(`settings.${props.section}.saveSuccess`))
    } else {
      const conflict = fields.value.find(field => props.editor.conflicts.has(field.name))
      if (conflict) {
        activeGroup.value = conflict.group
        await nextTick()
        content.value?.querySelector('[data-search-conflict]')?.scrollIntoView({ block: 'center' })
      }
    }
  } catch (e) {
    if (props.section === 'geo' && String(e).includes('agentSearchUrl')) {
      // 两组一起保存，地址错误时要把用户带回对应的输入框。
      activeGroup.value = 'agent'
      invalidUrl.value = true
      await nextTick()
      content.value?.querySelector<HTMLInputElement>('#agentSearchUrl')?.focus()
      toast.error(t('settings.geo.agentSearchUrlDesc'))
      return
    }
    console.error(e)
    toast.error(t(`settings.${props.section}.saveFailed`))
  }
}

const toggleSlug = (name: string, slug: string, on: boolean) => {
  const list: string[] = (form[name] || []).filter((s: string) => s !== slug)
  if (on) list.push(slug)
  form[name] = list
}

// Picture upload helpers（参照 CustomSetting.vue 的实现）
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

const handleImageUpload = async (fieldName: string) => {
  try {
    const filePath = await (window as any).go.app.App.OpenImageDialog()
    if (!filePath) return
    const uploadedUrl = await UploadThemeCustomConfigImage(filePath)
    form[fieldName] = uploadedUrl
  } catch (error) {
    console.error('Image upload error', error)
    toast.error(`${t('settings.theme.uploadFailed')}: ${error}`)
  }
}
</script>
