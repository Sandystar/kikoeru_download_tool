<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Save } from 'lucide-vue-next'
import type { AppConfig } from '../types/api'
import MainCard from '../components/MainCard.vue'

const props = defineProps<{
  config: AppConfig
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
  <MainCard :title="t('system.title')">
    <template #secondary>
      <button class="btn btn-primary h-[38px] text-sm font-semibold" :disabled="saving" @click="saveImmediately">
        <Save class="h-4 w-4" />
        {{ saving ? t('settings.saving') : t('settings.saveAll') }}
      </button>
    </template>

    <div class="grid grid-cols-1 gap-x-8 gap-y-4 xl:grid-cols-2">
      <div class="flex min-h-[42px] items-center gap-3">
        <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
          {{ t('system.language') }}
        </label>
        <div class="grid flex-1 min-w-0 grid-cols-2 gap-3">
          <button
            type="button"
            class="btn h-[38px] text-sm font-medium"
            :class="draft.language === 'zh-CN' ? 'btn-primary' : 'btn-outlined'"
            @click="draft.language = 'zh-CN'; saveImmediately()"
          >
            {{ t('system.langZh') }}
          </button>
          <button
            type="button"
            class="btn h-[38px] text-sm font-medium"
            :class="draft.language === 'en-US' ? 'btn-primary' : 'btn-outlined'"
            @click="draft.language = 'en-US'; saveImmediately()"
          >
            English
          </button>
        </div>
      </div>

      <div class="flex min-h-[42px] items-center gap-3">
        <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
          {{ t('system.theme') }}
        </label>
        <div class="grid flex-1 min-w-0 grid-cols-3 gap-3">
          <button
            type="button"
            class="btn h-[38px] text-sm font-medium"
            :class="draft.theme === 'dark' ? 'btn-primary' : 'btn-outlined'"
            @click="draft.theme = 'dark'; saveImmediately()"
          >
            {{ t('system.themeDark') }}
          </button>
          <button
            type="button"
            class="btn h-[38px] text-sm font-medium"
            :class="draft.theme === 'light' ? 'btn-primary' : 'btn-outlined'"
            @click="draft.theme = 'light'; saveImmediately()"
          >
            {{ t('system.themeLight') }}
          </button>
          <button
            type="button"
            class="btn h-[38px] text-sm font-medium"
            :class="draft.theme === 'system' ? 'btn-primary' : 'btn-outlined'"
            @click="draft.theme = 'system'; saveImmediately()"
          >
            {{ t('system.themeSystem') }}
          </button>
        </div>
      </div>

      <div class="flex min-h-[42px] items-center gap-3">
        <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
          {{ t('system.logLevel') }}
        </label>
        <div class="grid flex-1 min-w-0 grid-cols-4 gap-2">
          <button
            v-for="lvl in (['debug', 'info', 'warn', 'error'] as const)"
            :key="lvl"
            type="button"
            class="btn font-mono-num h-[38px] text-xs font-semibold uppercase"
            :class="draft.log_level === lvl ? 'btn-primary' : 'btn-outlined'"
            @click="draft.log_level = lvl; saveImmediately()"
          >
            {{ lvl }}
          </button>
        </div>
      </div>

      <div class="flex min-h-[42px] items-center gap-3">
        <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
          {{ t('system.logRetentionDays') }}
        </label>
        <input
          v-model.number="draft.log_retention_days"
          type="number"
          min="1"
          max="365"
          class="input-base font-mono-num h-[38px] flex-1 min-w-0"
        />
      </div>

      <div class="flex min-h-[42px] items-center gap-3">
        <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
          {{ t('system.taskHistoryLimit') }}
        </label>
        <input
          v-model.number="draft.task_history_limit"
          type="number"
          min="10"
          max="5000"
          class="input-base font-mono-num h-[38px] flex-1 min-w-0"
        />
      </div>
    </div>
  </MainCard>
</template>
