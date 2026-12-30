<template>
    <ArticleList @new-article="() => newArticle(false)" @edit-post="editPost" />

    <ArticleEditor
v-if="editorVisible" :visible="editorVisible" :article-file-name="currentArticleFileName"
        :initial-hide-in-list="initialHideInList"
        @close="closeEditor" @fetch-data="reloadSite" />
</template>

<script lang="ts" setup>
import { ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { EventsEmit } from '@/wailsjs/runtime'
import ArticleList from './list/index.vue'
import ArticleEditor from './editor/index.vue'
import type { IPost } from '@/interfaces/post'

const route = useRoute()
const router = useRouter()

const editorVisible = ref(false)
const currentArticleFileName = ref('')
const initialHideInList = ref(false)

const newArticle = (hideInList = false) => {
    currentArticleFileName.value = ''
    initialHideInList.value = hideInList
    editorVisible.value = true
}

const editPost = (post: IPost) => {
    currentArticleFileName.value = post.fileName
    initialHideInList.value = false
    editorVisible.value = true
}

const closeEditor = () => {
    editorVisible.value = false
    currentArticleFileName.value = ''
    initialHideInList.value = false
}

const reloadSite = () => {
    EventsEmit('app-site-reload')
}

// 消费菜单 / 全局快捷键发出的 /articles?action=new|new-page 导航意图，
// 并在处理后清除 query，避免 keep-alive 切换或刷新时重复打开编辑器。
watch(
    () => route.query.action,
    (action) => {
        if (action !== 'new' && action !== 'new-page') return
        if (!editorVisible.value) {
            newArticle(action === 'new-page')
        }
        router.replace({ path: '/articles', query: {} })
    },
    { immediate: true },
)
</script>
