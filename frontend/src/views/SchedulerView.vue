<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Clock, Play, Save, CheckCircle2, AlertCircle } from 'lucide-vue-next'
import { api } from '../api/client'
import type { AppConfig, SchedulerStatus } from '../types/api'

const props = defineProps<{
  config: AppConfig
  schedulerStatus: SchedulerStatus
  saving: boolean
}>()

const emit = defineEmits<{
  (e: 'save-config', next: AppConfig): void
  (e: 'trigger-now'): void
}>()

const { t } = useI18n()

function cloneConfig(val: AppConfig): AppConfig {
  return JSON.parse(JSON.stringify(val))
}

const draft = ref<AppConfig>(cloneConfig(props.config))
const cronCheckMsg = ref('')
const cronCheckErr = ref('')

watch(
  () => props.config,
  (val) => {
    draft.value = cloneConfig(val)
  },
  { deep: true }
)

async function validateCron() {
  cronCheckMsg.value = ''
  cronCheckErr.value = ''
  try {
    const res = await api.validateCron(draft.value.scheduler)
    if (res.valid) {
      cronCheckMsg.value = t('scheduler.cronValid', {
        next: res.next_run_at ? new Date(res.next_run_at).toLocaleString() : '--',
      })
    } else {
      cronCheckErr.value = res.error || 'Invalid cron'
    }
  } catch (err) {
    cronCheckErr.value = err instanceof Error ? err.message : String(err)
  }
}

function formatDateTime(iso: string): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  return d.toLocaleString()
}

function resultLabel(result: string): string {
  switch (result) {
    case 'ok':
      return t('scheduler.resultOk')
    case 'skipped':
      return t('scheduler.resultSkipped')
    case 'error':
      return t('scheduler.resultError')
    case 'cancelled':
      return t('scheduler.resultCancelled')
    default:
      return result
  }
}
</script>

<template>
  <div class="flex flex-col gap-4">
    <!-- Status Summary Row -->
    <div class="grid grid-cols-1 gap-4 md:grid-cols-2">
      <section class="panel p-4">
        <div class="flex items-center justify-between">
          <span class="text-xs font-medium" style="color: var(--text-secondary)">
            {{ t('scheduler.nextRun') }}
          </span>
          <Clock class="h-4 w-4" style="color: var(--accent-text)" />
        </div>
        <div class="font-mono-num mt-2 text-lg font-semibold tracking-tight">
          {{ schedulerStatus.next_run_at ? formatDateTime(schedulerStatus.next_run_at) : t('scheduler.notScheduled') }}
        </div>
        <div v-if="schedulerStatus.cron_spec" class="mt-1.5 flex items-center gap-2">
          <span class="code-chip !text-[11px]">{{ schedulerStatus.cron_spec }}</span>
        </div>
      </section>

      <section class="panel p-4">
        <div class="flex items-center justify-between">
          <span class="text-xs font-medium" style="color: var(--text-secondary)">
            {{ t('scheduler.lastRun') }}
          </span>
          <span
            v-if="schedulerStatus.last_result"
            class="rounded px-2 py-0.5 text-[11px] font-medium"
            :style="{
              background:
                schedulerStatus.last_result === 'ok'
                  ? 'var(--status-ok-soft)'
                  : schedulerStatus.last_result === 'error'
                    ? 'var(--status-err-soft)'
                    : 'var(--status-warn-soft)',
              color:
                schedulerStatus.last_result === 'ok'
                  ? 'var(--status-ok)'
                  : schedulerStatus.last_result === 'error'
                    ? 'var(--status-err)'
                    : 'var(--status-warn)',
            }"
          >
            {{ resultLabel(schedulerStatus.last_result) }}
          </span>
        </div>
        <div class="font-mono-num mt-2 text-sm font-medium">
          {{ schedulerStatus.last_run_at ? formatDateTime(schedulerStatus.last_run_at) : t('scheduler.neverRun') }}
        </div>
        <div v-if="schedulerStatus.last_summary" class="mt-1 text-xs" style="color: var(--text-secondary)">
          {{ schedulerStatus.last_summary }}
        </div>
      </section>
    </div>

    <!-- Schedule Rule Configuration (Vertical Row Layout) -->
    <section class="panel px-5 py-4">
      <div
        class="flex flex-wrap items-start justify-between gap-4 pb-4"
        style="border-bottom: 1px solid var(--border-hairline)"
      >
        <div>
          <h2 class="text-sm font-semibold tracking-tight">{{ t('scheduler.title') }}</h2>
          <p class="mt-0.5 text-xs" style="color: var(--text-secondary)">{{ t('scheduler.desc') }}</p>
        </div>
        <div class="flex items-center gap-2">
          <button class="btn text-xs" @click="emit('trigger-now')">
            <Play class="h-3.5 w-3.5" />
            {{ t('scheduler.triggerNow') }}
          </button>
          <button class="btn btn-primary text-xs" :disabled="saving" @click="emit('save-config', draft)">
            <Save class="h-3.5 w-3.5" />
            {{ saving ? t('settings.saving') : t('scheduler.saveSchedule') }}
          </button>
        </div>
      </div>

      <div class="flex flex-col divide-y divide-[var(--border-hairline)]">
        <!-- Master Toggle -->
        <label class="flex cursor-pointer flex-col gap-2 py-3.5 sm:flex-row sm:items-center sm:gap-4">
          <span class="text-xs font-medium sm:w-44 sm:shrink-0" style="color: var(--text-secondary)">
            {{ t('scheduler.enableLabel') }}
          </span>
          <div class="flex min-w-0 flex-1 items-center gap-3">
            <input v-model="draft.scheduler.enabled" type="checkbox" class="h-4 w-4 shrink-0 accent-[var(--accent)]" />
            <span class="text-xs" style="color: var(--text-muted)">{{ t('scheduler.enableDesc') }}</span>
          </div>
        </label>

        <!-- Mode Selector -->
        <div class="flex flex-col gap-2 py-3.5 sm:flex-row sm:items-center sm:gap-4">
          <label class="text-xs font-medium sm:w-44 sm:shrink-0" style="color: var(--text-secondary)">
            {{ t('scheduler.mode') }}
          </label>
          <div class="grid min-w-0 flex-1 grid-cols-1 gap-2 sm:grid-cols-3">
            <button
              type="button"
              class="btn text-xs"
              :class="draft.scheduler.mode === 'interval' ? 'btn-primary' : ''"
              @click="draft.scheduler.mode = 'interval'"
            >
              {{ t('scheduler.modeInterval') }}
            </button>
            <button
              type="button"
              class="btn text-xs"
              :class="draft.scheduler.mode === 'daily' ? 'btn-primary' : ''"
              @click="draft.scheduler.mode = 'daily'"
            >
              {{ t('scheduler.modeDaily') }}
            </button>
            <button
              type="button"
              class="btn text-xs"
              :class="draft.scheduler.mode === 'cron' ? 'btn-primary' : ''"
              @click="draft.scheduler.mode = 'cron'"
            >
              {{ t('scheduler.modeCron') }}
            </button>
          </div>
        </div>

        <!-- Mode-specific Input -->
        <div v-if="draft.scheduler.mode === 'interval'" class="flex flex-col gap-2 py-3.5 sm:flex-row sm:items-start sm:gap-4">
          <label class="text-xs font-medium sm:w-44 sm:shrink-0 sm:pt-2" style="color: var(--text-secondary)">
            {{ t('scheduler.intervalMinutes') }}
          </label>
          <div class="min-w-0 flex-1">
            <input
              v-model.number="draft.scheduler.interval_minutes"
              type="number"
              min="5"
              class="input-base font-mono-num"
            />
            <p class="mt-1 text-[11px]" style="color: var(--text-muted)">{{ t('scheduler.intervalHint') }}</p>
          </div>
        </div>

        <div v-else-if="draft.scheduler.mode === 'daily'" class="flex flex-col gap-2 py-3.5 sm:flex-row sm:items-center sm:gap-4">
          <label class="text-xs font-medium sm:w-44 sm:shrink-0" style="color: var(--text-secondary)">
            {{ t('scheduler.dailyTime') }}
          </label>
          <div class="min-w-0 flex-1">
            <input v-model="draft.scheduler.daily_time" type="time" class="input-base font-mono-num" />
          </div>
        </div>

        <div v-else class="flex flex-col gap-2 py-3.5 sm:flex-row sm:items-start sm:gap-4">
          <label class="text-xs font-medium sm:w-44 sm:shrink-0 sm:pt-2" style="color: var(--text-secondary)">
            {{ t('scheduler.cronExpr') }}
          </label>
          <div class="min-w-0 flex-1">
            <div class="flex items-center gap-2">
              <input v-model="draft.scheduler.cron_expression" class="input-base font-mono-num" placeholder="0 3 * * *" />
              <button type="button" class="btn shrink-0 text-xs" @click="validateCron">
                {{ t('scheduler.validateCron') }}
              </button>
            </div>
            <p class="mt-1 text-[11px]" style="color: var(--text-muted)">{{ t('scheduler.cronHint') }}</p>
            <div v-if="cronCheckMsg" class="mt-2 flex items-center gap-1.5 text-xs" style="color: var(--status-ok)">
              <CheckCircle2 class="h-3.5 w-3.5 shrink-0" />
              {{ cronCheckMsg }}
            </div>
            <div v-if="cronCheckErr" class="mt-2 flex items-center gap-1.5 text-xs" style="color: var(--status-err)">
              <AlertCircle class="h-3.5 w-3.5 shrink-0" />
              {{ cronCheckErr }}
            </div>
          </div>
        </div>
      </div>
    </section>

    <!-- Target Participation -->
    <section class="panel px-5 py-4">
      <h3 class="text-sm font-semibold tracking-tight">{{ t('scheduler.targetsTitle') }}</h3>
      <p class="mt-0.5 text-xs" style="color: var(--text-secondary)">{{ t('scheduler.targetsDesc') }}</p>

      <div class="mt-3 flex flex-col divide-y divide-[var(--border-hairline)]">
        <label
          v-for="target in draft.download.targets"
          :key="target.name"
          class="flex cursor-pointer items-center justify-between gap-3 py-3"
        >
          <div class="min-w-0">
            <div class="text-sm font-medium">{{ target.name }}</div>
            <div class="font-mono-num truncate text-[11px]" style="color: var(--text-muted)">
              {{ target.root_path }}
            </div>
          </div>
          <input v-model="target.schedule_enabled" type="checkbox" class="h-4 w-4 shrink-0 accent-[var(--accent)]" />
        </label>
      </div>
    </section>
  </div>
</template>
