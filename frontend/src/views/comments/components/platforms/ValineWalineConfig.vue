<template>
  <!-- Waline 客户端只需要 serverURLs，管理接口用 masterKey；appId / appKey 是 Valine 的配置 -->
  <template v-if="!isWaline">
    <div>
      <Label class="mb-2 block">{{ t('settings.comment.appId') }} <span class="text-destructive">*</span></Label>
      <Input v-model="config.appId" />
    </div>
    <div class="mt-4">
      <Label class="mb-2 block">{{ t('settings.comment.appKey') }} <span class="text-destructive">*</span></Label>
      <Input v-model="config.appKey" type="password" />
    </div>
  </template>
  <div :class="{ 'mt-4': !isWaline }">
    <Label class="mb-2 block">
      {{ t('settings.comment.masterKey') }} <span v-if="isWaline" class="text-destructive">*</span>
    </Label>
    <Input v-model="config.masterKey" type="password" />
    <div class="ml-1 mt-2 text-xs text-muted-foreground/60">
      {{ t(isWaline ? 'settings.comment.walineMasterKeyTip' : 'settings.comment.masterKeyTip') }}
    </div>
  </div>

  <div class="mt-4">
    <Label class="mb-2 block">{{ t('settings.comment.serverUrls') }} <span class="text-destructive">*</span></Label>
    <Input v-model="config.serverURLs" />
  </div>
</template>

<script setup lang="ts">
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { useI18n } from 'vue-i18n'
import { computed } from 'vue'

const config = defineModel<any>('config', { required: true })
const props = defineProps<{ platform: 'Valine' | 'Waline' }>()
const isWaline = computed(() => props.platform === 'Waline')
const { t } = useI18n()
</script>
