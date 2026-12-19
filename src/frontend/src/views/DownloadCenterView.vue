<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  Play,
  Square,
  FolderSearch,
  FolderX,
  FolderOpen,
  Clock,
} from 'lucide-vue-next'
import type { AppConfig, ProgressSnapshot } from '../types/api'
import MainCard from '../components/MainCard.vue'

const props = defineProps<{
  config: AppConfig
  progress: ProgressSnapshot
  scanningLocal: boolean
  cleaningIncomplete: boolean
}>()

const emit = defineEmits<{
  (e: 'start-batch', names: string[]): void
  (
    e: 'start-custom',
    payload: { root_path: string; mode: 'playlist' | 'tag'; values: string[] }
  ): void
  (e: 'stop'): void
  (e: 'scan-local'): void
  (e: 'clean-incomplete'): void
  (e: 'pick-directory', currentPath: string, onPicked: (path: string) => void): void
}>()

const { t } = useI18n()

const selectedNames = ref<string[]>([])
const customRootPath = ref('')
const customMode = ref<'playlist' | 'tag'>('playlist')
const customValuesText = ref('')

watch(
  () => props.config.download.targets,
  (targets) => {
    const valid = new Set(targets.map((x) => x.name))
    const kept = selectedNames.value.filter((n) => valid.has(n))
    if (kept.length === 0 && targets.length > 0) {
      selectedNames.value = targets.map((x) => x.name)
    } else {
      selectedNames.value = kept
    }
  },
  { immediate: true, deep: true }
)

const targetPct = computed(() => {
  if (!props.progress.target_total) return 0
  return Math.min(100, Math.round((props.progress.target_index / props.progress.target_total) * 100))
})

const workPct = computed(() => {
  if (!props.progress.work_total) return 0
  return Math.min(100, Math.round((props.progress.work_index / props.progress.work_total) * 100))
})

const filePct = computed(() => {
  if (!props.progress.file_total || props.progress.file_total <= 0) return 0
  return Math.min(100, Math.round((props.progress.file_downloaded / props.progress.file_total) * 100))
})

function toggleTarget(name: string) {
  const idx = selectedNames.value.indexOf(name)
  if (idx >= 0) {
    selectedNames.value.splice(idx, 1)
  } else {
    selectedNames.value.push(name)
  }
}

function selectAll() {
  selectedNames.value = props.config.download.targets.map((x) => x.name)
}

function selectNone() {
  selectedNames.value = []
}

function submitCustom() {
  const values = customValuesText.value
    .split(/\r?\n/)
    .map((s) => s.trim())
    .filter(Boolean)
  emit('start-custom', {
    root_path: customRootPath.value.trim(),
    mode: customMode.value,
    values,
  })
}

function formatBytes(bytes: number | null | undefined): string {
  if (bytes === null || bytes === undefined || bytes < 0) return '--'
  if (bytes < 1024) return `${bytes} B`
  const units = ['KB', 'MB', 'GB', 'TB']
  let val = bytes / 1024
  let i = 0
  while (val >= 1024 && i < units.length - 1) {
    val /= 1024
    i++
  }
  return `${val.toFixed(1)} ${units[i]}`
}

function formatSpeed(bps: number): string {
  if (!bps || bps <= 0) return '0.0 KB/s'
  return `${formatBytes(bps)}/s`
}
</script>

<template>
  <div class="flex h-full flex-col gap-5">
    <!-- Top Compact Progress / Telemetry Card -->
    <MainCard>
      <div class="flex flex-wrap items-center justify-between gap-3 pb-4" style="border-bottom: 1px solid var(--border-hairline)">
        <div class="flex items-center gap-3">
          <span
            class="h-3 w-3 rounded-full"
            :style="{
              backgroundColor: progress.running
                ? progress.dry_run
                  ? 'var(--status-warn)'
                  : 'var(--status-ok)'
                : progress.last_ok === false
                  ? 'var(--status-err)'
                  : 'var(--text-muted)',
            }"
          />
          <span class="text-sm font-semibold tracking-tight">
            {{
              progress.running
                ? progress.dry_run
                  ? t('status.dryRun')
                  : t('status.running')
                : progress.last_cancelled
                  ? t('status.cancelled')
                  : progress.last_ok === true
                    ? t('status.completed')
                    : progress.last_ok === false
                      ? t('status.failed')
                      : t('status.idle')
            }}
          </span>
          <span
            v-if="config.download.dry_run"
            class="chip"
            style="background: var(--status-warn-soft); color: var(--status-warn); border-color: rgba(217, 119, 6, 0.28)"
          >
            {{ t('download.dryRunBadge') }}
          </span>
          <span v-if="progress.running" class="code-chip">
            {{ formatSpeed(progress.speed_bps) }}
          </span>
        </div>
      </div>

      <!-- 3-level progress grid -->
      <div v-if="progress.running || progress.target_total > 0" class="mt-4 grid grid-cols-1 gap-4 md:grid-cols-3">
        <!-- Level 1: Target -->
        <div class="panel-sub p-4">
          <div class="flex items-center justify-between text-xs font-medium" style="color: var(--text-secondary)">
            <span>{{ t('download.targetProgress') }}</span>
            <span class="font-mono-num">{{ progress.target_index }} / {{ progress.target_total }}</span>
          </div>
          <div class="mt-1.5 truncate text-sm font-semibold" style="color: var(--text-primary)">
            {{ progress.target_name || '--' }}
          </div>
          <div class="mt-3 h-2 overflow-hidden rounded-full" style="background: var(--bg-surface-3)">
            <div
              class="h-full rounded-full transition-all duration-300"
              style="background: var(--accent)"
              :style="{ width: `${targetPct}%` }"
            />
          </div>
        </div>

        <!-- Level 2: Work -->
        <div class="panel-sub p-4">
          <div class="flex items-center justify-between text-xs font-medium" style="color: var(--text-secondary)">
            <span>{{ t('download.workProgress') }}</span>
            <span class="font-mono-num">{{ progress.work_index }} / {{ progress.work_total }}</span>
          </div>
          <div class="mt-1.5 flex items-center gap-2 truncate text-sm">
            <span v-if="progress.work_code" class="code-chip !py-0.5 !text-xs">{{ progress.work_code }}</span>
            <span
              class="truncate font-semibold"
              style="color: var(--text-primary)"
              :title="progress.work_title"
            >
              {{ progress.work_title || '--' }}
            </span>
          </div>
          <div class="mt-3 h-2 overflow-hidden rounded-full" style="background: var(--bg-surface-3)">
            <div
              class="h-full rounded-full transition-all duration-300"
              style="background: var(--accent)"
              :style="{ width: `${workPct}%` }"
            />
          </div>
        </div>

        <!-- Level 3: File -->
        <div class="panel-sub p-4">
          <div class="flex items-center justify-between text-xs font-medium" style="color: var(--text-secondary)">
            <span>{{ t('download.fileProgress') }} ({{ progress.file_index }}/{{ progress.file_count }})</span>
            <span class="font-mono-num">
              {{ formatBytes(progress.file_downloaded) }} / {{ formatBytes(progress.file_total) }}
            </span>
          </div>
          <div class="mt-1.5 truncate text-sm font-semibold" style="color: var(--text-primary)" :title="progress.file_name">
            {{ progress.file_name || '--' }}
          </div>
          <div class="mt-3 h-2 overflow-hidden rounded-full" style="background: var(--bg-surface-3)">
            <div
              class="h-full rounded-full transition-all duration-200"
              style="background: var(--status-ok)"
              :style="{ width: `${filePct}%` }"
            />
          </div>
        </div>
      </div>

      <div v-else class="mt-4 text-sm" style="color: var(--text-muted)">
        {{ t('download.noActiveTask') }}
      </div>

      <!-- Footer summary line -->
      <div
        v-if="progress.local_scan || progress.last_stats || progress.last_error"
        class="mt-4 flex flex-wrap items-center justify-between gap-3 pt-3 text-sm"
        style="border-top: 1px solid var(--border-hairline); color: var(--text-secondary)"
      >
        <div v-if="progress.local_scan" class="font-mono-num">
          {{
            t('download.localScanSummary', {
              dirs: progress.local_scan.scanned_dirs,
              found: progress.local_scan.local_found,
              added: progress.local_scan.newly_archived,
              total: progress.local_scan.total_archived,
            })
          }}
        </div>
        <div v-if="progress.last_stats" class="font-mono-num">
          {{
            t('download.statsSummary', {
              downloaded: progress.last_stats.downloaded,
              skipped: progress.last_stats.skipped,
              failed: progress.last_stats.failed,
              elapsed: progress.last_stats.elapsed_seconds,
            })
          }}
        </div>
        <div v-if="progress.last_error" style="color: var(--status-err)">
          {{ progress.last_error }}
        </div>
      </div>
    </MainCard>

    <!-- Bottom Balanced 2-Column Grid (50% / 50%) -->
    <div class="grid min-h-0 flex-1 grid-cols-1 gap-5 xl:grid-cols-2 items-stretch">
      <!-- Left Column: Preset Targets Card -->
      <MainCard :title="t('download.presetTargets')" :no-padding="true" class="h-full flex flex-col justify-between">
        <template #secondary>
          <div class="flex flex-wrap items-center gap-2.5">
            <button
              class="btn btn-outlined text-sm h-[38px]"
              :disabled="progress.running || cleaningIncomplete"
              @click="emit('clean-incomplete')"
            >
              <FolderX class="h-4 w-4" />
              {{ cleaningIncomplete ? t('download.cleaningIncomplete') : t('download.cleanIncomplete') }}
            </button>
            <button
              class="btn btn-outlined text-sm h-[38px]"
              :disabled="progress.running || scanningLocal"
              @click="emit('scan-local')"
            >
              <FolderSearch class="h-4 w-4" />
              {{ scanningLocal ? t('download.scanningLocal') : t('download.scanLocal') }}
            </button>
            <button
              class="btn btn-outlined text-sm h-[38px]"
              @click="selectedNames.length === config.download.targets.length ? selectNone() : selectAll()"
            >
              {{ selectedNames.length === config.download.targets.length ? t('download.selectNone') : t('download.selectAll') }}
            </button>
            <button
              v-if="!progress.running"
              class="btn btn-primary text-sm h-[38px]"
              :disabled="selectedNames.length === 0"
              @click="emit('start-batch', selectedNames)"
            >
              <Play class="h-4 w-4" />
              {{ t('download.startSelected') }}
            </button>
            <button v-else class="btn btn-danger text-sm h-[38px]" @click="emit('stop')">
              <Square class="h-4 w-4" />
              {{ t('download.stop') }}
            </button>
          </div>
        </template>

        <div class="flex-1 overflow-y-auto p-5">
          <div
            v-if="config.download.targets.length === 0"
            class="p-8 text-center text-sm"
            style="color: var(--text-muted)"
          >
            {{ t('download.noTargetsHint') }}
          </div>
          <div v-else class="flex flex-col gap-3">
            <button
              v-for="target in config.download.targets"
              :key="target.name"
              type="button"
              class="flex items-center justify-between gap-3 rounded-xl p-4 text-left transition-colors min-h-[42px]"
              :style="{
                backgroundColor: selectedNames.includes(target.name)
                  ? 'var(--accent-soft)'
                  : 'var(--bg-surface-2)',
                border: selectedNames.includes(target.name)
                  ? '1px solid var(--accent)'
                  : '1px solid var(--border-hairline)',
              }"
              @click="toggleTarget(target.name)"
            >
              <div class="min-w-0 flex-1">
                <div class="flex items-center justify-between gap-2">
                  <span class="truncate text-sm font-semibold" style="color: var(--text-heading)">{{ target.name }}</span>
                  <span
                    class="chip shrink-0"
                    :style="{
                      background: target.schedule_enabled ? 'var(--status-ok-soft)' : 'var(--bg-surface-1)',
                      color: target.schedule_enabled ? 'var(--status-ok)' : 'var(--text-muted)',
                    }"
                  >
                    <Clock class="h-3 w-3" />
                    {{ target.schedule_enabled ? t('download.scheduleOn') : t('download.scheduleOff') }}
                  </span>
                </div>
                <div class="font-mono-num mt-1 truncate text-xs" style="color: var(--text-muted)" :title="target.root_path">
                  {{ target.root_path }}
                </div>
              </div>
            </button>
          </div>
        </div>
      </MainCard>

      <!-- Right Column: Custom Download Card -->
      <MainCard :title="t('download.customTitle')" class="h-full flex flex-col justify-between">
        <div class="flex flex-col gap-4 pt-2">
          <!-- Save Path -->
          <div class="flex items-center gap-3 min-h-[42px]">
            <label class="w-36 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('download.customRootPath') }}
            </label>
            <input v-model="customRootPath" class="input-base flex-1 min-w-0 font-mono-num h-[38px]" placeholder="./downloads/Custom" />
            <button
              type="button"
              class="btn btn-outlined shrink-0 h-[38px] px-3"
              @click="emit('pick-directory', customRootPath, (p) => (customRootPath = p))"
            >
              <FolderOpen class="h-4 w-4" />
            </button>
          </div>

          <!-- Download Mode -->
          <div class="flex items-center gap-3 min-h-[42px]">
            <label class="w-36 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('download.customMode') }}
            </label>
            <div class="grid grid-cols-2 gap-3 flex-1 min-w-0">
              <button
                type="button"
                class="btn h-[38px]"
                :class="customMode === 'playlist' ? 'btn-primary' : 'btn-outlined'"
                @click="customMode = 'playlist'"
              >
                {{ t('download.modePlaylist') }}
              </button>
              <button
                type="button"
                class="btn h-[38px]"
                :class="customMode === 'tag' ? 'btn-primary' : 'btn-outlined'"
                @click="customMode = 'tag'"
              >
                {{ t('download.modeTag') }}
              </button>
            </div>
          </div>

          <!-- Values -->
          <div class="flex items-start gap-3 min-h-[42px]">
            <label class="w-36 shrink-0 text-sm font-medium pt-2" style="color: var(--text-secondary)">
              {{ t('download.customValues') }}
            </label>
            <textarea
              v-model="customValuesText"
              rows="4"
              class="input-base flex-1 min-w-0 font-mono-num resize-y"
              :placeholder="t('download.customValuesPlaceholder')"
            />
          </div>

          <div class="pt-2">
            <button
              type="button"
              class="btn btn-primary w-full text-sm font-semibold h-[38px]"
              :disabled="progress.running"
              @click="submitCustom"
            >
              <Play class="h-4 w-4" />
              {{ t('download.customStart') }}
            </button>
          </div>
        </div>
      </MainCard>
    </div>
  </div>
</template>
