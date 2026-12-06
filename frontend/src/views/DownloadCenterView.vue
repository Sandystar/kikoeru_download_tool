<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  Play,
  Square,
  FolderSearch,
  FolderX,
  ChevronDown,
  ChevronUp,
  Trash2,
  FolderOpen,
  CheckSquare,
  Clock,
} from 'lucide-vue-next'
import type { AppConfig, LogEntry, ProgressSnapshot } from '../types/api'

const props = defineProps<{
  config: AppConfig
  progress: ProgressSnapshot
  logs: LogEntry[]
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
  (e: 'clear-logs'): void
  (e: 'pick-directory', currentPath: string, onPicked: (path: string) => void): void
}>()

const { t } = useI18n()

const selectedNames = ref<string[]>([])
const showCustom = ref(false)
const customRootPath = ref('')
const customMode = ref<'playlist' | 'tag'>('playlist')
const customValuesText = ref('')

const rightTab = ref<'logs' | 'dryrun'>('logs')
const logFilter = ref<'all' | 'warn' | 'error'>('all')
const autoScroll = ref(true)
const logContainer = ref<HTMLElement | null>(null)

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

watch(
  () => props.logs.length,
  async () => {
    if (!autoScroll.value || rightTab.value !== 'logs') return
    await nextTick()
    if (logContainer.value) {
      logContainer.value.scrollTop = logContainer.value.scrollHeight
    }
  }
)

watch(
  () => props.progress.dry_run_pending?.length,
  (len) => {
    if (len && len > 0 && !props.progress.running) {
      rightTab.value = 'dryrun'
    }
  }
)

const filteredLogs = computed(() => {
  if (logFilter.value === 'error') {
    return props.logs.filter((l) => l.level === 'error')
  }
  if (logFilter.value === 'warn') {
    return props.logs.filter((l) => l.level === 'warn' || l.level === 'error')
  }
  return props.logs
})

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
  <div class="flex h-full flex-col gap-4">
    <!-- Top Telemetry Card -->
    <section class="panel p-4">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="flex items-center gap-2.5">
          <span
            class="h-2.5 w-2.5 rounded-full"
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
            class="rounded px-2 py-0.5 text-[11px] font-medium"
            style="background: var(--status-warn-soft); color: var(--status-warn)"
          >
            {{ t('download.dryRunBadge') }}
          </span>
          <span v-if="progress.running" class="code-chip">
            {{ formatSpeed(progress.speed_bps) }}
          </span>
        </div>

        <div class="flex flex-wrap items-center gap-2">
          <button
            class="btn text-xs"
            :disabled="progress.running || cleaningIncomplete"
            @click="emit('clean-incomplete')"
          >
            <FolderX class="h-3.5 w-3.5" />
            {{ cleaningIncomplete ? t('download.cleaningIncomplete') : t('download.cleanIncomplete') }}
          </button>
          <button
            class="btn text-xs"
            :disabled="progress.running || scanningLocal"
            @click="emit('scan-local')"
          >
            <FolderSearch class="h-3.5 w-3.5" />
            {{ scanningLocal ? t('download.scanningLocal') : t('download.scanLocal') }}
          </button>
          <button
            v-if="!progress.running"
            class="btn btn-primary text-xs"
            :disabled="selectedNames.length === 0"
            @click="emit('start-batch', selectedNames)"
          >
            <Play class="h-3.5 w-3.5" />
            {{ t('download.startSelected') }}
          </button>
          <button v-else class="btn btn-danger text-xs" @click="emit('stop')">
            <Square class="h-3.5 w-3.5" />
            {{ t('download.stop') }}
          </button>
        </div>
      </div>

      <!-- 3-level progress grid -->
      <div v-if="progress.running || progress.target_total > 0" class="mt-4 grid grid-cols-1 gap-3 md:grid-cols-3">
        <!-- Level 1: Target -->
        <div class="panel-sub p-3">
          <div class="flex items-center justify-between text-xs" style="color: var(--text-secondary)">
            <span>{{ t('download.targetProgress') }}</span>
            <span class="font-mono-num">{{ progress.target_index }} / {{ progress.target_total }}</span>
          </div>
          <div class="mt-1 truncate text-xs font-medium">
            {{ progress.target_name || '--' }}
          </div>
          <div class="mt-2 h-1.5 overflow-hidden rounded-full" style="background: var(--bg-surface-3)">
            <div
              class="h-full rounded-full transition-all duration-300"
              style="background: var(--accent)"
              :style="{ width: `${targetPct}%` }"
            />
          </div>
        </div>

        <!-- Level 2: Work -->
        <div class="panel-sub p-3">
          <div class="flex items-center justify-between text-xs" style="color: var(--text-secondary)">
            <span>{{ t('download.workProgress') }}</span>
            <span class="font-mono-num">{{ progress.work_index }} / {{ progress.work_total }}</span>
          </div>
          <div class="mt-1 flex items-center gap-1.5 truncate text-xs">
            <span v-if="progress.work_code" class="code-chip !py-0 !text-[11px]">{{ progress.work_code }}</span>
            <span class="truncate font-medium" :title="progress.work_title">{{ progress.work_title || '--' }}</span>
          </div>
          <div class="mt-2 h-1.5 overflow-hidden rounded-full" style="background: var(--bg-surface-3)">
            <div
              class="h-full rounded-full transition-all duration-300"
              style="background: var(--accent)"
              :style="{ width: `${workPct}%` }"
            />
          </div>
        </div>

        <!-- Level 3: File -->
        <div class="panel-sub p-3">
          <div class="flex items-center justify-between text-xs" style="color: var(--text-secondary)">
            <span>{{ t('download.fileProgress') }} ({{ progress.file_index }}/{{ progress.file_count }})</span>
            <span class="font-mono-num">
              {{ formatBytes(progress.file_downloaded) }} / {{ formatBytes(progress.file_total) }}
            </span>
          </div>
          <div class="mt-1 truncate text-xs font-medium" :title="progress.file_name">
            {{ progress.file_name || '--' }}
          </div>
          <div class="mt-2 h-1.5 overflow-hidden rounded-full" style="background: var(--bg-surface-3)">
            <div
              class="h-full rounded-full transition-all duration-200"
              style="background: var(--status-ok)"
              :style="{ width: `${filePct}%` }"
            />
          </div>
        </div>
      </div>

      <div v-else class="mt-3 text-xs" style="color: var(--text-muted)">
        {{ t('download.noActiveTask') }}
      </div>

      <!-- Footer summary line -->
      <div
        v-if="progress.local_scan || progress.last_stats || progress.last_error"
        class="mt-3 flex flex-wrap items-center justify-between gap-2 pt-2.5 text-xs"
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
    </section>

    <!-- Bottom Split Area -->
    <div class="grid min-h-0 flex-1 grid-cols-1 gap-4 lg:grid-cols-12">
      <!-- Left Column: Preset Targets + Custom Drawer -->
      <div class="flex min-h-0 flex-col gap-4 lg:col-span-5">
        <section class="panel flex min-h-0 flex-1 flex-col overflow-hidden">
          <div
            class="flex items-center justify-between px-4 py-3"
            style="border-bottom: 1px solid var(--border-hairline)"
          >
            <span class="text-xs font-semibold uppercase tracking-wider" style="color: var(--text-secondary)">
              {{ t('download.presetTargets') }}
            </span>
            <div class="flex items-center gap-2 text-xs">
              <button class="hover:underline" style="color: var(--accent-text)" @click="selectAll">
                {{ t('download.selectAll') }}
              </button>
              <span style="color: var(--text-muted)">/</span>
              <button class="hover:underline" style="color: var(--text-secondary)" @click="selectNone">
                {{ t('download.selectNone') }}
              </button>
            </div>
          </div>

          <div class="flex-1 overflow-y-auto p-3">
            <div
              v-if="config.download.targets.length === 0"
              class="p-6 text-center text-xs"
              style="color: var(--text-muted)"
            >
              {{ t('download.noTargetsHint') }}
            </div>
            <div v-else class="flex flex-col gap-2">
              <button
                v-for="target in config.download.targets"
                :key="target.name"
                type="button"
                class="flex items-start gap-3 rounded-lg p-3 text-left transition-colors"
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
                <CheckSquare
                  class="mt-0.5 h-4 w-4 shrink-0"
                  :style="{
                    color: selectedNames.includes(target.name) ? 'var(--accent)' : 'var(--text-muted)',
                  }"
                />
                <div class="min-w-0 flex-1">
                  <div class="flex items-center justify-between gap-2">
                    <span class="truncate text-sm font-medium">{{ target.name }}</span>
                    <span
                      v-if="target.schedule_enabled"
                      class="inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-[10px] font-medium"
                      style="background: var(--bg-surface-1); color: var(--text-secondary); border: 1px solid var(--border-hairline)"
                    >
                      <Clock class="h-2.5 w-2.5" />
                      {{ t('download.scheduleOn') }}
                    </span>
                  </div>
                  <div class="font-mono-num mt-0.5 truncate text-[11px]" style="color: var(--text-muted)" :title="target.root_path">
                    {{ target.root_path }}
                  </div>
                  <div class="mt-1.5 flex flex-wrap gap-1.5 text-[11px]" style="color: var(--text-secondary)">
                    <span v-if="target.playlist_urls.length > 0" class="code-chip !text-[11px]">
                      {{ t('download.playlistsCount', { n: target.playlist_urls.length }) }}
                    </span>
                    <span v-if="target.tags.length > 0" class="code-chip !text-[11px]">
                      {{ t('download.tagsCount', { n: target.tags.length }) }}
                    </span>
                  </div>
                </div>
              </button>
            </div>
          </div>
        </section>

        <!-- Collapsible Custom One-off Download -->
        <section class="panel overflow-hidden">
          <button
            type="button"
            class="flex w-full items-center justify-between px-4 py-3 text-left"
            @click="showCustom = !showCustom"
          >
            <div>
              <div class="text-xs font-semibold">{{ t('download.customTitle') }}</div>
              <div class="text-[11px]" style="color: var(--text-muted)">{{ t('download.customSubtitle') }}</div>
            </div>
            <ChevronUp v-if="showCustom" class="h-4 w-4" style="color: var(--text-secondary)" />
            <ChevronDown v-else class="h-4 w-4" style="color: var(--text-secondary)" />
          </button>

          <div
            v-if="showCustom"
            class="flex flex-col divide-y divide-[var(--border-hairline)] px-4 pb-4"
            style="border-top: 1px solid var(--border-hairline)"
          >
            <div class="flex flex-col gap-2 py-3 sm:flex-row sm:items-center sm:gap-3">
              <label class="text-xs font-medium sm:w-24 sm:shrink-0" style="color: var(--text-secondary)">
                {{ t('download.customRootPath') }}
              </label>
              <div class="flex min-w-0 flex-1 items-center gap-2">
                <input v-model="customRootPath" class="input-base font-mono-num" placeholder="./downloads/Custom" />
                <button
                  type="button"
                  class="btn shrink-0 text-xs"
                  @click="emit('pick-directory', customRootPath, (p) => (customRootPath = p))"
                >
                  <FolderOpen class="h-3.5 w-3.5" />
                </button>
              </div>
            </div>

            <div class="flex flex-col gap-2 py-3 sm:flex-row sm:items-center sm:gap-3">
              <label class="text-xs font-medium sm:w-24 sm:shrink-0" style="color: var(--text-secondary)">
                {{ t('download.customMode') }}
              </label>
              <div class="grid min-w-0 flex-1 grid-cols-2 gap-2">
                <button
                  type="button"
                  class="btn text-xs"
                  :class="customMode === 'playlist' ? 'btn-primary' : ''"
                  @click="customMode = 'playlist'"
                >
                  {{ t('download.modePlaylist') }}
                </button>
                <button
                  type="button"
                  class="btn text-xs"
                  :class="customMode === 'tag' ? 'btn-primary' : ''"
                  @click="customMode = 'tag'"
                >
                  {{ t('download.modeTag') }}
                </button>
              </div>
            </div>

            <div class="flex flex-col gap-2 py-3 sm:flex-row sm:items-start sm:gap-3">
              <label class="text-xs font-medium sm:w-24 sm:shrink-0 sm:pt-2" style="color: var(--text-secondary)">
                {{ t('download.customValues') }}
              </label>
              <div class="min-w-0 flex-1">
                <textarea
                  v-model="customValuesText"
                  rows="3"
                  class="input-base font-mono-num resize-y"
                  :placeholder="t('download.customValuesPlaceholder')"
                />
              </div>
            </div>

            <div class="pt-3">
              <button
                type="button"
                class="btn btn-primary w-full text-xs"
                :disabled="progress.running"
                @click="submitCustom"
              >
                <Play class="h-3.5 w-3.5" />
                {{ t('download.customStart') }}
              </button>
            </div>
          </div>
        </section>
      </div>

      <!-- Right Column: Live Log Terminal & Dry Run Queue -->
      <section class="panel flex min-h-[340px] flex-col overflow-hidden lg:col-span-7">
        <div
          class="flex flex-wrap items-center justify-between gap-2 px-4 py-2.5"
          style="border-bottom: 1px solid var(--border-hairline)"
        >
          <div class="flex items-center gap-1">
            <button
              class="rounded-md px-2.5 py-1 text-xs font-medium transition-colors"
              :style="
                rightTab === 'logs'
                  ? { background: 'var(--bg-surface-2)', color: 'var(--text-primary)' }
                  : { color: 'var(--text-muted)' }
              "
              @click="rightTab = 'logs'"
            >
              {{ t('download.tabLogs') }} ({{ logs.length }})
            </button>
            <button
              class="rounded-md px-2.5 py-1 text-xs font-medium transition-colors"
              :style="
                rightTab === 'dryrun'
                  ? { background: 'var(--bg-surface-2)', color: 'var(--text-primary)' }
                  : { color: 'var(--text-muted)' }
              "
              @click="rightTab = 'dryrun'"
            >
              {{ t('download.tabDryRun') }}
            </button>
          </div>

          <div v-if="rightTab === 'logs'" class="flex items-center gap-2 text-xs">
            <select v-model="logFilter" class="input-base !w-auto !py-1 !text-xs">
              <option value="all">{{ t('download.logFilterAll') }}</option>
              <option value="warn">{{ t('download.logFilterWarn') }}</option>
              <option value="error">{{ t('download.logFilterError') }}</option>
            </select>
            <label class="flex cursor-pointer items-center gap-1 text-xs" style="color: var(--text-secondary)">
              <input v-model="autoScroll" type="checkbox" class="accent-[var(--accent)]" />
              {{ t('download.autoScroll') }}
            </label>
            <button class="btn !px-2 !py-1 text-xs" @click="emit('clear-logs')">
              <Trash2 class="h-3.5 w-3.5" />
              {{ t('download.clearLogs') }}
            </button>
          </div>
        </div>

        <!-- Live Logs -->
        <div
          v-if="rightTab === 'logs'"
          ref="logContainer"
          class="font-mono-num flex-1 overflow-y-auto p-3 text-xs leading-relaxed"
          style="background-color: var(--bg-ground)"
        >
          <div v-if="filteredLogs.length === 0" class="py-10 text-center" style="color: var(--text-muted)">
            {{ t('download.noLogs') }}
          </div>
          <div
            v-for="(entry, idx) in filteredLogs"
            :key="idx"
            class="flex gap-2.5 py-0.5"
          >
            <span class="shrink-0" style="color: var(--text-muted)">{{ entry.time }}</span>
            <span
              class="w-11 shrink-0 uppercase"
              :style="{
                color:
                  entry.level === 'error'
                    ? 'var(--status-err)'
                    : entry.level === 'warn'
                      ? 'var(--status-warn)'
                      : 'var(--accent-text)',
              }"
            >
              {{ entry.level }}
            </span>
            <span class="break-all" style="color: var(--text-primary)">{{ entry.message }}</span>
          </div>
        </div>

        <!-- Dry Run Queue -->
        <div v-else class="flex-1 overflow-y-auto p-4">
          <div
            v-if="!progress.dry_run_pending || progress.dry_run_pending.length === 0"
            class="py-10 text-center text-xs"
            style="color: var(--text-muted)"
          >
            {{ t('download.noDryRunData') }}
          </div>
          <div v-else class="flex flex-col gap-3">
            <div v-for="group in progress.dry_run_pending" :key="group.target_index" class="panel-sub p-3">
              <div class="flex items-center justify-between">
                <span class="text-xs font-semibold">{{ group.target_name }}</span>
                <span class="code-chip !text-[11px]">
                  {{ t('download.dryRunPendingCount', { n: group.codes.length }) }}
                </span>
              </div>
              <div class="font-mono-num mt-0.5 text-[11px]" style="color: var(--text-muted)">
                {{ group.root_path }}
              </div>
              <div class="mt-2 flex flex-wrap gap-1.5">
                <span v-for="code in group.codes" :key="code" class="code-chip !text-[11px]">
                  {{ code }}
                </span>
              </div>
            </div>
          </div>
        </div>
      </section>
    </div>
  </div>
</template>
