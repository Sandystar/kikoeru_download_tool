<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  Download,
  Clock,
  SlidersHorizontal,
  Settings2,
  AudioLines,
  CheckCircle2,
  AlertCircle,
} from 'lucide-vue-next'
import { api, isDesktopMode, subscribeEvents } from './api/client'
import { setAppLocale } from './i18n'
import type {
  AppConfig,
  LogEntry,
  ProgressSnapshot,
  SchedulerStatus,
  SystemInfo,
} from './types/api'
import DownloadCenterView from './views/DownloadCenterView.vue'
import SchedulerView from './views/SchedulerView.vue'
import SettingsView from './views/SettingsView.vue'
import SystemView from './views/SystemView.vue'
import DirectoryBrowserModal from './components/DirectoryBrowserModal.vue'

const { t } = useI18n()

type NavKey = 'download' | 'scheduler' | 'settings' | 'system'
const activeNav = ref<NavKey>('download')

const systemInfo = ref<SystemInfo>({
  app_name: 'kikoeru_download_tool',
  display_name: '音声作品下载工具',
  version: '2.0.0',
  mode: isDesktopMode() ? 'desktop' : 'server',
  os: '',
  arch: '',
  data_dir: '',
  config_path: '',
  logs_dir: '',
})

const config = ref<AppConfig>({
  language: 'zh-CN',
  theme: 'dark',
  log_level: 'info',
  log_retention_days: 7,
  proxy: {
    enabled: false,
    url: 'http://127.0.0.1:7890',
  },
  asmr: {
    api_base_url: '',
    username: '',
    password: '',
    page_size: 100,
    request_timeout_seconds: 30,
    tracks_version: 2,
    endpoints: {
      login: '',
      playlists: '',
      playlist_works: '',
      work_info: '',
      tracks: '',
      search: '',
    },
  },
  download: {
    path_template: '{year}/{code}',
    unknown_year_folder: 'unknown-year',
    archive_path: './data/downloaded_archive.txt',
    scan_local_before_download: true,
    overwrite_existing: false,
    save_metadata_json: true,
    file_timeout_seconds: 120,
    chunk_size_bytes: 1048576,
    append_archive_on_success: true,
    stop_on_error: false,
    dry_run: false,
    targets: [],
  },
  scheduler: {
    enabled: false,
    mode: 'interval',
    interval_minutes: 360,
    daily_time: '03:00',
    cron_expression: '0 3 * * *',
  },
})

const progress = ref<ProgressSnapshot>({
  running: false,
  dry_run: false,
  trigger: '',
  target_index: 0,
  target_total: 0,
  target_name: '',
  target_found: 0,
  target_pending: 0,
  target_skipped: 0,
  work_index: 0,
  work_total: 0,
  work_code: '',
  work_title: '',
  work_release: '',
  file_index: 0,
  file_count: 0,
  file_name: '',
  file_downloaded: 0,
  file_total: null,
  speed_bps: 0,
  last_stats: null,
  last_ok: null,
  last_cancelled: false,
  last_error: '',
  dry_run_pending: [],
  local_scan: null,
})

const logs = ref<LogEntry[]>([])
const schedulerStatus = ref<SchedulerStatus>({
  enabled: false,
  mode: 'interval',
  cron_spec: '',
  next_run_at: '',
  last_run_at: '',
  last_result: '',
  last_summary: '',
  config_error: '',
})

const saving = ref(false)
const scanningLocal = ref(false)
const cleaningIncomplete = ref(false)
const toast = ref<{ ok: boolean; text: string } | null>(null)
let toastTimer: number | null = null

// Directory picker modal state (Web / Docker mode)
const dirModalOpen = ref(false)
const dirModalInitial = ref('')
let dirModalCallback: ((path: string) => void) | null = null

let unsubscribe: (() => void) | null = null

function showToast(ok: boolean, text: string) {
  toast.value = { ok, text }
  if (toastTimer !== null) window.clearTimeout(toastTimer)
  toastTimer = window.setTimeout(() => {
    toast.value = null
  }, 3500)
}

function applyTheme(theme: AppConfig['theme']) {
  const prefersDark = window.matchMedia('(prefers-color-scheme: dark)').matches
  const isDark = theme === 'dark' || (theme === 'system' && prefersDark)
  document.documentElement.classList.toggle('dark', isDark)
}

function handleBackendEvent(ev: Record<string, unknown>) {
  const type = String(ev.type || '')
  if (type === 'log') {
    const now = new Date()
    const timeStr =
      typeof ev.time === 'string' && ev.time
        ? ev.time
        : now.toTimeString().slice(0, 8)
    logs.value.push({
      time: timeStr,
      level: String(ev.level || 'info'),
      message: String(ev.message || ''),
    })
    if (logs.value.length > 500) {
      logs.value.splice(0, logs.value.length - 500)
    }
    return
  }

  if (type === 'scheduler_updated' && ev.scheduler) {
    schedulerStatus.value = ev.scheduler as SchedulerStatus
    return
  }

  if (type === 'local_scan_done') {
    progress.value.local_scan = {
      scanned_dirs: Number(ev.scanned_dirs || 0),
      local_found: Number(ev.local_found || 0),
      newly_archived: Number(ev.newly_archived || 0),
      total_archived: Number(ev.total_archived || 0),
      scanned_at: new Date().toISOString(),
    }
    return
  }

  if (type === 'session_start') {
    progress.value.running = true
    progress.value.dry_run = Boolean(ev.dry_run)
    progress.value.target_total = Number(ev.total_targets || 0)
    progress.value.target_index = 0
    progress.value.last_error = ''
    progress.value.last_cancelled = false
    progress.value.dry_run_pending = []
    return
  }

  if (type === 'target_start') {
    progress.value.target_index = Number(ev.index || 0)
    progress.value.target_total = Number(ev.total || 0)
    progress.value.target_name = String(ev.name || '')
    progress.value.work_index = 0
    progress.value.work_total = 0
    progress.value.work_code = ''
    progress.value.work_title = ''
    progress.value.file_index = 0
    progress.value.file_count = 0
    progress.value.file_name = ''
    progress.value.file_downloaded = 0
    progress.value.file_total = null
    progress.value.speed_bps = 0
    return
  }

  if (type === 'work_start') {
    progress.value.work_index = Number(ev.index || 0)
    progress.value.work_total = Number(ev.total || 0)
    progress.value.work_code = String(ev.code || '')
    progress.value.work_title = String(ev.title || '')
    progress.value.work_release = String(ev.release_date || '')
    progress.value.file_index = 0
    progress.value.file_count = 0
    progress.value.file_name = ''
    progress.value.file_downloaded = 0
    progress.value.file_total = null
    return
  }

  if (type === 'work_files') {
    progress.value.file_count = Number(ev.count || 0)
    return
  }

  if (type === 'file_start' || type === 'file_progress' || type === 'file_skip' || type === 'file_done') {
    progress.value.file_index = Number(ev.index || 0)
    progress.value.file_count = Number(ev.count || 0)
    progress.value.file_name = String(ev.name || '')
    progress.value.file_downloaded = Number(ev.downloaded_bytes || 0)
    progress.value.file_total = ev.total_bytes === null || ev.total_bytes === undefined ? null : Number(ev.total_bytes)
    progress.value.speed_bps = Number(ev.speed_bps || 0)
    return
  }

  if (type === 'session_done') {
    progress.value.running = false
    progress.value.speed_bps = 0
    progress.value.last_ok = Boolean(ev.ok)
    progress.value.last_cancelled = Boolean(ev.cancelled)
    progress.value.last_error = String(ev.error || '')
    progress.value.last_stats = (ev.stats as ProgressSnapshot['last_stats']) || null
    progress.value.dry_run_pending = (ev.dry_run_pending as ProgressSnapshot['dry_run_pending']) || []
  }
}

async function bootstrap() {
  try {
    const [info, cfg, status] = await Promise.all([
      api.getSystemInfo(),
      api.getConfig(),
      api.getStatus(),
    ])
    systemInfo.value = info
    config.value = cfg
    progress.value = status.progress
    logs.value = status.logs || []
    schedulerStatus.value = status.scheduler
    setAppLocale(cfg.language)
    applyTheme(cfg.theme)
  } catch (err) {
    showToast(false, err instanceof Error ? err.message : String(err))
  }
}

async function handleSaveConfig(next: AppConfig) {
  saving.value = true
  try {
    const saved = await api.updateConfig(next)
    config.value = saved
    setAppLocale(saved.language)
    applyTheme(saved.theme)
    schedulerStatus.value = await api.getSchedulerStatus()
    showToast(true, t('settings.saved'))
  } catch (err) {
    showToast(false, err instanceof Error ? err.message : String(err))
  } finally {
    saving.value = false
  }
}

async function handleStartBatch(names: string[]) {
  try {
    const res = await api.startBatch(names)
    if (!res.ok) showToast(false, res.error || 'Failed')
  } catch (err) {
    showToast(false, err instanceof Error ? err.message : String(err))
  }
}

async function handleStartCustom(payload: { root_path: string; mode: 'playlist' | 'tag'; values: string[] }) {
  try {
    const res = await api.startCustom(payload)
    if (!res.ok) showToast(false, res.error || 'Failed')
  } catch (err) {
    showToast(false, err instanceof Error ? err.message : String(err))
  }
}

async function handleStop() {
  try {
    const res = await api.stopDownload()
    if (!res.ok) showToast(false, res.error || 'Failed')
  } catch (err) {
    showToast(false, err instanceof Error ? err.message : String(err))
  }
}

async function handleScanLocal() {
  scanningLocal.value = true
  try {
    const summary = await api.scanLocalNow()
    progress.value.local_scan = summary
    showToast(
      true,
      t('download.localScanSummary', {
        dirs: summary.scanned_dirs,
        found: summary.local_found,
        added: summary.newly_archived,
        total: summary.total_archived,
      })
    )
  } catch (err) {
    showToast(false, err instanceof Error ? err.message : String(err))
  } finally {
    scanningLocal.value = false
  }
}

async function handleCleanIncomplete() {
  cleaningIncomplete.value = true
  try {
    const res = await api.cleanIncompleteNow()
    if (res.removed_dirs.length === 0) {
      showToast(true, t('download.cleanIncompleteNone'))
    } else {
      showToast(
        true,
        t('download.cleanIncompleteDone', {
          dirs: res.removed_dirs.length,
          removed: res.archive_removed,
        })
      )
    }
  } catch (err) {
    showToast(false, err instanceof Error ? err.message : String(err))
  } finally {
    cleaningIncomplete.value = false
  }
}

async function handleClearLogs() {
  await api.clearLogs()
  logs.value = []
}

async function handleTriggerScheduledNow() {
  try {
    const res = await api.triggerScheduledNow()
    if (res.ok) {
      activeNav.value = 'download'
    } else {
      showToast(false, res.error || 'Failed')
    }
  } catch (err) {
    showToast(false, err instanceof Error ? err.message : String(err))
  }
}

async function handlePickDirectory(currentPath: string, onPicked: (path: string) => void) {
  if (isDesktopMode()) {
    try {
      const selected = await api.chooseDirectory()
      if (selected) onPicked(selected)
    } catch (err) {
      showToast(false, err instanceof Error ? err.message : String(err))
    }
    return
  }
  dirModalInitial.value = currentPath
  dirModalCallback = onPicked
  dirModalOpen.value = true
}

function onDirModalSelected(path: string) {
  dirModalOpen.value = false
  if (dirModalCallback) {
    dirModalCallback(path)
    dirModalCallback = null
  }
}

onMounted(() => {
  bootstrap()
  unsubscribe = subscribeEvents(handleBackendEvent)
})

onUnmounted(() => {
  unsubscribe?.()
})
</script>

<template>
  <div class="flex h-full flex-col md:flex-row">
    <!-- Left Sidebar -->
    <aside
      class="flex shrink-0 flex-row items-center justify-between px-3 py-2.5 md:w-56 md:flex-col md:items-stretch md:justify-start md:p-3.5"
      style="background-color: var(--bg-surface-1); border-right: 1px solid var(--border-hairline); border-bottom: 1px solid var(--border-hairline)"
    >
      <!-- Brand -->
      <div class="flex items-center gap-2.5 md:mb-5 md:px-1">
        <div
          class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg"
          style="background-color: var(--accent-soft); color: var(--accent-text)"
        >
          <AudioLines class="h-4 w-4" />
        </div>
        <div class="min-w-0">
          <div class="truncate text-sm font-semibold tracking-tight">{{ t('app.title') }}</div>
          <div class="font-mono-num text-[11px]" style="color: var(--text-muted)">
            v{{ systemInfo.version }}
          </div>
        </div>
      </div>

      <!-- Nav Items -->
      <nav class="flex flex-row gap-1 md:flex-col">
        <button
          class="flex items-center gap-2.5 rounded-md px-2.5 py-2 text-xs font-medium transition-colors"
          :style="
            activeNav === 'download'
              ? { background: 'var(--bg-surface-2)', color: 'var(--text-primary)' }
              : { color: 'var(--text-secondary)' }
          "
          @click="activeNav = 'download'"
        >
          <Download class="h-4 w-4 shrink-0" :style="{ color: activeNav === 'download' ? 'var(--accent)' : '' }" />
          <span class="hidden sm:inline">{{ t('nav.download') }}</span>
        </button>

        <button
          class="flex items-center gap-2.5 rounded-md px-2.5 py-2 text-xs font-medium transition-colors"
          :style="
            activeNav === 'scheduler'
              ? { background: 'var(--bg-surface-2)', color: 'var(--text-primary)' }
              : { color: 'var(--text-secondary)' }
          "
          @click="activeNav = 'scheduler'"
        >
          <Clock class="h-4 w-4 shrink-0" :style="{ color: activeNav === 'scheduler' ? 'var(--accent)' : '' }" />
          <span class="hidden sm:inline">{{ t('nav.scheduler') }}</span>
          <span
            v-if="schedulerStatus.enabled"
            class="ml-auto hidden h-1.5 w-1.5 rounded-full md:inline-block"
            style="background: var(--status-ok)"
          />
        </button>

        <button
          class="flex items-center gap-2.5 rounded-md px-2.5 py-2 text-xs font-medium transition-colors"
          :style="
            activeNav === 'settings'
              ? { background: 'var(--bg-surface-2)', color: 'var(--text-primary)' }
              : { color: 'var(--text-secondary)' }
          "
          @click="activeNav = 'settings'"
        >
          <SlidersHorizontal class="h-4 w-4 shrink-0" :style="{ color: activeNav === 'settings' ? 'var(--accent)' : '' }" />
          <span class="hidden sm:inline">{{ t('nav.settings') }}</span>
        </button>

        <button
          class="flex items-center gap-2.5 rounded-md px-2.5 py-2 text-xs font-medium transition-colors"
          :style="
            activeNav === 'system'
              ? { background: 'var(--bg-surface-2)', color: 'var(--text-primary)' }
              : { color: 'var(--text-secondary)' }
          "
          @click="activeNav = 'system'"
        >
          <Settings2 class="h-4 w-4 shrink-0" :style="{ color: activeNav === 'system' ? 'var(--accent)' : '' }" />
          <span class="hidden sm:inline">{{ t('nav.system') }}</span>
        </button>
      </nav>

      <!-- Bottom Runtime Pill (Desktop sidebar only) -->
      <div class="mt-auto hidden pt-4 md:block">
        <div class="panel-sub p-2.5 text-[11px]" style="color: var(--text-muted)">
          <div class="font-medium" style="color: var(--text-secondary)">
            {{ systemInfo.mode === 'desktop' ? t('app.modeDesktop') : t('app.modeServer') }}
          </div>
          <div class="mt-1 flex items-center gap-1.5">
            <span
              class="h-1.5 w-1.5 rounded-full"
              :style="{ background: schedulerStatus.enabled ? 'var(--status-ok)' : 'var(--text-muted)' }"
            />
            <span>{{ schedulerStatus.enabled ? t('status.scheduledActive') : t('status.scheduledOff') }}</span>
          </div>
        </div>
      </div>
    </aside>

    <!-- Main Workspace -->
    <main class="min-h-0 flex-1 overflow-y-auto p-4 md:p-6">
      <div class="mx-auto h-full max-w-6xl">
        <DownloadCenterView
          v-if="activeNav === 'download'"
          :config="config"
          :progress="progress"
          :logs="logs"
          :scanning-local="scanningLocal"
          :cleaning-incomplete="cleaningIncomplete"
          @start-batch="handleStartBatch"
          @start-custom="handleStartCustom"
          @stop="handleStop"
          @scan-local="handleScanLocal"
          @clean-incomplete="handleCleanIncomplete"
          @clear-logs="handleClearLogs"
          @pick-directory="handlePickDirectory"
        />

        <SchedulerView
          v-else-if="activeNav === 'scheduler'"
          :config="config"
          :scheduler-status="schedulerStatus"
          :saving="saving"
          @save-config="handleSaveConfig"
          @trigger-now="handleTriggerScheduledNow"
        />

        <SettingsView
          v-else-if="activeNav === 'settings'"
          :config="config"
          :saving="saving"
          @save-config="handleSaveConfig"
          @pick-directory="handlePickDirectory"
        />

        <SystemView
          v-else
          :config="config"
          :system-info="systemInfo"
          :saving="saving"
          @save-config="handleSaveConfig"
        />
      </div>
    </main>

    <!-- Toast Notification -->
    <div
      v-if="toast"
      class="panel fixed bottom-5 right-5 z-50 flex items-center gap-2 px-3.5 py-2.5 text-xs font-medium"
      :style="{
        borderColor: toast.ok ? 'var(--status-ok)' : 'var(--status-err)',
        color: toast.ok ? 'var(--status-ok)' : 'var(--status-err)',
      }"
    >
      <CheckCircle2 v-if="toast.ok" class="h-4 w-4 shrink-0" />
      <AlertCircle v-else class="h-4 w-4 shrink-0" />
      <span>{{ toast.text }}</span>
    </div>

    <!-- Server Directory Browser Modal (Web / Docker mode) -->
    <DirectoryBrowserModal
      :open="dirModalOpen"
      :initial-path="dirModalInitial"
      @close="dirModalOpen = false"
      @select="onDirModalSelected"
    />
  </div>
</template>
