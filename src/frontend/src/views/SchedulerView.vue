<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Clock, Play, Save, CheckCircle2, AlertCircle } from 'lucide-vue-next'
import { api } from '../api/client'
import type { AppConfig, SchedulerStatus } from '../types/api'
import MainCard from '../components/MainCard.vue'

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

function selectAllTargets() {
  draft.value.download.targets.forEach((t) => {
    t.schedule_enabled = true
  })
}

function deselectAllTargets() {
  draft.value.download.targets.forEach((t) => {
    t.schedule_enabled = false
  })
}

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
    case 'success':
      return t('scheduler.resultOk')
    case 'skipped':
      return t('scheduler.resultSkipped')
    case 'failed':
      return t('scheduler.resultError')
    case 'cancelled':
      return t('scheduler.resultCancelled')
    default:
      return result
  }
}
</script>

<template>
  <div class="flex flex-col gap-5">
    <!-- Status Summary Row with Exact Height and Horizontal Baseline Alignment -->
    <div class="grid grid-cols-1 gap-5 md:grid-cols-2 items-stretch">
      <MainCard :title="t('scheduler.nextRun')" class="h-full flex flex-col">
        <template #secondary>
          <div class="flex h-7 items-center">
            <Clock class="h-5 w-5" style="color: var(--accent-text)" />
          </div>
        </template>
        <div class="flex h-full flex-col justify-between">
          <div class="flex min-h-[68px] flex-1 flex-col justify-center">
            <div class="font-mono-num text-xl font-bold tracking-tight" style="color: var(--text-heading)">
              {{ schedulerStatus.next_run_at ? formatDateTime(schedulerStatus.next_run_at) : t('scheduler.notScheduled') }}
            </div>
          </div>
          <div
            class="mt-4 flex h-9 items-center justify-between border-t pt-3 text-sm"
            style="border-color: var(--border-hairline); color: var(--text-secondary)"
          >
            <span>{{ t('scheduler.cronExpr') }}</span>
            <span class="font-mono-num font-semibold">{{ schedulerStatus.cron_spec || '--' }}</span>
          </div>
        </div>
      </MainCard>

      <MainCard :title="t('scheduler.lastRun')" class="h-full flex flex-col">
        <template #secondary>
          <div class="flex h-7 items-center">
            <span
              v-if="schedulerStatus.last_result"
              class="chip font-semibold"
              :style="{
                background:
                  schedulerStatus.last_result === 'success'
                    ? 'var(--status-ok-soft)'
                    : schedulerStatus.last_result === 'failed'
                      ? 'var(--status-err-soft)'
                      : 'var(--status-warn-soft)',
                color:
                  schedulerStatus.last_result === 'success'
                    ? 'var(--status-ok)'
                    : schedulerStatus.last_result === 'failed'
                      ? 'var(--status-err)'
                      : 'var(--status-warn)',
              }"
            >
              {{ resultLabel(schedulerStatus.last_result) }}
            </span>
          </div>
        </template>
        <div class="flex h-full flex-col justify-between">
          <div class="flex min-h-[68px] flex-1 flex-col justify-center">
            <div class="font-mono-num text-xl font-bold tracking-tight" style="color: var(--text-heading)">
              {{ schedulerStatus.last_run_at ? formatDateTime(schedulerStatus.last_run_at) : t('scheduler.neverRun') }}
            </div>
          </div>
          <div
            class="mt-4 flex h-9 items-center justify-between truncate border-t pt-3 text-sm"
            style="border-color: var(--border-hairline); color: var(--text-secondary)"
          >
            <span class="truncate">{{ schedulerStatus.last_summary || '--' }}</span>
          </div>
        </div>
      </MainCard>
    </div>

    <!-- Configuration & Target Participation Grid (50% / 50%) -->
    <div class="grid grid-cols-1 gap-5 xl:grid-cols-2 items-stretch">
      <!-- Left Config Card -->
      <MainCard :title="t('scheduler.title')" class="h-full flex flex-col">
        <template #secondary>
          <div class="flex items-center gap-2.5">
            <button class="btn btn-outlined text-sm h-[38px]" @click="emit('trigger-now')">
              <Play class="h-4 w-4" />
              {{ t('scheduler.triggerNow') }}
            </button>
            <button class="btn btn-primary text-sm h-[38px]" :disabled="saving" @click="emit('save-config', draft)">
              <Save class="h-4 w-4" />
              {{ saving ? t('settings.saving') : t('scheduler.saveSchedule') }}
            </button>
          </div>
        </template>

        <div class="flex flex-col gap-4 pt-2">
          <!-- Master Toggle -->
          <div class="flex items-center justify-between gap-4 min-h-[42px] panel-sub px-4 rounded-xl">
            <label class="text-sm font-semibold cursor-pointer" style="color: var(--text-heading)">
              {{ t('scheduler.enableLabel') }}
            </label>
            <input
              v-model="draft.scheduler.enabled"
              type="checkbox"
              class="h-5 w-5 shrink-0 cursor-pointer rounded accent-[var(--accent)]"
            />
          </div>

          <!-- Mode Selector -->
          <div class="flex items-center gap-3 min-h-[42px]">
            <label class="w-36 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('scheduler.mode') }}
            </label>
            <div class="grid grid-cols-3 gap-3 flex-1 min-w-0">
              <button
                type="button"
                class="btn text-sm font-medium h-[38px]"
                :class="draft.scheduler.mode === 'interval' ? 'btn-primary' : 'btn-outlined'"
                @click="draft.scheduler.mode = 'interval'"
              >
                {{ t('scheduler.modeInterval') }}
              </button>
              <button
                type="button"
                class="btn text-sm font-medium h-[38px]"
                :class="draft.scheduler.mode === 'daily' ? 'btn-primary' : 'btn-outlined'"
                @click="draft.scheduler.mode = 'daily'"
              >
                {{ t('scheduler.modeDaily') }}
              </button>
              <button
                type="button"
                class="btn text-sm font-medium h-[38px]"
                :class="draft.scheduler.mode === 'cron' ? 'btn-primary' : 'btn-outlined'"
                @click="draft.scheduler.mode = 'cron'"
              >
                {{ t('scheduler.modeCron') }}
              </button>
            </div>
          </div>

          <!-- Mode-specific Input -->
          <div v-if="draft.scheduler.mode === 'interval'" class="flex items-center gap-3 min-h-[42px]">
            <label class="w-36 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('scheduler.intervalMinutes') }}
            </label>
            <input
              v-model.number="draft.scheduler.interval_minutes"
              type="number"
              min="5"
              class="input-base font-mono-num flex-1 min-w-0 h-[38px]"
            />
          </div>

          <div v-else-if="draft.scheduler.mode === 'daily'" class="flex items-center gap-3 min-h-[42px]">
            <label class="w-36 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('scheduler.dailyTime') }}
            </label>
            <input v-model="draft.scheduler.daily_time" type="time" class="input-base font-mono-num flex-1 min-w-0 h-[38px]" />
          </div>

          <div v-else class="flex flex-col gap-3">
            <div class="flex items-center gap-3 min-h-[42px]">
              <label class="w-36 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
                {{ t('scheduler.cronExpr') }}
              </label>
              <input
                v-model="draft.scheduler.cron_expression"
                class="input-base font-mono-num h-[38px] flex-1 min-w-0"
                placeholder="0 3 * * *"
              />
              <button type="button" class="btn btn-outlined shrink-0 text-sm h-[38px]" @click="validateCron">
                {{ t('scheduler.validateCron') }}
              </button>
            </div>
            <div v-if="cronCheckMsg" class="flex items-center gap-2 text-sm font-medium pl-36" style="color: var(--status-ok)">
              <CheckCircle2 class="h-4 w-4 shrink-0" />
              {{ cronCheckMsg }}
            </div>
            <div v-if="cronCheckErr" class="flex items-center gap-2 text-sm font-medium pl-36" style="color: var(--status-err)">
              <AlertCircle class="h-4 w-4 shrink-0" />
              {{ cronCheckErr }}
            </div>
          </div>
        </div>
      </MainCard>

      <!-- Target Participation Card -->
      <MainCard :title="t('scheduler.targetsTitle')" class="h-full flex flex-col">
        <template #secondary>
          <div class="flex items-center gap-2 text-sm font-medium">
            <button class="hover:underline" style="color: var(--accent-text)" @click="selectAllTargets">
              {{ t('scheduler.selectAll') }}
            </button>
            <span style="color: var(--text-muted)">/</span>
            <button class="hover:underline" style="color: var(--text-secondary)" @click="deselectAllTargets">
              {{ t('scheduler.deselectAll') }}
            </button>
          </div>
        </template>

        <div class="flex flex-col gap-3 pt-2 flex-1 overflow-y-auto">
          <div
            v-for="target in draft.download.targets"
            :key="target.name"
            class="panel-sub flex items-center justify-between gap-3 p-4 min-h-[42px]"
          >
            <div class="min-w-0">
              <div class="text-sm font-semibold" style="color: var(--text-heading)">{{ target.name }}</div>
              <div class="font-mono-num mt-0.5 truncate text-xs" style="color: var(--text-muted)">
                {{ target.root_path }}
              </div>
            </div>
            <input
              v-model="target.schedule_enabled"
              type="checkbox"
              class="h-5 w-5 shrink-0 cursor-pointer rounded accent-[var(--accent)]"
            />
          </div>
        </div>
      </MainCard>
    </div>
  </div>
</template>
