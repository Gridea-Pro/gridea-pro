/**
 * 文章表单数据模型 Composable
 *
 * 职责：
 * - 表单 reactive 数据模型定义
 * - 编辑/新建时的表单初始化 (buildCurrentForm)
 * - 文件名生成、URL 校验
 * - Tag / Category 管理
 * - 日期 computed getter/setter（与 @internationalized/date 桥接）
 * - 特色图片选择 / 显示 / 清除
 * - formatForm → facade.PostForm 构建
 *
 * 从 ArticleUpdate.vue 精确迁移，零回归。
 */

import { ref, reactive, computed, toRaw, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useSiteStore } from '@/stores/site'
import { useArticleStats } from './useArticleStats'
import { useArticleImageUrl } from '../../shared/useImageUrl'
import { generateId } from '@/utils/id'
import dayjs from 'dayjs'
import customParseFormat from 'dayjs/plugin/customParseFormat'
import slug from '@/helpers/slug'
import ga from '@/helpers/analytics'
import { toast } from '@/helpers/toast'
import { UrlFormats } from '@/helpers/enums'
import { facade } from '@/wailsjs/go/models'
import type { IPost } from '@/interfaces/post'
import {
    type DateValue,
    getLocalTimeZone,
    fromDate,
    CalendarDate,
} from '@internationalized/date'

// 严格按 'YYYY-MM-DD HH:mm:ss' 解析日期时间手动输入
dayjs.extend(customParseFormat)

/** 特色图片内部数据结构 */
export interface FeatureImageData {
    path: string
    name: string
    type: string
}

/** 表单 reactive 类型 */
export interface ArticleFormState {
    id: string
    title: string
    description: string  // SEO 描述（meta description），留空则回退到摘要
    fileName: string
    tags: string[]
    category: string     // 分类名称（显示用）
    categoryId: string   // 分类 UUID（存储主键）
    categories: string[]
    createdAt: dayjs.Dayjs
    content: string
    published: boolean
    hideInList: boolean
    isTop: boolean
    featureImage: FeatureImageData
    featureImagePath: string
    deleteFileName: string
}

export function useArticleForm(
    articleFileName: () => string,
    initialHideInList?: () => boolean,
) {
    const { t } = useI18n()
    const siteStore = useSiteStore()
    const { getFeaturePreviewUrl, getImageUrl } = useArticleImageUrl()

    // ── 表单数据模型 ──────────────────────────────────────

    const form = reactive<ArticleFormState>({
        id: generateId(),
        title: '',
        description: '',
        fileName: '',
        tags: [],
        category: '',
        categoryId: '',
        categories: [],
        createdAt: dayjs(),
        content: '',
        published: false,
        hideInList: false,
        isTop: false,
        featureImage: { path: '', name: '', type: '' },
        featureImagePath: '',
        deleteFileName: '',
    })

    // ── 编辑状态追踪 ──────────────────────────────────────

    let originalFileName = ''
    let fileNameChanged = false

    const previewTimestamp = ref(Date.now())
    const tagInput = ref('')
    const changedAfterLastSave = ref(false)
    const articleStatusTip = ref('')

    // ── 文章统计 ──────────────────────────────────────────

    const { stats: articleStats } = useArticleStats(() => form.content)

    // ── 计算属性 ──────────────────────────────────────────

    const canSubmit = computed(() => {
        return form.title && form.content
    })

    const availableTags = computed(() => {
        return siteStore.tags.map((tag) => tag.name)
    })

    // 返回 {name, slug, id} 对象数组，供 UI 显示 name、存储 UUID
    const availableCategories = computed(() => {
        return siteStore.categories.map((category) => ({
            name: category.name,
            slug: category.slug,
            id: category.id,
        }))
    })

    // ── Tag 操作 ──────────────────────────────────────────

    const addTag = () => {
        const val = tagInput.value.trim()
        if (val && !form.tags.includes(val)) {
            form.tags.push(val)
        }
        tagInput.value = ''
    }

    const removeTag = (tag: string) => {
        form.tags = form.tags.filter((t) => t !== tag)
    }

    const selectTag = (tag: string) => {
        if (!form.tags.includes(tag)) {
            form.tags.push(tag)
        }
    }

    // ── 日期桥接 (@internationalized/date ↔ dayjs) ───────

    const dateValue = computed<DateValue>({
        get: () => {
            let dVal = form.createdAt
            if (!dayjs.isDayjs(dVal) || !dVal.isValid()) {
                dVal = dayjs()
            }
            try {
                const d = dVal.toDate()
                const zdt = fromDate(d, getLocalTimeZone())
                return new CalendarDate(zdt.year, zdt.month, zdt.day)
            } catch (e) {
                console.error('Failed to convert date', e)
                const now = new Date()
                return new CalendarDate(now.getFullYear(), now.getMonth() + 1, now.getDate())
            }
        },
        set: (val: DateValue) => {
            if (!val) return
            const current = dayjs.isDayjs(form.createdAt) && form.createdAt.isValid() ? form.createdAt : dayjs()
            const newDate = current
                .year(val.year)
                .month(val.month - 1)
                .date(val.day)
            form.createdAt = newDate
        },
    })

    // 完整日期时间桥接：日历下方的输入框直接呈现并接受 'YYYY-MM-DD HH:mm:ss'，
    // 方便用户手敲快速改时间。set 严格解析，非法输入直接忽略（由组件侧草稿回滚）。
    const dateTimeValue = computed({
        get: () => {
            return dayjs.isDayjs(form.createdAt) && form.createdAt.isValid()
                ? form.createdAt.format('YYYY-MM-DD HH:mm:ss')
                : ''
        },
        set: (val: string) => {
            const parsed = dayjs(val, 'YYYY-MM-DD HH:mm:ss', true)
            if (parsed.isValid()) {
                form.createdAt = parsed
            }
        },
    })

    // ── Feature Image ─────────────────────────────────────

    const featureDisplayValue = computed({
        get: () => {
            if (form.featureImage.path) {
                const postImagesIndex = form.featureImage.path.indexOf('/post-images/')
                if (postImagesIndex !== -1) {
                    return form.featureImage.path.substring(postImagesIndex)
                }
                return form.featureImage.path
            }
            return form.featureImagePath
        },
        set: (val: string) => {
            if (form.featureImage.path && val !== form.featureImage.path) {
                const postImagesIndex = form.featureImage.path.indexOf('/post-images/')
                if (postImagesIndex !== -1) {
                    const relativePath = form.featureImage.path.substring(postImagesIndex)
                    if (val === relativePath) return
                }
                form.featureImage = { path: '', name: '', type: '' }
            }
            form.featureImagePath = val
        },
    })

    const featureImagePreviewSrc = computed(() => {
        return getFeaturePreviewUrl(
            form.featureImage.path,
            form.featureImagePath,
            previewTimestamp.value,
        )
    })

    const selectFeatureImage = async () => {
        try {
            const filePath = await (window as any).go.app.App.OpenImageDialog()
            if (!filePath) return

            const fileName = filePath.split(/[\\/]/).pop() || ''
            const ext = fileName.split('.').pop()?.toLowerCase() || ''
            const mimeTypes: Record<string, string> = {
                jpg: 'image/jpeg',
                jpeg: 'image/jpeg',
                png: 'image/png',
                gif: 'image/gif',
                webp: 'image/webp',
            }
            const mimeType = mimeTypes[ext] || 'image/jpeg'

            form.featureImage = { name: fileName, path: filePath, type: mimeType }
            form.featureImagePath = ''

            ga('Post', 'Post - set-local-feature-image', '')
        } catch (error) {
            console.error('selectFeatureImage: error', error)
            toast.error(t('settings.theme.uploadFailed'))
        }
    }

    const clearFeatureImage = () => {
        form.featureImage = { path: '', name: '', type: '' }
        form.featureImagePath = ''
    }

    // ── 表单初始化 ────────────────────────────────────────

    // 表单是否已从后端数据成功初始化。用它替代"标题是否为空"的脆弱启发式——
    // 否则用户编辑空标题草稿时，任意外部文件变动触发的 posts 刷新会把正在编辑的内容覆盖丢失。
    let formInitialized = false
    const buildCurrentForm = () => {
        const fileName = articleFileName()
        previewTimestamp.value = Date.now()
        formInitialized = false
        originalFileName = ''

        if (fileName) {
            fileNameChanged = true
            const currentPost = siteStore.posts.find(
                (item: IPost) => item.fileName === fileName,
            )
            if (currentPost) {
                originalFileName = currentPost.fileName

                form.id = currentPost.id || generateId()
                form.title = currentPost.title
                form.description = currentPost.description || ''
                form.fileName = currentPost.fileName
                form.tags = currentPost.tags || []

                // 优先用 categoryIds[0]（UUID）初始化，否则用分类名称和 availableCategories 反查
                const firstCategoryId =
                    currentPost.categoryIds && currentPost.categoryIds.length > 0
                        ? currentPost.categoryIds[0]
                        : ''
                if (firstCategoryId) {
                    const matched = siteStore.categories.find(
                        (c) => c.id === firstCategoryId,
                    )
                    form.category = matched ? matched.name : firstCategoryId
                    form.categoryId = firstCategoryId
                } else {
                    form.category =
                        currentPost.categories && currentPost.categories.length > 0
                            ? currentPost.categories[0]
                            : ''
                    // 尝试通过名称查找对应 id
                    const matchedByName = siteStore.categories.find(
                        (c) => c.name === form.category,
                    )
                    form.categoryId = matchedByName ? matchedByName.id : ''
                }
                form.categories = currentPost.categories || []
                // 兼容：优先读取 createdAt，若无则读可能遗留的 date (为了前端类型兼容性判断)
                const createTime = currentPost.createdAt || (currentPost as any).date
                form.createdAt = dayjs(createTime).isValid()
                    ? dayjs(createTime)
                    : dayjs()
                form.content = currentPost.content
                formInitialized = true
                console.log('[useArticleForm] Form populated:', {
                    title: form.title,
                    contentLength: form.content?.length || 0,
                    fileName: form.fileName
                })
                form.published = currentPost.published
                form.hideInList = currentPost.hideInList
                form.isTop = currentPost.isTop

                if (currentPost.feature && currentPost.feature.includes('http')) {
                    form.featureImagePath = currentPost.feature
                    form.featureImage = { path: '', name: '', type: '' }
                } else if (
                    currentPost.feature &&
                    currentPost.feature.startsWith('/post-images/')
                ) {
                    const fName = currentPost.feature.substring(13)
                    const absolutePath = `${siteStore.site.appDir}/post-images/${fName}`
                    form.featureImage.path = absolutePath
                    form.featureImage.name = fName
                    form.featureImagePath = ''
                } else {
                    form.featureImage = { path: '', name: '', type: '' }
                    form.featureImagePath = ''
                }
            }
        } else {
            if (initialHideInList?.()) {
                form.hideInList = true
            }
            if (siteStore.site.themeConfig.postUrlFormat === UrlFormats.ShortId) {
                form.fileName = generateId()
            }
        }
    }

    // ── 标题 / 文件名变更处理 ─────────────────────────────

    const handleTitleChange = () => {
        if (
            !fileNameChanged &&
            siteStore.site.themeConfig.postUrlFormat === UrlFormats.Slug
        ) {
            form.fileName = slug(form.title)
        }
    }

    const handleFileNameChange = (val: any) => {
        fileNameChanged = !!val
    }

    // ── 文件名构建 & URL 校验 ──────────────────────────────

    const buildFileName = () => {
        if (form.fileName !== '') return

        form.fileName =
            siteStore.site.themeConfig.postUrlFormat === UrlFormats.Slug
                ? slug(form.title)
                : generateId()
    }

    const checkArticleUrlValid = (): boolean => {
        const normalizedTarget = form.fileName.toLowerCase()
        const normalizedOriginal = originalFileName.toLowerCase()
        return !siteStore.posts.some((post: IPost) => {
            const existing = post.fileName.toLowerCase()
            return existing === normalizedTarget && existing !== normalizedOriginal
        })
    }

    // ── formatForm → facade.PostForm ──────────────────────

    const formatForm = (published?: boolean): facade.PostForm | undefined => {
        buildFileName()

        const valid = checkArticleUrlValid()
        if (!valid) {
            toast.error(t('article.urlRepeatTip'))
            return
        }

        if (form.fileName.includes('/')) {
            toast.error(t('article.includeSlashTip'))
            return
        }

        // 不回写响应式 form.deleteFileName，避免额外触发深度 watch 导致保存后再次标脏
        const deleteFileName =
            originalFileName &&
            form.fileName !== originalFileName
                ? originalFileName
                : ''

        console.log('Format form data', JSON.parse(JSON.stringify(form)))
        const rawForm = toRaw(form)

        const formData = {
            id: rawForm.id || generateId(),
            title: rawForm.title,
            description: rawForm.description.trim(),
            fileName: rawForm.fileName,
            tags: [...rawForm.tags],
            categories:
                rawForm.category && rawForm.category !== '_none_'
                    ? [rawForm.category]
                    : [],
            // 将已选分类的 UUID 传入后端
            categoryIds:
                rawForm.categoryId && rawForm.categoryId !== '_none_'
                    ? [rawForm.categoryId]
                    : [],
            createdAt: rawForm.createdAt.format('YYYY-MM-DD HH:mm:ss'),
            content: rawForm.content,
            published:
                typeof published === 'boolean' ? published : rawForm.published,
            hideInList: rawForm.hideInList,
            isTop: rawForm.isTop,
            featureImage: rawForm.featureImage.path
                ? {
                    path: rawForm.featureImage.path || '',
                    name: rawForm.featureImage.name || '',
                    type: rawForm.featureImage.type || '',
                }
                : { path: '', name: '', type: '' },
            featureImagePath:
                !rawForm.featureImage.path && rawForm.featureImagePath
                    ? rawForm.featureImagePath || ''
                    : '',
            deleteFileName,
            tagIds: [],
        }

        return new facade.PostForm(formData)
    }

    // ── 保存状态更新 ──────────────────────────────────────

    const updateArticleSavedStatus = (
        options: { savedFileName?: string; markClean?: boolean } = {},
    ) => {
        const { savedFileName, markClean = true } = options
        if (savedFileName) {
            originalFileName = savedFileName
        } else if (form.fileName) {
            originalFileName = form.fileName
        }
        articleStatusTip.value = markClean ? `${t('common.saved')} ${dayjs().format('HH:mm:ss')}` : ''
        if (markClean) {
            changedAfterLastSave.value = false
        }
    }

    watch(changedAfterLastSave, (dirty) => {
        if (dirty) articleStatusTip.value = ''
    }, { flush: 'sync' })

    // 监听 posts 变化，防止进入编辑器时数据还没从后端推送过来（Wails 异步推送）
    watch(() => siteStore.posts, () => {
        const fileName = articleFileName()
        // 仅在"表单尚未成功初始化"（后端数据还没到）时重建，避免覆盖用户正在编辑的内容。
        if (fileName && !formInitialized) {
            buildCurrentForm()
        }
    }, { deep: true })

    // 监听文件名参数变化（虽然主组件通常会销毁重挂，但保留此 watch 以防万一）
    watch(articleFileName, (newFileName) => {
        if (newFileName) {
            console.log('[useArticleForm] Filename changed to:', newFileName)
            buildCurrentForm()
        }
    })

    return {
        // 表单数据
        form,
        tagInput,
        changedAfterLastSave,
        articleStatusTip,
        previewTimestamp,
        // 计算属性
        canSubmit,
        articleStats,
        availableTags,
        availableCategories,
        // 日期
        dateValue,
        dateTimeValue,
        // Feature Image
        featureDisplayValue,
        featureImagePreviewSrc,
        selectFeatureImage,
        clearFeatureImage,
        // Tag 操作
        addTag,
        removeTag,
        selectTag,
        // 表单操作
        buildCurrentForm,
        handleTitleChange,
        handleFileNameChange,
        formatForm,
        updateArticleSavedStatus,
    }
}
