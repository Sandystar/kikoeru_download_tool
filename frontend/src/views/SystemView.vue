<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Save } from 'lucide-vue-next'
import type { AppConfig, SystemInfo } from '../types/api'

const props = defineProps<{
  config: AppConfig
  systemInfo: SystemInfo
  saving: boolean
}>()

const emit = defineEmits<{
  (e: 'save-config', next: AppConfig): void
}>()

function cloneConfig(val: AppConfig): AppConfig {
  return JSON.parse(JSON.stringify(val))
}

const { t } = useI18n()
const draft = ref<AppConfig>(cloneConfig(props.config))

watch(
  () => props.config,
  (val) => {
    draft.value = cloneConfig(val)
  },
  { deep: true }
)

function saveImmediately() {
  emit('save-config', draft.value)
}
</script>

<template>
  <div class="flex flex-col gap-4">
    <!-- Preferences (Vertical Row Layout) -->
    <section class="panel px-5 py-4">
      <div class="flex items-center justify-between pb-3.5" style="border-bottom: 1px solid var(--border-hairline)">
        <h2 class="text-sm font-semibold tracking-tight">{{ t('system.preferences') }}</h2>
        <button class="btn btn-primary text-xs" :disabled="saving" @click="saveImmediately">
          <Save class="h-3.5 w-3.5" />
          {{ saving ? t('settings.saving') : t('settings.saveAll') }}
        </button>
      </div>

      <div class="flex flex-col divide-y divide-[var(--border-hairline)]">
        <div class="flex flex-col gap-2 py-3.5 sm:flex-row sm:items-center sm:gap-4">
          <label class="text-xs font-medium sm:w-44 sm:shrink-0" style="color: var(--text-secondary)">
            {{ t('system.language') }}
          </label>
          <div class="min-w-0 flex-1">
            <select v-model="draft.language" class="input-base" @change="saveImmediately">
              <option value="zh-CN">简体中文 (zh-CN)</option>
              <option value="en-US">English (en-US)</option>
            </select>
          </div>
        </div>

        <div class="flex flex-col gap-2 py-3.5 sm:flex-row sm:items-center sm:gap-4">
          <label class="text-xs font-medium sm:w-44 sm:shrink-0" style="color: var(--text-secondary)">
            {{ t('system.theme') }}
          </label>
          <div class="min-w-0 flex-1">
            <select v-model="draft.theme" class="input-base" @change="saveImmediately">
              <option value="dark">{{ t('system.themeDark') }}</option>
              <option value="light">{{ t('system.themeLight') }}</option>
              <option value="system">{{ t('system.themeSystem') }}</option>
            </select>
          </div>
        </div>

        <div class="flex flex-col gap-2 py-3.5 sm:flex-row sm:items-center sm:gap-4">
          <label class="text-xs font-medium sm:w-44 sm:shrink-0" style="color: var(--text-secondary)">
            {{ t('system.logLevel') }}
          </label>
          <div class="min-w-0 flex-1">
            <select v-model="draft.log_level" class="input-base">
              <option value="debug">debug</option>
              <option value="info">info</option>
              <option value="warn">warn</option>
              <option value="error">error</option>
            </select>
          </div>
        </div>

        <div class="flex flex-col gap-2 py-3.5 sm:flex-row sm:items-start sm:gap-4">
          <label class="text-xs font-medium sm:w-44 sm:shrink-0 sm:pt-2" style="color: var(--text-secondary)">
            {{ t('system.logRetentionDays') }}
          </label>
          <div class="min-w-0 flex-1">
            <input v-model.number="draft.log_retention_days" type="number" min="1" max="365" class="input-base font-mono-num" />
            <p class="mt-1 text-[11px]" style="color: var(--text-muted)">{{ t('system.logRetentionHint') }}</p>
          </div>
        </div>
      </div>
    </section>

    <!-- Runtime Info (Vertical Row Layout) -->
    <section class="panel px-5 py-4">
      <h2 class="pb-3.5 text-sm font-semibold tracking-tight" style="border-bottom: 1px solid var(--border-hairline)">
        {{ t('system.runtimeInfo') }}
      </h2>

      <dl class="flex flex-col divide-y divide-[var(--border-hairline)] text-xs">
        <div class="flex flex-col gap-1 py-3 sm:flex-row sm:items-center sm:gap-4">
          <dt class="font-medium sm:w-44 sm:shrink-0" style="color: var(--text-secondary)">{{ t('system.appName') }}</dt>
          <dd class="font-mono-num min-w-0 flex-1">{{ systemInfo.app_name }}</dd>
        </div>
        <div class="flex flex-col gap-1 py-3 sm:flex-row sm:items-center sm:gap-4">
          <dt class="font-medium sm:w-44 sm:shrink-0" style="color: var(--text-secondary)">{{ t('system.version') }}</dt>
          <dd class="font-mono-num min-w-0 flex-1">v{{ systemInfo.version }}</dd>
        </div>
        <div class="flex flex-col gap-1 py-3 sm:flex-row sm:items-center sm:gap-4">
          <dt class="font-medium sm:w-44 sm:shrink-0" style="color: var(--text-secondary)">{{ t('system.runMode') }}</dt>
          <dd class="min-w-0 flex-1">
            {{ systemInfo.mode === 'desktop' ? t('app.modeDesktop') : t('app.modeServer') }}
          </dd>
        </div>
        <div class="flex flex-col gap-1 py-3 sm:flex-row sm:items-center sm:gap-4">
          <dt class="font-medium sm:w-44 sm:shrink-0" style="color: var(--text-secondary)">{{ t('system.platform') }}</dt>
          <dd class="font-mono-num min-w-0 flex-1">{{ systemInfo.os }} / {{ systemInfo.arch }}</dd>
        </div>
        <div class="flex flex-col gap-1 py-3 sm:flex-row sm:items-center sm:gap-4">
          <dt class="font-medium sm:w-44 sm:shrink-0" style="color: var(--text-secondary)">{{ t('system.dataDir') }}</dt>
          <dd class="font-mono-num min-w-0 flex-1 break-all">{{ systemInfo.data_dir }}</dd>
        </div>
        <div class="flex flex-col gap-1 py-3 sm:flex-row sm:items-center sm:gap-4">
          <dt class="font-medium sm:w-44 sm:shrink-0" style="color: var(--text-secondary)">{{ t('system.configPath') }}</dt>
          <dd class="font-mono-num min-w-0 flex-1 break-all">{{ systemInfo.config_path }}</dd>
        </div>
        <div class="flex flex-col gap-1 py-3 sm:flex-row sm:items-center sm:gap-4">
          <dt class="font-medium sm:w-44 sm:shrink-0" style="color: var(--text-secondary)">{{ t('system.logsDir') }}</dt>
          <dd class="font-mono-num min-w-0 flex-1 break-all">{{ systemInfo.logs_dir }}</dd>
        </div>
      </dl>
    </section>
  </div>
</template>
