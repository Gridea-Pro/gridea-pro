import { watch, type Ref, type ComputedRef, type WatchStopHandle } from 'vue'
import { useI18n } from 'vue-i18n'
import { useSiteStore } from '@/stores/site'
import { toast } from '@/helpers/toast'
import ga from '@/helpers/analytics'
import { createSaveQueue, type SaveMode } from './saveQueue'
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

    let version = 0
    let syncingPublication = false
    let stopFormWatch: WatchStopHandle | undefined
    const site = siteStore.appDir
    const queue = createSaveQueue(
        async (data: facade.PostForm) => {
            if (site !== siteStore.appDir) throw new Error('Site changed')
            return SavePostFromFrontend(data)
        },
        (data, result, mode, savedVersion, last) => {
            if (site !== siteStore.appDir) return
            if (result?.posts) siteStore.posts = result.posts as IPost[]
            if (result?.tags) siteStore.tags = result.tags as ITag[]

            const clean = last && version === savedVersion
            syncingPublication = true
            form.published = data.published
            syncingPublication = false
            updateArticleSavedStatus({ savedFileName: data.fileName, markClean: clean })
            if (!last) return
            if (mode === 'save' || !clean) onFetchData()
            if (!clean) return
            if (mode === 'save') {
                toast.success(t('article.saveSuccess'))
                return
            }
            toast.success(t(mode === 'draft' ? 'article.draftSuccess' : 'article.published'))
            articleSettingsVisible.value = false
            onClose()
        },
        (error) => {
            console.error(error)
            changedAfterLastSave.value = true
            toast.error(t('article.saveFailed'))
        },
    )

    const save = (mode: SaveMode) => {
        if (!canSubmit.value) {
            toast.error(t('article.saveBlocked'))
            return
        }
        const data = formatForm(mode === 'save' ? undefined : mode === 'publish')
        if (data) return queue.enqueue(data, mode, version)
    }

    const normalSavePost = () => save('save')
    const saveDraft = () => save('draft')
    const handleConfirmPublish = () => save('publish')
    const publishPost = () => handleArticleSettingClick()

    // ── 设置面板 ──────────────────────────────────────────

    const handleArticleSettingClick = () => {
        console.log('Post settings clicked')
        articleSettingsVisible.value = true
        ga('Post', 'Post - click-post-setting', '')
    }

    const setupEvents = () => {
        stopFormWatch?.()
        stopFormWatch = watch(form, () => {
            if (syncingPublication) return
            version++
            changedAfterLastSave.value = true
        }, { deep: true, flush: 'sync' })
    }

    const cleanupEvents = () => {
        stopFormWatch?.()
        queue.stop()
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
