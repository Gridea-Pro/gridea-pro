/**
 * 文章保存/发布业务操作 Composable
 *
 * 职责：
 * - saveDraft: 保存草稿 (published=false)
 * - handleConfirmPublish: 确认发布 (published=true)
 * - normalSavePost: 静默保存（菜单 Ctrl+S 触发）
 * - Wails API 调用 + Store 更新
 * - Wails Events 注册/注销
 *
 * 从 ArticleUpdate.vue 精确迁移，零回归。
 */

import { ref, watch, nextTick, type Ref, type ComputedRef, type WatchStopHandle } from 'vue'
import { useI18n } from 'vue-i18n'
import { useSiteStore } from '@/stores/site'
import { toast } from '@/helpers/toast'
import ga from '@/helpers/analytics'
import { EventsOn, EventsOff } from '@/wailsjs/runtime'
import { SavePostFromFrontend } from '@/wailsjs/go/facade/PostFacade'
import { facade } from '@/wailsjs/go/models'
import type { IPost } from '@/interfaces/post'
import type { ITag } from '@/interfaces/tag'
import type { ArticleFormState } from './useArticleForm'

interface UseArticleActionsOptions {
    form: ArticleFormState
    canSubmit: ComputedRef<string | false>
    changedAfterLastSave: Ref<boolean>
    articleSettingsVisible: Ref<boolean>
    formatForm: (published?: boolean) => facade.PostForm | undefined
    updateArticleSavedStatus: (options?: { savedFileName?: string; markClean?: boolean }) => void
    onClose: () => void
    onFetchData: () => void
}

export function useArticleActions(options: UseArticleActionsOptions) {
    const {
        form,
        canSubmit,
        changedAfterLastSave,
        articleSettingsVisible,
        formatForm,
        updateArticleSavedStatus,
        onClose,
        onFetchData,
    } = options

    const { t } = useI18n()
    const siteStore = useSiteStore()

    // ── 保存草稿 ──────────────────────────────────────────

    const saveDraft = async () => {
        console.log('Save draft clicked', canSubmit.value)
        if (!canSubmit.value) return
        const formData = formatForm(false)
        console.log('Form data prepared', formData)
        if (!formData) return

        try {
            const data = await SavePostFromFrontend(formData)
            if (data && data.posts) siteStore.posts = data.posts as IPost[]
            if (data && data.tags) siteStore.tags = data.tags as ITag[]

            updateArticleSavedStatus()
            toast.success(t('article.draftSuccess'))
            onClose()
        } catch (e) {
            console.error(e)
            toast.error(t('settings.basic.saveError'))
        }

        ga('Post', 'Post - click-save-draft', '')
    }

    // ── 发布 ──────────────────────────────────────────────

    const publishPost = () => {
        handleArticleSettingClick()
    }

    const handleConfirmPublish = async () => {
        console.log('Confirm publish clicked', canSubmit.value)
        if (!canSubmit.value) return
        const formData = formatForm(true)
        console.log('Publish form data', formData)
        if (!formData) return

        try {
            const data = await SavePostFromFrontend(formData)
            if (data && data.posts) siteStore.posts = data.posts as IPost[]
            if (data && data.tags) siteStore.tags = data.tags as ITag[]

            updateArticleSavedStatus()
            toast.success(`🎉  ${t('article.published')}`)
            articleSettingsVisible.value = false
            onClose()
        } catch (e) {
            console.error(e)
            toast.error(t('settings.basic.saveError'))
        }
    }

    // ── 静默保存 (Ctrl+S / 菜单) ──────────────────────────

    let isSaving = false
    const formVersion = ref(0)
    let stopFormWatch: WatchStopHandle | null = null

    const normalSavePost = async () => {
        if (isSaving) return
        // canSubmit 为 false 时（如标题或正文为空）Cmd/Ctrl+S 之前完全静默，用户以为存了。给一条可见提示。
        if (!canSubmit.value) {
            toast.error(t('article.saveBlocked'))
            return
        }
        const formData = formatForm()
        if (!formData) return

        isSaving = true
        try {
            // 等待 formatForm 中首次生成 fileName 等响应式修改冲刷 watcher 后再记录版本号，
            // 若保存请求在途期间用户继续编辑，保留脏标记避免漏存后续输入。
            await nextTick()
            const savedVersion = formVersion.value

            const data = await SavePostFromFrontend(formData)
            if (data && data.posts) siteStore.posts = data.posts as IPost[]
            if (data && data.tags) siteStore.tags = data.tags as ITag[]

            updateArticleSavedStatus({
                savedFileName: formData.fileName,
                markClean: formVersion.value === savedVersion,
            })
            toast.success(t('article.saveSuccess'))
            onFetchData()
        } catch (e) {
            // 保存失败前只有 console.error，用户以为存了就切站/关窗，改动丢失。改为可见报错。
            console.error(e)
            toast.error(t('article.saveFailed'))
        } finally {
            isSaving = false
        }
    }

    // ── 设置面板 ──────────────────────────────────────────

    const handleArticleSettingClick = () => {
        console.log('Post settings clicked')
        articleSettingsVisible.value = true
        ga('Post', 'Post - click-post-setting', '')
    }

    // ── Wails Events 生命周期 ──────────────────────────────

    const setupEvents = () => {
        EventsOff('editor:save')
        EventsOff('app-post-created')
        EventsOff('image-uploaded')

        EventsOn('editor:save', () => {
            normalSavePost()
        })

        // 监听表单变更
        stopFormWatch?.()
        stopFormWatch = watch(
            () => form,
            () => {
                formVersion.value += 1
                changedAfterLastSave.value = true
            },
            { deep: true },
        )
    }

    const cleanupEvents = () => {
        stopFormWatch?.()
        stopFormWatch = null
        EventsOff('editor:save')
        EventsOff('app-post-created')
        EventsOff('image-uploaded')
    }

    return {
        saveDraft,
        publishPost,
        handleConfirmPublish,
        normalSavePost,
        handleArticleSettingClick,
        setupEvents,
        cleanupEvents,
    }
}
