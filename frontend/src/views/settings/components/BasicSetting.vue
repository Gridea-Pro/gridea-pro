<template>
  <div class="pb-20 pt-4 px-4 w-full">
    <div class="space-y-10">

      <!-- ── 已启用的平台 ──────────────────────────────────────── -->
      <div class="space-y-4">
        <div class="flex items-center justify-between gap-3">
          <h2 class="text-sm text-primary font-medium border-l-[3px] border-primary pl-3 flex items-center h-4">
            {{ t('settings.network.currentPlatform') }}
          </h2>
          <Button variant="outline" size="sm"
            class="h-7 text-xs rounded-full px-3.5 border border-primary/20 text-primary/80 hover:bg-primary/5 hover:text-primary cursor-pointer flex-shrink-0"
            @click="handleExport">
            <ArrowDownTrayIcon class="size-3.5 mr-1.5" />
            {{ t('settings.network.export') }}
          </Button>
        </div>
        <p class="text-xs text-muted-foreground pl-3 -mt-2">
          {{ t('settings.network.multiPlatformHint') }}
        </p>
        <div v-if="enabledPlatformsList.length > 0" class="space-y-3">
          <div v-for="p in enabledPlatformsList" :key="p.id"
            class="border border-primary/20 rounded-xl overflow-hidden">
            <div class="flex items-center gap-5 px-6 py-5">
              <div class="size-11 rounded-lg flex items-center justify-center text-white flex-shrink-0 shadow-sm"
                :style="{ background: p.color }">
                <component :is="p.icon" class="size-5.5" />
              </div>
              <div class="flex-1 min-w-0">
                <div class="flex items-center gap-2.5">
                  <span class="text-base font-bold text-foreground">{{ p.name }}</span>
                  <span v-if="statuses[p.id]?.connected && statuses[p.id]?.connectedVia === 'oauth'"
                    class="inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-full bg-success/10 text-success text-[11px] font-medium">
                    <span class="size-1.5 rounded-full bg-success inline-block"></span>
                    {{ t('settings.network.connected') }}
                  </span>
                  <span v-else-if="statuses[p.id]?.connected && statuses[p.id]?.connectedVia === 'manual'"
                    class="inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-full bg-warning/10 text-warning text-[11px] font-medium">
                    <span class="size-1.5 rounded-full bg-warning inline-block"></span>
                    {{ t('settings.network.configured') }}
                  </span>
                  <span v-else
                    class="inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-full bg-muted text-muted-foreground text-[11px] font-medium">
                    <span class="size-1.5 rounded-full bg-muted-foreground/40 inline-block"></span>
                    {{ t('settings.network.notConnected') }}
                  </span>
                </div>
                <div class="text-xs text-muted-foreground mt-0.5">{{ p.description }}</div>
              </div>
              <div class="flex items-center gap-2 flex-shrink-0">
                <template v-if="statuses[p.id]?.connected && statuses[p.id]?.connectedVia === 'oauth'">
                  <Button variant="outline" size="sm"
                    class="h-8 text-xs rounded-full px-4 text-primary hover:bg-primary/10 hover:text-primary border-primary/20"
                    @click="openDrawer(p.id)">
                    <Cog6ToothIcon class="size-3.5 mr-1.5" />
                    {{ t('settings.network.editConfig') }}
                  </Button>
                  <Button variant="ghost" size="sm"
                    class="h-8 text-xs rounded-full px-3 text-destructive hover:text-destructive hover:bg-destructive/10"
                    @click="handleRevoke(p.id)">
                    {{ t('settings.network.disconnect') }}
                  </Button>
                </template>
                <template v-else-if="statuses[p.id]?.connected && statuses[p.id]?.connectedVia === 'manual'">
                  <template v-if="p.hasOAuth">
                    <Button v-if="!oauthLoading[p.id]" variant="default" size="sm"
                      class="h-8 text-xs rounded-full px-4 bg-primary text-background hover:bg-primary/90"
                      @click="handleOAuth(p.id)">
                      <KeyIcon class="size-3.5 mr-1.5" />
                      {{ t('settings.network.connectViaOAuth') }}
                    </Button>
                    <Button v-else variant="default" size="sm"
                      class="h-8 text-xs rounded-full px-4 bg-primary/80 text-background hover:bg-destructive"
                      @click="handleCancelOAuth(p.id)">
                      <ArrowPathIcon class="size-3.5 animate-spin mr-1.5" />
                      {{ t('settings.network.waitingAuth') }}
                    </Button>
                  </template>
                  <Button variant="outline" size="sm"
                    class="h-8 text-xs rounded-full px-4 text-primary hover:bg-primary/10 hover:text-primary border-primary/20"
                    @click="openDrawer(p.id)">
                    <Cog6ToothIcon class="size-3.5 mr-1.5" />
                    {{ t('settings.network.editConfig') }}
                  </Button>
                </template>
                <template v-else>
                  <template v-if="p.hasOAuth">
                    <Button v-if="!oauthLoading[p.id]" variant="default" size="sm"
                      class="h-8 text-xs rounded-full px-4 bg-primary text-background hover:bg-primary/90"
                      @click="handleOAuth(p.id)">
                      <KeyIcon class="size-3.5 mr-1.5" />
                      {{ t('settings.network.connectViaOAuth') }}
                    </Button>
                    <Button v-else variant="default" size="sm"
                      class="h-8 text-xs rounded-full px-4 bg-primary/80 text-background hover:bg-destructive"
                      @click="handleCancelOAuth(p.id)">
                      <ArrowPathIcon class="size-3.5 animate-spin mr-1.5" />
                      {{ t('settings.network.waitingAuth') }}
                    </Button>
                  </template>
                  <Button variant="outline" size="sm"
                    class="h-8 text-xs rounded-full px-4 text-primary hover:bg-primary/10 hover:text-primary border-primary/20"
                    @click="openDrawer(p.id)">
                    <Cog6ToothIcon class="size-3.5 mr-1.5" />
                    {{ t('settings.network.connectManual') }}
                  </Button>
                </template>
                <label class="flex items-center gap-1.5 cursor-pointer select-none pl-2 border-l border-border/40"
                  @click.stop="togglePlatform(p.id)">
                  <span class="text-[11px] font-medium text-primary">{{ t('settings.network.enabled') }}</span>
                  <Switch :checked="true" size="sm" />
                </label>
              </div>
            </div>
            <div v-if="statuses[p.id]?.connected" class="px-6 pb-5 -mt-1">
              <div class="flex flex-wrap items-center gap-x-5 gap-y-2 px-4 py-3 bg-muted/40 rounded-lg">
                <a v-if="statuses[p.id]?.username" class="flex items-center gap-2 text-xs cursor-pointer"
                  @click="openUserProfile(p.id, statuses[p.id].username)">
                  <img v-if="statuses[p.id]?.avatarUrl" :src="statuses[p.id].avatarUrl"
                    class="size-5 rounded-full flex-shrink-0" alt="" />
                  <span class="font-semibold text-foreground hover:text-primary transition-colors">{{ statuses[p.id].username }}</span>
                </a>
                <span v-if="statuses[p.id]?.username && getCardItems(p.id).length > 0" class="text-muted-foreground/30">·</span>
                <div v-for="item in getCardItems(p.id)" :key="item.value"
                  class="flex items-center gap-1.5 text-xs"
                  :class="item.url ? 'text-primary/70 hover:text-primary cursor-pointer' : 'text-muted-foreground'"
                  @click="item.url ? BrowserOpenURL(item.url) : undefined">
                  <component :is="item.icon" class="size-3.5 flex-shrink-0 opacity-50" />
                  <span class="truncate max-w-[200px]">{{ item.value }}</span>
                </div>
              </div>
            </div>
          </div>
        </div>
        <div v-else class="text-sm text-muted-foreground px-3 py-6 text-center bg-muted/20 rounded-lg">
          {{ t('settings.network.noEnabledPlatforms') }}
        </div>
      </div>

      <!-- ── 其他平台（未启用）────────────────────────────────── -->
      <div v-if="disabledPlatformsList.length > 0" class="space-y-4">
        <h2 class="text-sm text-primary font-medium border-l-[3px] border-primary pl-3 flex items-center h-4">
          {{ t('settings.network.otherPlatforms') }}
        </h2>
        <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4">
          <div v-for="p in disabledPlatformsList" :key="p.id"
            class="group flex flex-col p-4 rounded-xl relative transition-all duration-200 bg-muted/10 border border-primary/20 hover:bg-primary/5 hover:border-primary/40 hover:shadow-xs hover:-translate-y-0.5">

            <div class="flex items-start gap-3 mb-2">
              <div class="size-9 rounded-lg flex items-center justify-center text-white flex-shrink-0 shadow-sm"
                :style="{ background: p.color }">
                <component :is="p.icon" class="size-4.5" />
              </div>
              <div class="flex-1 min-w-0 pt-0.5">
                <div class="flex items-center gap-2">
                  <span class="text-sm font-semibold text-foreground leading-tight">{{ p.name }}</span>
                  <span v-if="statuses[p.id]?.connected && statuses[p.id]?.connectedVia === 'oauth'"
                    class="inline-flex items-center gap-1 px-1.5 py-0.5 rounded-full bg-success/10 text-success text-[10px] font-medium">
                    <span class="size-1.5 rounded-full bg-success inline-block"></span>
                    {{ t('settings.network.connected') }}
                  </span>
                  <span v-else-if="statuses[p.id]?.connected && statuses[p.id]?.connectedVia === 'manual'"
                    class="inline-flex items-center gap-1 px-1.5 py-0.5 rounded-full bg-warning/10 text-warning text-[10px] font-medium">
                    <span class="size-1.5 rounded-full bg-warning inline-block"></span>
                    {{ t('settings.network.configured') }}
                  </span>
                  <span v-else
                    class="inline-flex items-center gap-1 px-1.5 py-0.5 rounded-full bg-muted text-muted-foreground text-[10px] font-medium">
                    <span class="size-1.5 rounded-full bg-muted-foreground/40 inline-block"></span>
                    {{ t('settings.network.notConnected') }}
                  </span>
                </div>
                <div class="text-xs text-muted-foreground mt-0.5 line-clamp-1">{{ p.description }}</div>
              </div>
            </div>

            <!-- 已连接：用户信息摘要 -->
            <div v-if="statuses[p.id]?.connected && statuses[p.id]?.username" class="mt-1 mb-3">
              <div
                class="flex flex-wrap items-center gap-x-3 gap-y-1.5 px-3 py-2 bg-muted/40 rounded-lg text-[11px] text-muted-foreground">
                <div class="flex items-center gap-1.5">
                  <img v-if="statuses[p.id]?.avatarUrl" :src="statuses[p.id].avatarUrl"
                    class="size-4 rounded-full flex-shrink-0" alt="" />
                  <span class="font-medium text-foreground/70">{{ statuses[p.id].username }}</span>
                </div>
                <template v-for="item in getCardItems(p.id, false)" :key="item.value">
                  <div class="flex items-center gap-1">
                    <component :is="item.icon" class="size-3 opacity-50" />
                    <span>{{ item.value }}</span>
                  </div>
                </template>
              </div>
            </div>

            <div class="flex items-center justify-between mt-auto pt-2.5 border-t border-border/50">
              <div class="flex items-center gap-2">
                <button
                  class="p-1.5 text-muted-foreground hover:text-primary hover:bg-primary/10 rounded-md transition-colors cursor-pointer"
                  :title="t('settings.network.configure')" @click.stop="openDrawer(p.id)">
                  <Cog6ToothIcon class="size-3.5" />
                </button>

                <template v-if="p.hasOAuth && !statuses[p.id]?.connected">
                  <Button v-if="!oauthLoading[p.id]" variant="ghost" size="sm"
                    class="h-7 text-[10px] rounded-full px-2.5 text-primary hover:bg-primary/10"
                    @click.stop="handleOAuth(p.id)">
                    <KeyIcon class="size-3 mr-1" />
                    {{ t('settings.network.connectViaOAuth') }}
                  </Button>
                  <Button v-else variant="ghost" size="sm"
                    class="h-7 text-[10px] rounded-full px-2.5 text-muted-foreground"
                    @click.stop="handleCancelOAuth(p.id)">
                    <ArrowPathIcon class="size-3 animate-spin mr-1" />
                    {{ t('settings.network.waitingAuth') }}
                  </Button>
                </template>
              </div>
              <label class="flex items-center gap-1.5 cursor-pointer select-none"
                @click.stop="togglePlatform(p.id)">
                <span class="text-[10px] font-medium text-muted-foreground">{{ t('settings.network.disabled') }}</span>
                <Switch :checked="false" size="sm" />
              </label>
            </div>
          </div>
        </div>
      </div>

    </div>

    <!-- ── 断开连接确认弹窗 ──────────────────────────────────── -->
    <DeleteConfirmDialog v-model:open="revokeDialogOpen" :title="t('settings.network.disconnect')"
      :content="t('settings.network.revokeConfirm')" :confirm-text="t('settings.network.disconnect')"
      @confirm="confirmRevoke" />

    <!-- ── 编辑配置抽屉 ───────────────────────────────────────── -->
    <Sheet :open="drawerOpen" @update:open="drawerOpen = $event">
      <SheetContent side="right" class="w-[400px] sm:max-w-md p-0 gap-0 flex flex-col">
        <!-- 抽屉头部 -->
        <SheetHeader class="px-6 py-6 border-b">
          <SheetTitle class="flex items-center gap-3">
            <div class="size-7 rounded-md flex items-center justify-center text-white text-xs"
              :style="{ background: currentPlatform?.color }">
              <component v-if="currentPlatform?.icon" :is="currentPlatform.icon" class="size-3.5" />
            </div>
            <div>
              <div class="text-sm font-semibold">{{ currentPlatform?.name }}</div>
              <div class="text-xs text-muted-foreground font-normal">{{ t('settings.network.editConfig') }}</div>
            </div>
          </SheetTitle>
        </SheetHeader>

        <!-- 抽屉内容 -->
        <div class="flex-1 overflow-y-auto px-6 py-6 space-y-4">

          <!-- 已连接用户信息 -->
          <div v-if="statuses[drawerPlatform]?.connected && statuses[drawerPlatform]?.username"
            class="flex items-center gap-3 px-4 py-3 bg-success/5 border border-success/15 rounded-lg">
            <img v-if="statuses[drawerPlatform]?.avatarUrl" :src="statuses[drawerPlatform].avatarUrl"
              class="size-9 rounded-full flex-shrink-0" alt="" />
            <div
              class="size-9 rounded-full bg-success/10 flex items-center justify-center flex-shrink-0 text-success"
              v-else>
              <UserIcon class="size-4.5" />
            </div>
            <div class="flex-1 min-w-0">
              <div class="text-sm font-semibold text-foreground">{{ statuses[drawerPlatform].username }}</div>
              <div class="text-[11px] text-success">
                {{ statuses[drawerPlatform].connectedVia === 'oauth' ? 'OAuth · ' + t('settings.network.connected') :
                  t('settings.network.configured') }}
              </div>
            </div>
          </div>

          <!-- SFTP 提示 -->
          <div v-if="drawerPlatform === 'sftp'"
            class="flex items-start gap-2 text-xs text-muted-foreground bg-muted/50 rounded-lg px-3 py-2.5">
            <InformationCircleIcon class="size-4 flex-shrink-0 mt-0.5" />
            {{ t('settings.network.sftpNote') }}
          </div>

          <!-- ─ GitHub / Coding ─ -->
          <template v-if="['github', 'coding'].includes(drawerPlatform)">
            <FormField :label="t('settings.network.username')">
              <Input v-model="drawerForm.username" />
            </FormField>
            <FormField :label="t('settings.network.email')">
              <Input v-model="drawerForm.email" type="email" />
            </FormField>
            <FormField v-if="drawerPlatform === 'coding'" :label="t('settings.network.tokenUsername')">
              <Input v-model="drawerForm.tokenUsername" />
            </FormField>
            <FormField :label="t('settings.network.token')">
              <div class="relative">
                <Input v-model="drawerForm.token" :type="tokenVisible ? 'text' : 'password'" class="pr-9"
                  :placeholder="hasExistingCredential(drawerPlatform, 'token') ? t('settings.network.tokenPlaceholder') : ''" />
                <button type="button" tabindex="-1" @click="tokenVisible = !tokenVisible"
                  class="absolute right-2.5 top-1/2 -translate-y-1/2 text-muted-foreground/60 hover:text-muted-foreground transition-colors">
                  <EyeIcon v-if="tokenVisible" class="size-4" />
                  <EyeSlashIcon v-else class="size-4" />
                </button>
              </div>
            </FormField>
            <FormField :label="t('settings.network.repository')">
              <div class="relative">
                <CodeBracketIcon class="absolute left-3 top-1/2 -translate-y-1/2 size-3.5 text-muted-foreground/60" />
                <Input v-model="drawerForm.repository" class="pl-8" placeholder="repo-name" />
              </div>
            </FormField>
            <FormField :label="t('settings.network.branch')">
              <div class="relative">
                <BranchIcon class="absolute left-3 top-1/2 -translate-y-1/2 size-3.5 text-muted-foreground/60" />
                <Input v-model="drawerForm.branch" class="pl-8"
                  placeholder="main" />
              </div>
            </FormField>
            <FormField :label="t('settings.network.domain')">
              <div class="relative">
                <span class="absolute left-3 top-1/2 -translate-y-1/2 text-muted-foreground/50 text-sm">https://</span>
                <Input v-model="drawerForm.domain" class="pl-16"
                  :placeholder="drawerPlatform === 'github' ? 'username.github.io' : ''" />
              </div>
            </FormField>
            <FormField label="CNAME">
              <Input v-model="drawerForm.cname" placeholder="mydomain.com" />
            </FormField>
          </template>

          <!-- ─ Netlify ─ -->
          <template v-if="drawerPlatform === 'netlify'">
            <FormField :label="t('settings.network.domain')">
              <div class="relative">
                <span class="absolute left-3 top-2 text-muted-foreground/50 text-sm">https://</span>
                <Input v-model="drawerForm.domain" class="pl-16" placeholder="mydomain.com" />
              </div>
            </FormField>
            <FormField :label="t('settings.network.siteId')">
              <Input v-model="drawerForm.netlifySiteId" />
            </FormField>
            <FormField :label="t('settings.network.accessToken')">
              <div class="relative">
                <Input v-model="drawerForm.netlifyAccessToken" :type="tokenVisible ? 'text' : 'password'" class="pr-9"
                  :placeholder="hasExistingCredential('netlify', 'netlifyAccessToken') ? t('settings.network.tokenPlaceholder') : ''" />
                <button type="button" tabindex="-1" @click="tokenVisible = !tokenVisible"
                  class="absolute right-2.5 top-1/2 -translate-y-1/2 text-muted-foreground/60 hover:text-muted-foreground transition-colors">
                  <EyeIcon v-if="tokenVisible" class="size-4" />
                  <EyeSlashIcon v-else class="size-4" />
                </button>
              </div>
              <template #hint>
                <a href="https://gridea.pro/netlify" target="_blank" class="text-primary/70 hover:text-primary text-xs">
                  {{ t('settings.network.netlifyGuide') }}
                </a>
              </template>
            </FormField>
          </template>

          <!-- ─ Vercel ─ -->
          <template v-if="drawerPlatform === 'vercel'">
            <FormField :label="t('settings.network.domain')">
              <div class="relative">
                <span class="absolute left-3 top-2 text-muted-foreground/50 text-sm">https://</span>
                <Input v-model="drawerForm.domain" class="pl-16" placeholder="mydomain.com" />
              </div>
            </FormField>
            <FormField :label="t('settings.network.projectName')">
              <Input v-model="drawerForm.repository" placeholder="my-vercel-project" />
              <template #hint>{{ t('settings.network.vercelProjectDesc') }}</template>
            </FormField>
            <FormField :label="t('settings.network.accessToken')">
              <div class="relative">
                <Input v-model="drawerForm.token" :type="tokenVisible ? 'text' : 'password'" class="pr-9"
                  :placeholder="hasExistingCredential('vercel', 'token') ? t('settings.network.tokenPlaceholder') : ''" />
                <button type="button" tabindex="-1" @click="tokenVisible = !tokenVisible"
                  class="absolute right-2.5 top-1/2 -translate-y-1/2 text-muted-foreground/60 hover:text-muted-foreground transition-colors">
                  <EyeIcon v-if="tokenVisible" class="size-4" />
                  <EyeSlashIcon v-else class="size-4" />
                </button>
              </div>
              <template #hint>{{ t('settings.network.vercelTokenDesc') }}</template>
            </FormField>
            <FormField :label="t('settings.network.customDomain')">
              <Input v-model="drawerForm.cname" placeholder="mydomain.com" />
              <template #hint>{{ t('settings.network.vercelDomainTip') }}</template>
            </FormField>
          </template>

          <!-- ─ Cloudflare ─ -->
          <template v-if="drawerPlatform === 'cloudflare'">
            <FormField :label="t('settings.network.domain')">
              <div class="relative">
                <span class="absolute left-3 top-2 text-muted-foreground/50 text-sm">https://</span>
                <Input v-model="drawerForm.domain" class="pl-16" placeholder="my-blog.example.workers.dev" />
              </div>
              <template #hint>{{ t('settings.network.siteUrlAutoHint') }}</template>
            </FormField>
            <FormField :label="t('settings.network.projectName')">
              <Input v-model="drawerForm.repository" placeholder="my-blog" />
              <template #hint>{{ t('settings.network.projectNameHint') }}</template>
            </FormField>
            <FormField :label="t('settings.network.apiToken')">
              <div class="relative">
                <Input v-model="drawerForm.token" :type="tokenVisible ? 'text' : 'password'" class="pr-9"
                  :placeholder="hasExistingCredential('cloudflare', 'token') ? t('settings.network.tokenPlaceholder') : ''" />
                <button type="button" tabindex="-1" @click="tokenVisible = !tokenVisible"
                  class="absolute right-2.5 top-1/2 -translate-y-1/2 text-muted-foreground/60 hover:text-muted-foreground transition-colors">
                  <EyeIcon v-if="tokenVisible" class="size-4" />
                  <EyeSlashIcon v-else class="size-4" />
                </button>
              </div>
              <template #hint>
                {{ t('settings.network.cloudflareTokenHint') }}
                <a class="text-primary/70 hover:text-primary cursor-pointer" @click="BrowserOpenURL('https://dash.cloudflare.com/profile/api-tokens')">{{ t('settings.network.openConsole') }}</a>
              </template>
            </FormField>
            <FormField :label="t('settings.network.accountId')">
              <Input v-model="drawerForm.accountId" />
              <template #hint>{{ t('settings.network.cloudflareAccountIdHint') }}</template>
            </FormField>
            <FormField :label="t('settings.network.customDomain')">
              <Input v-model="drawerForm.cname" placeholder="blog.example.com" />
              <template #hint>{{ t('settings.network.cloudflareDomainHint') }}</template>
            </FormField>
          </template>

          <!-- ─ 阿里云 ESA ─ -->
          <template v-if="drawerPlatform === 'esa'">
            <FormField :label="t('settings.network.domain')">
              <div class="relative">
                <span class="absolute left-3 top-2 text-muted-foreground/50 text-sm">https://</span>
                <Input v-model="drawerForm.domain" class="pl-16" />
              </div>
              <template #hint>{{ t('settings.network.esaSiteUrlHint') }}</template>
            </FormField>
            <FormField :label="t('settings.network.projectName')">
              <Input v-model="drawerForm.repository" placeholder="my-blog" />
              <template #hint>{{ t('settings.network.projectNameHint') }}</template>
            </FormField>
            <FormField label="AccessKey ID">
              <Input v-model="drawerForm.accessKeyId" />
            </FormField>
            <FormField label="AccessKey Secret">
              <div class="relative">
                <Input v-model="drawerForm.accessKeySecret" :type="tokenVisible ? 'text' : 'password'" class="pr-9"
                  :placeholder="hasExistingCredential('esa', 'accessKeySecret') ? t('settings.network.tokenPlaceholder') : ''" />
                <button type="button" tabindex="-1" @click="tokenVisible = !tokenVisible"
                  class="absolute right-2.5 top-1/2 -translate-y-1/2 text-muted-foreground/60 hover:text-muted-foreground transition-colors">
                  <EyeIcon v-if="tokenVisible" class="size-4" />
                  <EyeSlashIcon v-else class="size-4" />
                </button>
              </div>
              <template #hint>
                {{ t('settings.network.esaAccessKeyHint') }}
                <a class="text-primary/70 hover:text-primary cursor-pointer" @click="BrowserOpenURL(esaGuideURL)">{{ t('settings.network.viewSetupGuide') }}</a>
              </template>
            </FormField>
            <FormField :label="t('settings.network.customDomain')">
              <Input v-model="drawerForm.cname" placeholder="blog.example.com" />
              <template #hint>{{ t('settings.network.esaDomainHint') }}</template>
            </FormField>
          </template>

          <!-- ─ 腾讯云 EdgeOne ─ -->
          <template v-if="drawerPlatform === 'edgeone'">
            <FormField :label="t('settings.network.domain')">
              <div class="relative">
                <span class="absolute left-3 top-2 text-muted-foreground/50 text-sm">https://</span>
                <Input v-model="drawerForm.domain" class="pl-16" />
              </div>
              <template #hint>{{ t('settings.network.edgeoneDomainHint') }}</template>
            </FormField>
            <FormField :label="t('settings.network.projectName')">
              <Input v-model="drawerForm.repository" placeholder="my-blog" />
              <template #hint>{{ t('settings.network.projectNameHint') }}</template>
            </FormField>
            <FormField :label="t('settings.network.apiToken')">
              <div class="relative">
                <Input v-model="drawerForm.token" :type="tokenVisible ? 'text' : 'password'" class="pr-9"
                  :placeholder="hasExistingCredential('edgeone', 'token') ? t('settings.network.tokenPlaceholder') : ''" />
                <button type="button" tabindex="-1" @click="tokenVisible = !tokenVisible"
                  class="absolute right-2.5 top-1/2 -translate-y-1/2 text-muted-foreground/60 hover:text-muted-foreground transition-colors">
                  <EyeIcon v-if="tokenVisible" class="size-4" />
                  <EyeSlashIcon v-else class="size-4" />
                </button>
              </div>
              <template #hint>
                {{ t('settings.network.edgeoneTokenHint') }}
                <a class="text-primary/70 hover:text-primary cursor-pointer" @click="BrowserOpenURL(edgeoneConsoleURL)">{{ t('settings.network.openConsole') }}</a>
              </template>
            </FormField>
            <FormField :label="t('settings.network.accelerationArea')">
              <Select :model-value="drawerForm.area || 'overseas'" @update:model-value="drawerForm.area = $event">
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="overseas">{{ t('settings.network.areaOverseas') }}</SelectItem>
                  <SelectItem value="global">{{ t('settings.network.areaGlobal') }}</SelectItem>
                  <SelectItem value="mainland">{{ t('settings.network.areaMainland') }}</SelectItem>
                </SelectContent>
              </Select>
              <template #hint>{{ t('settings.network.accelerationAreaHint') }}</template>
            </FormField>
          </template>

          <!-- ─ SFTP / FTP ─ -->
          <template v-if="drawerPlatform === 'sftp'">
            <FormField :label="t('settings.network.transferProtocol')">
              <Select :model-value="drawerForm.transferProtocol || 'sftp'" @update:model-value="handleProtocolChange">
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="sftp">SFTP</SelectItem>
                  <SelectItem value="ftp">FTP</SelectItem>
                </SelectContent>
              </Select>
            </FormField>
            <!-- FTP 加密模式：仅当选择 FTP 时可见 -->
            <FormField v-if="drawerForm.transferProtocol === 'ftp'" label="FTP 加密模式">
              <Select :model-value="drawerForm.ftpMode || 'ftps-explicit'" @update:model-value="drawerForm.ftpMode = $event">
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="ftps-explicit">FTPS（显式 TLS，推荐）</SelectItem>
                  <SelectItem value="ftps-implicit">FTPS（隐式 TLS / 990 端口）</SelectItem>
                  <SelectItem value="ftp">明文 FTP（不安全）</SelectItem>
                </SelectContent>
              </Select>
              <template v-if="drawerForm.ftpMode === 'ftp'" #hint>
                <span class="text-destructive">⚠️ 明文 FTP 会泄漏密码和站点内容，仅供内网测试</span>
              </template>
            </FormField>
            <FormField v-if="drawerForm.transferProtocol === 'ftp' && (drawerForm.ftpMode === 'ftps-explicit' || drawerForm.ftpMode === 'ftps-implicit')"
              label="允许不安全 TLS 证书">
              <Switch :checked="!!drawerForm.allowInsecureTLS" @update:checked="drawerForm.allowInsecureTLS = $event" />
              <template #hint>
                <span>仅在 NAS 自签证书等受控场景下开启；默认关闭</span>
              </template>
            </FormField>
            <FormField :label="t('settings.network.server')">
              <Input v-model="drawerForm.server" placeholder="192.168.1.100" />
            </FormField>
            <FormField :label="t('settings.network.port')">
              <Input v-model="drawerForm.port" type="number"
                :placeholder="drawerForm.transferProtocol === 'ftp' ? '21' : '22'" />
            </FormField>
            <FormField v-if="drawerForm.transferProtocol !== 'ftp'" :label="t('settings.network.connectType')">
              <Select :model-value="sftpAuthType" @update:model-value="sftpAuthType = $event">
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="password">{{ t('settings.network.password') }}</SelectItem>
                  <SelectItem value="key">SSH Key</SelectItem>
                </SelectContent>
              </Select>
            </FormField>
            <FormField :label="t('settings.network.sftpUsername')">
              <Input v-model="drawerForm.username" />
            </FormField>
            <FormField v-if="drawerForm.transferProtocol === 'ftp' || sftpAuthType === 'password'"
              :label="t('settings.network.password')">
              <Input v-model="drawerForm.password" type="password"
                :placeholder="hasExistingCredential('sftp', 'password') ? t('settings.network.tokenPlaceholder') : ''" />
            </FormField>
            <FormField v-if="drawerForm.transferProtocol !== 'ftp' && sftpAuthType === 'key'"
              :label="t('settings.network.privateKeyPath')">
              <div class="flex gap-2">
                <Input v-model="drawerForm.privateKey" class="flex-1" readonly
                  :placeholder="t('settings.network.selectKeyFile')" />
                <Button variant="outline" size="icon" @click="selectKeyFile">
                  <FolderOpenIcon class="size-4" />
                </Button>
              </div>
            </FormField>
            <FormField :label="t('settings.network.remotePath')">
              <Input v-model="drawerForm.remotePath" />
              <template #hint>{{ t('settings.network.remotePathTip') }}</template>
            </FormField>
            <FormField :label="t('settings.network.domain')">
              <div class="relative">
                <span class="absolute left-3 top-2 text-muted-foreground/50 text-sm">https://</span>
                <Input v-model="drawerForm.domain" class="pl-16" placeholder="myblog.com" />
              </div>
            </FormField>
          </template>

          <!-- ─ 代理设置（所有平台通用） ─ -->
          <div class="mt-2 pt-4 border-t border-border/50">
            <div class="text-xs font-semibold text-muted-foreground uppercase tracking-wide mb-3">
              {{ t('settings.network.proxy') }}
            </div>
            <div class="space-y-3">
              <div class="flex items-center gap-3">
                <Switch :checked="drawerForm.proxyEnabled" @update:checked="drawerForm.proxyEnabled = $event"
                  size="sm" />
                <span class="text-xs text-muted-foreground">{{ t('settings.network.proxyEnabled') }}</span>
              </div>
              <template v-if="drawerForm.proxyEnabled">
                <FormField :label="t('settings.network.proxyURL')">
                  <Input v-model="drawerForm.proxyURL" placeholder="http://127.0.0.1:7890" />
                  <template #hint>{{ t('settings.network.proxyURLDesc') }}</template>
                </FormField>
              </template>
            </div>
          </div>

        </div>

        <!-- 抽屉底部按钮 -->
        <SheetFooter class="flex-shrink-0 px-6 py-4 border-t gap-3">
          <Button variant="outline"
            class="h-8 text-xs justify-center rounded-full border border-primary/20 text-primary/80 hover:bg-primary/5 hover:text-primary cursor-pointer"
            :disabled="detectLoading" @click="testConnection">
            {{ detectLoading ? t('settings.network.checking') : t('settings.network.testConnection') }}
          </Button>
          <div class="flex-1"></div>
          <Button variant="outline"
            class="w-18 h-8 text-xs justify-center rounded-full border border-primary/20 text-primary/80 hover:bg-primary/5 hover:text-primary cursor-pointer"
            @click="closeDrawer">
            {{ t('common.cancel') }}
          </Button>
          <Button variant="default"
            class="w-18 h-8 text-xs justify-center rounded-full bg-primary text-background hover:bg-primary/90 cursor-pointer"
            :disabled="saveLoading" @click="saveDrawer">
            {{ saveLoading ? '...' : t('common.save') }}
          </Button>
        </SheetFooter>
      </SheetContent>
    </Sheet>

  </div>
</template>

<script lang="ts" setup>
import { ref, reactive, computed, onMounted, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useSiteStore } from '@/stores/site'
import { toast } from '@/helpers/toast'
import { FolderOpenIcon, Cog6ToothIcon, ArrowPathIcon, InformationCircleIcon, KeyIcon, GlobeAltIcon, CodeBracketIcon, ServerStackIcon, UserIcon, LinkIcon, EyeIcon, EyeSlashIcon, XCircleIcon, ArrowDownTrayIcon } from '@heroicons/vue/24/outline'
import DeleteConfirmDialog from '@/components/ConfirmDialog/DeleteConfirmDialog.vue'
import { Sheet, SheetContent, SheetHeader, SheetTitle, SheetFooter } from '@/components/ui/sheet'
import { Switch } from '@/components/ui/switch'
import { Input } from '@/components/ui/input'
import { Button } from '@/components/ui/button'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { EventsEmit, EventsOn, BrowserOpenURL } from '@/wailsjs/runtime'
import { ExportAsZip } from '@/wailsjs/go/app/App'
import { SaveSettingFromFrontend, RemoteDetectFromFrontend } from '@/wailsjs/go/facade/SettingFacade'
import { GetAllStatuses, StartOAuthFlow, RevokeToken, HasCredential, CancelOAuthFlow } from '@/wailsjs/go/facade/OAuthFacade'
import { OpenKeyFileDialog } from '@/wailsjs/go/app/App'
import { domain } from '@/wailsjs/go/models'

// 本地类型定义（避免依赖 wails 自动生成的 models.ts 中可能被覆盖的 service namespace）
interface PlatformStatus {
  connected: boolean
  connectedVia: string
  username: string
  avatarUrl: string
  email: string
}

const { t, locale } = useI18n()
const siteStore = useSiteStore()

// ── 平台定义 ──────────────────────────────────────────────────────────────

const GitHubIcon = { template: `<svg viewBox="0 0 24 24" fill="currentColor"><path d="M12 2C6.477 2 2 6.484 2 12.017c0 4.425 2.865 8.18 6.839 9.504.5.092.682-.217.682-.483 0-.237-.008-.868-.013-1.703-2.782.605-3.369-1.343-3.369-1.343-.454-1.158-1.11-1.466-1.11-1.466-.908-.62.069-.608.069-.608 1.003.07 1.531 1.032 1.531 1.032.892 1.53 2.341 1.088 2.91.832.092-.647.35-1.088.636-1.338-2.22-.253-4.555-1.113-4.555-4.951 0-1.093.39-1.988 1.029-2.688-.103-.253-.446-1.272.098-2.65 0 0 .84-.27 2.75 1.026A9.564 9.564 0 0112 6.844c.85.004 1.705.115 2.504.337 1.909-1.296 2.747-1.027 2.747-1.027.546 1.379.202 2.398.1 2.651.64.7 1.028 1.595 1.028 2.688 0 3.848-2.339 4.695-4.566 4.943.359.309.678.92.678 1.855 0 1.338-.012 2.419-.012 2.747 0 .268.18.58.688.482A10.019 10.019 0 0022 12.017C22 6.484 17.522 2 12 2z"/></svg>` }
const VercelIcon = { template: `<svg viewBox="0 0 512 512" fill="currentColor"><path d="M256 48L496 464H16L256 48z"/></svg>` }
const NetlifyIcon = { template: `<svg viewBox="0 0 256 256" fill="currentColor"><path d="M134.4 4.8L255.2 125.6l-50.4 12-32.8-32.8-3.2 0-14 14 26.8 26.8-16.4 4-17.6-17.6-14 14L160 172.4l-16 3.6-10.8-10.8-14 14 4.4 4.4-16.4 4L76 156.4 4.8 134.4 0 128 128 0l6.4 4.8zM90 170.4l14-14L77.6 130l-14 14L90 170.4zm28-28l14-14-26.4-26.4-14 14L118 142.4zm28-28l14-14-26.4-26.4-14 14L146 114.4z"/></svg>` }

const CodingIcon = { template: `<svg viewBox="0 0 24 24" fill="currentColor"><path d="M12 0C5.373 0 0 5.373 0 12s5.373 12 12 12 12-5.373 12-12S18.627 0 12 0zm4.5 16.5h-9a1.5 1.5 0 0 1 0-3h9a1.5 1.5 0 0 1 0 3zm0-4.5h-9a1.5 1.5 0 0 1 0-3h9a1.5 1.5 0 0 1 0 3z"/></svg>` }
const ServerIcon = { template: `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="2" y="3" width="20" height="5" rx="1"/><rect x="2" y="10" width="20" height="5" rx="1"/><rect x="2" y="17" width="20" height="5" rx="1"/><circle cx="6" cy="5.5" r=".8" fill="currentColor"/><circle cx="6" cy="12.5" r=".8" fill="currentColor"/></svg>` }
const CloudflareIcon = { template: `<svg viewBox="0 0 24 24" fill="currentColor"><path d="M16.5 17.5H5.2a3.7 3.7 0 0 1-.6-7.35A5.5 5.5 0 0 1 15.2 8.2a4.65 4.65 0 0 1 1.3 9.3z"/></svg>` }
const ESAIcon = { template: `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M8 5H5v14h3M16 5h3v14h-3M9.5 12h5"/></svg>` }
const EdgeOneIcon = { template: `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round"><path d="M12 2.8 20 7.4v9.2l-8 4.6-8-4.6V7.4z"/><path d="M12 8v8" stroke-linecap="round"/></svg>` }
const BranchIcon = { template: `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><line x1="6" y1="3" x2="6" y2="15"/><circle cx="18" cy="6" r="3"/><circle cx="6" cy="18" r="3"/><path d="M18 9a9 9 0 0 1-9 9"/></svg>` }

// hasOAuth: 该平台是否支持 OAuth（始终显示授权按钮，不依赖后端 client ID 是否配置）
const platforms = computed(() => [
  { id: 'github', name: 'GitHub Pages', color: '#24292f', icon: GitHubIcon, hasOAuth: true, profileUrl: 'https://github.com/', description: t('settings.network.githubDesc') },
  { id: 'netlify', name: 'Netlify', color: '#00c7b7', icon: NetlifyIcon, hasOAuth: true, profileUrl: '', description: t('settings.network.netlifyDesc') },
  { id: 'vercel', name: 'Vercel', color: '#000000', icon: VercelIcon, hasOAuth: true, profileUrl: 'https://vercel.com/', description: t('settings.network.vercelDesc') },
  { id: 'cloudflare', name: 'Cloudflare', color: '#f38020', icon: CloudflareIcon, hasOAuth: true, profileUrl: '', description: t('settings.network.cloudflareDesc') },
  { id: 'esa', name: 'ESA Pages', color: '#ff6a00', icon: ESAIcon, hasOAuth: false, profileUrl: '', description: t('settings.network.esaDesc') },
  { id: 'edgeone', name: 'EdgeOne Pages', color: '#0052d9', icon: EdgeOneIcon, hasOAuth: true, profileUrl: '', description: t('settings.network.edgeoneDesc') },
  { id: 'coding', name: 'Coding Pages', color: '#0066ff', icon: CodingIcon, hasOAuth: false, profileUrl: '', description: t('settings.network.codingDesc') },
  { id: 'sftp', name: 'SFTP / FTP', color: '#5856d6', icon: ServerIcon, hasOAuth: false, profileUrl: '', description: t('settings.network.sftpDesc') },
])

// ── 状态 ──────────────────────────────────────────────────────────────────

const statuses = computed({
  get: () => siteStore.platformStatuses as Record<string, PlatformStatus>,
  set: (val) => { siteStore.platformStatuses = val }
})
const oauthLoading = ref<Record<string, boolean>>({})
const detectLoading = ref(false)
const saveLoading = ref(false)
const revokeDialogOpen = ref(false)
const revokePlatformId = ref('')
const tokenVisible = ref(false)

// 抽屉状态
const drawerOpen = ref(false)
const drawerPlatform = ref('')
const sftpAuthType = ref('password')

const drawerForm = reactive<Record<string, any>>({
  domain: '',
  repository: '',
  branch: '',
  username: '',
  email: '',
  tokenUsername: '',
  token: '',
  cname: '',
  transferProtocol: 'sftp',
  ftpMode: 'ftps-explicit',
  allowInsecureTLS: false,
  port: '',
  server: '',
  password: '',
  privateKey: '',
  remotePath: '',
  netlifyAccessToken: '',
  netlifySiteId: '',
  accountId: '',
  accessKeyId: '',
  accessKeySecret: '',
  area: '',
  proxyEnabled: false,
  proxyURL: '',
})

// ── 计算属性 ──────────────────────────────────────────────────────────────

// EdgeOne 中国站与国际站的控制台不同，按界面语言给出入口
// 阿里云不对第三方开放授权登录，只能手动填 AccessKey；创建步骤与所需权限写在官网文档里
const esaGuideURL = 'https://gridea.pro/docs/deployment/esa/'

const edgeoneConsoleURL = computed(() => locale.value.startsWith('zh')
  ? 'https://console.cloud.tencent.com/edgeone/pages?tab=settings'
  : 'https://console.tencentcloud.com/edgeone/pages?tab=settings')

const currentPlatform = computed(() => platforms.value.find(p => p.id === drawerPlatform.value))

// 判断平台是否已启用
const enabledPlatformIds = computed(() => siteStore.site.setting.enabledPlatforms || [])
const enabledPlatformsList = computed(() => platforms.value.filter(p => enabledPlatformIds.value.includes(p.id)))
const disabledPlatformsList = computed(() => platforms.value.filter(p => !enabledPlatformIds.value.includes(p.id)))
function isPlatformEnabled(id: string): boolean {
  return enabledPlatformIds.value.includes(id)
}


// 用户名 → 域名联动（填写用户名时自动生成域名，允许用户修改）
watch(() => drawerForm.username, (val) => {
  if (drawerPlatform.value !== 'github') return
  if (!val) {
    drawerForm.domain = ''
    return
  }
  const suffix = '.github.io'
  drawerForm.domain = val.toLowerCase() + suffix
})

// ── 生命周期 ──────────────────────────────────────────────────────────────

onMounted(async () => {
  await loadStatuses()

  // 监听 OAuth 授权结果
  EventsOn('oauth:success', async (data: any) => {
    const { provider, username, avatarUrl, email, extraConfig } = data
    oauthLoading.value[provider] = false
    if (oauthTimeouts.value[provider]) {
      clearTimeout(oauthTimeouts.value[provider])
      delete oauthTimeouts.value[provider]
    }
    statuses.value[provider] = {
      connected: true,
      connectedVia: 'oauth',
      username,
      avatarUrl,
      email: email || '',
    }
    toast.success(`${getPlatformName(provider)} ${t('settings.network.authSuccess')}`)

    // 自动填充默认配置并保存
    await autoFillAfterOAuth(provider, username, email || '', extraConfig)
  })

  EventsOn('oauth:error', (data: any) => {
    const { provider, error } = data
    oauthLoading.value[provider] = false
    if (oauthTimeouts.value[provider]) {
      clearTimeout(oauthTimeouts.value[provider])
      delete oauthTimeouts.value[provider]
    }
    toast.error(`${t('settings.network.authFailed')}: ${error}`)
  })
})

// ── 方法 ──────────────────────────────────────────────────────────────────

async function loadStatuses() {
  try {
    const result = await GetAllStatuses()
    siteStore.platformStatuses = result
  } catch (e) {
    console.error('获取平台状态失败', e)
  }
}

const oauthTimeouts = ref<Record<string, any>>({})

async function handleOAuth(platformId: string) {
  oauthLoading.value[platformId] = true
  // 3 分钟超时自动取消：首次登录要输密码、扫码或处理浏览器权限提示，60 秒常常不够
  if (oauthTimeouts.value[platformId]) clearTimeout(oauthTimeouts.value[platformId])
  oauthTimeouts.value[platformId] = setTimeout(() => {
    if (oauthLoading.value[platformId]) {
      handleCancelOAuth(platformId)
      toast.info(t('settings.network.authTimeout'))
    }
  }, 180000)
  // EdgeOne 登录页要把结果传回本机，浏览器会询问是否允许访问本地网络
  if (platformId === 'edgeone') {
    toast.info(t('settings.network.edgeoneLoginNetworkHint'), 10000)
  }

  try {
    await StartOAuthFlow(platformId, locale.value)
  } catch (e: any) {
    oauthLoading.value[platformId] = false
    clearTimeout(oauthTimeouts.value[platformId])
    const msg = typeof e === 'string' ? e : (e?.message || t('settings.network.authFailed'))
    toast.error(msg)
  }
}

async function handleCancelOAuth(platformId: string) {
  try {
    await CancelOAuthFlow()
  } catch (e) {
    // ignore
  }
  oauthLoading.value[platformId] = false
  if (oauthTimeouts.value[platformId]) {
    clearTimeout(oauthTimeouts.value[platformId])
    delete oauthTimeouts.value[platformId]
  }
}

function handleRevoke(platformId: string) {
  revokePlatformId.value = platformId
  revokeDialogOpen.value = true
}

async function confirmRevoke() {
  const platformId = revokePlatformId.value
  revokeDialogOpen.value = false
  try {
    await RevokeToken(platformId)
    await loadStatuses()
    EventsEmit('app-site-reload')
    toast.success(`${getPlatformName(platformId)} ${t('settings.network.disconnected')}`)
  } catch (e: any) {
    const msg = typeof e === 'string' ? e : (e?.message || t('settings.network.disconnectFailed'))
    toast.error(msg)
  }
}

async function handleExport() {
  try {
    const path = await ExportAsZip()
    if (path) {
      toast.success(`${t('settings.network.exportSuccess')} ${path}`)
    }
  } catch (e: any) {
    const msg = typeof e === 'string' ? e : (e?.message || t('settings.network.exportFailed'))
    toast.error(msg)
  }
}

function togglePlatform(platformId: string) {
  const existing = [...enabledPlatformIds.value]
  const idx = existing.indexOf(platformId)
  if (idx >= 0) {
    existing.splice(idx, 1)
  } else {
    existing.push(platformId)
  }
  saveEnabledPlatforms(existing)
}

async function saveEnabledPlatforms(platforms: string[]) {
  try {
    const setting = siteStore.site.setting
    const settingObj = new domain.Setting({
      platform: platforms.length > 0 ? platforms[0] : '',
      platformConfigs: setting.platformConfigs || {},
      enabledPlatforms: platforms,
      proxyEnabled: setting.proxyEnabled || false,
      proxyURL: setting.proxyURL || '',
    })
    await SaveSettingFromFrontend(settingObj)
    EventsEmit('app-site-reload')
    toast.success(t('settings.basic.saveSuccess'))
  } catch (e) {
    console.error(e)
  }
}

// 抽屉
function openDrawer(platformId: string) {
  drawerPlatform.value = platformId
  tokenVisible.value = false
  loadDrawerForm(platformId)
  drawerOpen.value = true
}

function closeDrawer() {
  drawerOpen.value = false
}

function loadDrawerForm(platformId: string) {
  const platformConfigs = siteStore.site.setting.platformConfigs || {}
  const cfg = platformConfigs[platformId] || {}

  Object.keys(drawerForm).forEach(k => { drawerForm[k] = '' })
  drawerForm.transferProtocol = 'sftp'
  drawerForm.port = platformId === 'sftp' ? '22' : ''

  for (const [k, v] of Object.entries(cfg)) {
    if (k === 'domain') {
      const d = String(v || '')
      const idx = d.indexOf('://')
      drawerForm.domain = idx !== -1 ? d.substring(idx + 3) : d
    } else {
      drawerForm[k] = v || ''
    }
  }

  if (platformId === 'sftp') {
    sftpAuthType.value = drawerForm.privateKey ? 'key' : 'password'
  }

  const setting = siteStore.site.setting
  drawerForm.proxyEnabled = setting.proxyEnabled || false
  drawerForm.proxyURL = setting.proxyURL || ''
}

function handleProtocolChange(v: string) {
  drawerForm.transferProtocol = v
  if (v === 'ftp') {
    if (!drawerForm.port || drawerForm.port === '22') drawerForm.port = '21'
    sftpAuthType.value = 'password'
  } else {
    if (!drawerForm.port || drawerForm.port === '21') drawerForm.port = '22'
  }
}

async function selectKeyFile() {
  const filePath = await OpenKeyFileDialog()
  if (filePath) drawerForm.privateKey = filePath
}

function hasExistingCredential(platform: string, field: string): boolean {
  return statuses.value[platform]?.connected ?? false
}

async function testConnection() {
  detectLoading.value = true
  try {
    const setting = buildSettingForPlatform(drawerPlatform.value)
    const settingDomain = new domain.Setting(setting)
    const result = await RemoteDetectFromFrontend(settingDomain)
    if (result?.success) {
      fillDomainFromDetect(result)
      toast.success(t('settings.network.connectSuccess'))
    } else {
      toast.error(result?.message || t('settings.network.connectFailed'))
    }
  } catch (e: any) {
    toast.error(e?.message || t('settings.network.detectFailed'))
  } finally {
    detectLoading.value = false
  }
}

// 平台能确定默认网址时（Cloudflare 的 workers.dev、ESA / EdgeOne 已有项目的默认域名），
// 「网站地址」为空就自动填入；用户填过的不覆盖。
function fillDomainFromDetect(result: Record<string, any> | null | undefined) {
  const url = String(result?.siteUrl || '')
  if (!url || drawerForm.domain) return
  drawerForm.domain = url.replace(/^https?:\/\//, '')
}

// 这些平台的网站地址可以从平台推导，保存时若还没填就先查一次
const derivableDomainPlatforms = ['cloudflare', 'esa', 'edgeone']

async function saveDrawer() {
  saveLoading.value = true
  try {
    if (derivableDomainPlatforms.includes(drawerPlatform.value) && !drawerForm.domain) {
      try {
        fillDomainFromDetect(await RemoteDetectFromFrontend(new domain.Setting(buildSettingForPlatform(drawerPlatform.value))))
      } catch {
        // 查不到不影响保存，发布日志里会给出网址
      }
    }
    const setting = buildSettingForPlatform(drawerPlatform.value)
    const settingDomain = new domain.Setting(setting)
    await SaveSettingFromFrontend(settingDomain)
    EventsEmit('app-site-reload')
    await loadStatuses()
    toast.success(t('settings.basic.saveSuccess'))
    closeDrawer()
  } catch (e: any) {
    toast.error(e?.message || t('settings.network.saveFailed'))
  } finally {
    saveLoading.value = false
  }
}

// OAuth 成功后自动填充默认配置
async function autoFillAfterOAuth(platformId: string, username: string, email: string, extraConfig?: Record<string, string>) {
  const existingConfigs = JSON.parse(JSON.stringify(siteStore.site.setting.platformConfigs || {}))
  const cfg = existingConfigs[platformId] || {}

  const lowerUsername = username.toLowerCase()

  if (platformId === 'github') {
    cfg.repository = `${lowerUsername}.github.io`
    cfg.branch = cfg.branch || 'main'
    cfg.username = username
    cfg.email = email || cfg.email || ''
    cfg.domain = `https://${lowerUsername}.github.io`
  } else if (platformId === 'netlify') {
    // Netlify 的 site id 和 domain 由后端 Bootstrap 动态获取（见 extraConfig）
  } else if (platformId === 'vercel') {
    // Vercel 项目名默认为 username-blog（可修改），域名对应 vercel.app 子域
    const projectName = `${lowerUsername}-blog`
    cfg.repository = projectName
    cfg.domain = `https://${projectName}.vercel.app`
  }

  // 后端 Bootstrap 返回的平台特定字段优先级最高（如 Netlify 的 siteId 和实际域名）
  if (extraConfig) {
    Object.assign(cfg, extraConfig)
  }

  existingConfigs[platformId] = cfg

  try {
    const currentEnabled = siteStore.site.setting.enabledPlatforms || []
    const settingObj = new domain.Setting({
      platform: currentEnabled.length > 0 ? currentEnabled[0] : platformId,
      platformConfigs: existingConfigs,
      enabledPlatforms: currentEnabled,
      proxyEnabled: siteStore.site.setting.proxyEnabled || false,
      proxyURL: siteStore.site.setting.proxyURL || '',
    })
    await SaveSettingFromFrontend(settingObj)
    EventsEmit('app-site-reload')
  } catch (e) {
    console.error('自动填充配置失败', e)
  }

  // 抽屉开着时表单不会随配置重载，把推导出的值补进还空着的输入框，不动用户正在填的内容
  if (drawerOpen.value && drawerPlatform.value === platformId && extraConfig) {
    for (const [k, v] of Object.entries(extraConfig)) {
      if (drawerForm[k]) continue
      drawerForm[k] = k === 'domain' ? String(v).replace(/^https?:\/\//, '') : v
    }
  }
}

// 获取平台配置摘要（用于其他平台卡片）
function getConfigSummary(platformId: string): string {
  const cfg = (siteStore.site.setting.platformConfigs || {})[platformId] || {}
  const parts: string[] = []
  if (cfg.domain) {
    parts.push(String(cfg.domain).replace(/^https?:\/\//, ''))
  }
  if (['github', 'coding'].includes(platformId)) {
    if (cfg.repository) parts.push(cfg.repository)
    if (cfg.branch) parts.push(cfg.branch)
  } else if (platformId === 'netlify' && cfg.netlifySiteId) {
    parts.push(cfg.netlifySiteId)
  } else if (['vercel', 'cloudflare', 'esa', 'edgeone'].includes(platformId) && cfg.repository) {
    parts.push(cfg.repository)
  } else if (platformId === 'sftp' && cfg.server) {
    parts.push(`${cfg.server}${cfg.port ? ':' + cfg.port : ''}`)
  }
  return parts.join(' · ')
}

// 其他平台卡片的配置条目（带 icon）
function getCardItems(platformId: string, includeDomain = true): { icon: any; value: string; url?: string }[] {
  const cfg = (siteStore.site.setting.platformConfigs || {})[platformId] || {}
  const items: { icon: any; value: string; url?: string }[] = []
  if (includeDomain && cfg.domain) {
    const raw = String(cfg.domain)
    items.push({ icon: GlobeAltIcon, value: raw.replace(/^https?:\/\//, ''), url: raw })
  }
  if (['github', 'coding'].includes(platformId)) {
    if (cfg.repository) items.push({ icon: CodeBracketIcon, value: cfg.repository })
    if (cfg.branch) items.push({ icon: BranchIcon, value: cfg.branch })
  } else if (platformId === 'netlify' && cfg.netlifySiteId) {
    items.push({ icon: CodeBracketIcon, value: cfg.netlifySiteId })
  } else if (['vercel', 'cloudflare', 'esa', 'edgeone'].includes(platformId) && cfg.repository) {
    items.push({ icon: CodeBracketIcon, value: cfg.repository })
  } else if (platformId === 'sftp' && cfg.server) {
    items.push({ icon: ServerStackIcon, value: `${cfg.server}${cfg.port ? ':' + cfg.port : ''}` })
  }
  return items
}

// ── 工具函数 ──────────────────────────────────────────────────────────────

function buildSettingForPlatform(platformId: string) {
  const existingConfigs = JSON.parse(JSON.stringify(siteStore.site.setting.platformConfigs || {}))

  const domain = drawerForm.domain ? `https://${drawerForm.domain.replace(/\/+$/, '')}` : ''

  const platformFieldMap: Record<string, string[]> = {
    github: ['domain', 'repository', 'branch', 'username', 'email', 'tokenUsername', 'token', 'cname'],
    coding: ['domain', 'repository', 'branch', 'username', 'email', 'tokenUsername', 'token', 'cname'],
    netlify: ['domain', 'netlifySiteId', 'netlifyAccessToken'],
    vercel: ['domain', 'repository', 'token', 'cname'],
    cloudflare: ['domain', 'repository', 'accountId', 'token', 'cname'],
    esa: ['domain', 'repository', 'accessKeyId', 'accessKeySecret', 'cname'],
    edgeone: ['domain', 'repository', 'token', 'area'],
    sftp: ['domain', 'transferProtocol', 'ftpMode', 'allowInsecureTLS', 'server', 'port', 'username', 'password', 'privateKey', 'remotePath'],
  }

  const fields = platformFieldMap[platformId] || []
  const cfg: Record<string, any> = {}
  for (const f of fields) {
    if (f === 'domain') {
      cfg.domain = domain
    } else if (f === 'allowInsecureTLS') {
      // 保留为 bool，不要强转空串
      cfg[f] = !!drawerForm[f]
    } else {
      cfg[f] = drawerForm[f] || ''
    }
  }

  if (platformId === 'sftp') {
    if (sftpAuthType.value === 'password') cfg.privateKey = ''
    else cfg.password = ''
  }

  existingConfigs[platformId] = cfg

  const currentEnabled = siteStore.site.setting.enabledPlatforms || []
  return {
    platform: currentEnabled.length > 0 ? currentEnabled[0] : platformId,
    platformConfigs: existingConfigs,
    enabledPlatforms: currentEnabled,
    proxyEnabled: drawerForm.proxyEnabled || false,
    proxyURL: drawerForm.proxyURL || '',
  }
}

function getPlatformName(id: string) {
  return platforms.value.find(p => p.id === id)?.name || id
}

function openUserProfile(platformId: string, username: string) {
  const platform = platforms.value.find(p => p.id === platformId)
  if (platform?.profileUrl && username) {
    BrowserOpenURL(platform.profileUrl + username)
  }
}
</script>

<!-- 小工具组件（行内定义，避免额外文件） -->
<script lang="ts">
export const FormField = {
  props: ['label'],
  template: `
    <div class="space-y-1.5">
      <label class="text-xs font-medium text-muted-foreground">{{ label }}</label>
      <slot />
      <div v-if="$slots.hint" class="text-xs text-muted-foreground"><slot name="hint" /></div>
    </div>
  `
}
</script>
