<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  LayoutDashboard,
  Download,
  ScrollText,
  Clock,
  SlidersHorizontal,
  Settings2,
  CheckCircle2,
  AlertCircle,
  Menu,
  PanelLeftClose,
  PanelLeftOpen,
  Sun,
  Moon,
  Monitor,
  Languages,
  X,
} from 'lucide-vue-next'
import AppLogo from './components/AppLogo.vue'
import LogsView from './views/LogsView.vue'
import { api, isDesktopMode, subscribeEvents } from './api/client'
import { setAppLocale } from './i18n'
import type {
  AppConfig,
  LogEntry,
  ProgressSnapshot,
  SchedulerStatus,
  SystemInfo,
  TaskHistoryResponse,
} from './types/api'
import TaskOverviewView from './views/TaskOverviewView.vue'
import DownloadCenterView from './views/DownloadCenterView.vue'
import SchedulerView from './views/SchedulerView.vue'
import SettingsView from './views/SettingsView.vue'
import SystemView from './views/SystemView.vue'
import DirectoryBrowserModal from './components/DirectoryBrowserModal.vue'
import TaskProgressFab from './components/TaskProgressFab.vue'

const { t } = useI18n()

type NavKey = 'overview' | 'download' | 'logs' | 'scheduler' | 'settings' | 'system'
const activeNav = ref<NavKey>('overview')

const sidebarCollapsed = ref(false)
const mobileDrawerOpen = ref(false)

const systemInfo = ref<SystemInfo>({
  app_name: 'kikoeru_download_tool',
  display_name: 'Kikoeru DL',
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
  task_history_limit: 200,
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

const taskHistory = ref<TaskHistoryResponse>({
  records: [],
  summary: {
    total_runs: 0,
    success_runs: 0,
    partial_runs: 0,
    failed_runs: 0,
    cancelled_runs: 0,
    total_downloaded: 0,
    total_failed: 0,
    last_run_at: '',
  },
})
const historyLoading = ref(false)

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

const navItems = computed(() => [
  { key: 'overview' as NavKey, label: t('nav.overview'), icon: LayoutDashboard },
  { key: 'download' as NavKey, label: t('nav.download'), icon: Download },
  {
    key: 'scheduler' as NavKey,
    label: t('nav.scheduler'),
    icon: Clock,
    dot: schedulerStatus.value.enabled,
  },
  { key: 'settings' as NavKey, label: t('nav.settings'), icon: SlidersHorizontal },
  { key: 'system' as NavKey, label: t('nav.system'), icon: Settings2 },
  { key: 'logs' as NavKey, label: t('nav.logs'), icon: ScrollText },
])

function formatSpeed(bps: number): string {
  if (!bps || bps <= 0) return '0 B/s'
  const units = ['B/s', 'KB/s', 'MB/s', 'GB/s']
  let v = bps
  let idx = 0
  while (v >= 1024 && idx < units.length - 1) {
    v /= 1024
    idx++
  }
  return `${v.toFixed(idx === 0 ? 0 : 1)} ${units[idx]}`
}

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

function selectNav(key: NavKey) {
  activeNav.value = key
  mobileDrawerOpen.value = false
}

async function fetchTaskHistory() {
  historyLoading.value = true
  try {
    taskHistory.value = await api.getTaskHistory()
  } catch (err) {
    showToast(false, err instanceof Error ? err.message : String(err))
  } finally {
    historyLoading.value = false
  }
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

  if (type === 'task_history_updated') {
    fetchTaskHistory()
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

  if (type === 'task_start') {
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

  if (
    type === 'file_start' ||
    type === 'file_progress' ||
    type === 'file_skip' ||
    type === 'file_done'
  ) {
    progress.value.file_index = Number(ev.index || 0)
    progress.value.file_count = Number(ev.count || 0)
    progress.value.file_name = String(ev.name || '')
    progress.value.file_downloaded = Number(ev.downloaded_bytes || 0)
    progress.value.file_total =
      ev.total_bytes === null || ev.total_bytes === undefined
        ? null
        : Number(ev.total_bytes)
    progress.value.speed_bps = Number(ev.speed_bps || 0)
    return
  }

  if (type === 'task_done') {
    progress.value.running = false
    progress.value.speed_bps = 0
    progress.value.last_ok = Boolean(ev.ok)
    progress.value.last_cancelled = Boolean(ev.cancelled)
    progress.value.last_error = String(ev.error || '')
    progress.value.last_stats =
      (ev.stats as ProgressSnapshot['last_stats']) || null
    progress.value.dry_run_pending =
      (ev.dry_run_pending as ProgressSnapshot['dry_run_pending']) || []
    fetchTaskHistory()
  }
}

async function bootstrap() {
  historyLoading.value = true
  try {
    const [info, cfg, status, history] = await Promise.all([
      api.getSystemInfo(),
      api.getConfig(),
      api.getStatus(),
      api.getTaskHistory(),
    ])
    systemInfo.value = info
    config.value = cfg
    progress.value = status.progress
    logs.value = status.logs || []
    schedulerStatus.value = status.scheduler
    taskHistory.value = history
    setAppLocale(cfg.language)
    applyTheme(cfg.theme)
  } catch (err) {
    showToast(false, err instanceof Error ? err.message : String(err))
  } finally {
    historyLoading.value = false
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

async function toggleLanguage() {
  const nextLang = config.value.language === 'en-US' ? 'zh-CN' : 'en-US'
  const nextCfg: AppConfig = { ...config.value, language: nextLang }
  config.value = nextCfg
  setAppLocale(nextLang)
  try {
    const saved = await api.updateConfig(nextCfg)
    config.value = saved
  } catch (err) {
    showToast(false, err instanceof Error ? err.message : String(err))
  }
}

async function setThemeQuick(nextTheme: AppConfig['theme']) {
  if (config.value.theme === nextTheme) return
  const nextCfg: AppConfig = { ...config.value, theme: nextTheme }
  config.value = nextCfg
  applyTheme(nextTheme)
  try {
    const saved = await api.updateConfig(nextCfg)
    config.value = saved
  } catch (err) {
    showToast(false, err instanceof Error ? err.message : String(err))
  }
}

async function handleDeleteRecord(id: string) {
  try {
    const res = await api.deleteTaskHistory(id)
    if (res.ok) {
      await fetchTaskHistory()
      showToast(true, t('overview.recordDeleted'))
    } else {
      showToast(false, res.error || 'Failed')
    }
  } catch (err) {
    showToast(false, err instanceof Error ? err.message : String(err))
  }
}

async function handleClearHistory() {
  try {
    const res = await api.clearTaskHistory()
    if (res.ok) {
      await fetchTaskHistory()
      showToast(true, t('overview.historyCleared'))
    } else {
      showToast(false, res.error || 'Failed')
    }
  } catch (err) {
    showToast(false, err instanceof Error ? err.message : String(err))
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

async function handleStartCustom(payload: {
  root_path: string
  mode: 'playlist' | 'tag'
  values: string[]
}) {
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

async function handlePickDirectory(
  currentPath: string,
  onPicked: (path: string) => void
) {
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
  <div class="flex h-full flex-col overflow-hidden">
    <!-- Sticky Top AppBar (h-16) -->
    <header
      class="sticky top-0 z-30 flex h-16 shrink-0 items-center justify-between gap-3 px-4 md:px-6"
      style="
        background-color: var(--bg-surface-1);
        border-bottom: 1px solid var(--border-hairline);
      "
    >
      <!-- Left: Sidebar Toggle & Brand Lockup -->
      <div class="flex items-center gap-3 min-w-0">
        <!-- Mobile drawer trigger -->
        <button
          type="button"
          class="flex h-10 w-10 items-center justify-center rounded-lg transition-colors md:hidden"
          style="background-color: var(--bg-surface-2); color: var(--text-primary)"
          :title="t('topbar.toggleSidebar')"
          @click="mobileDrawerOpen = !mobileDrawerOpen"
        >
          <Menu class="h-5 w-5" />
        </button>

        <!-- Desktop collapse toggle -->
        <button
          type="button"
          class="hidden h-10 w-10 items-center justify-center rounded-lg transition-colors md:flex cursor-pointer"
          style="background-color: var(--bg-surface-2); color: var(--text-primary)"
          :title="t('topbar.toggleSidebar')"
          @click="sidebarCollapsed = !sidebarCollapsed"
        >
          <PanelLeftOpen v-if="sidebarCollapsed" class="h-5 w-5" />
          <PanelLeftClose v-else class="h-5 w-5" />
        </button>

        <!-- Brand Lockup -->
        <div
          class="flex cursor-pointer items-center gap-2.5 min-w-0"
          @click="selectNav('overview')"
        >
          <AppLogo :size="36" />
          <div class="flex items-center gap-2 min-w-0">
            <span
              class="truncate text-lg font-bold tracking-tight"
              style="color: var(--text-heading)"
            >
              Kikoeru
            </span>
            <span
              class="rounded-md px-1.5 py-0.5 text-xs font-bold tracking-wide text-white"
              style="background-color: var(--accent)"
            >
              DL
            </span>
            <span
              class="font-mono-num hidden rounded-md px-2 py-0.5 text-xs font-medium sm:inline-block"
              style="background-color: var(--bg-surface-2); color: var(--text-muted)"
            >
              v{{ systemInfo.version }}
            </span>
          </div>
        </div>
      </div>

      <!-- Right: Live Running Pill + Utility Pill (Lang & Theme) -->
      <div class="flex items-center gap-2.5 shrink-0">
        <!-- Live Running Indicator -->
        <button
          v-if="progress.running"
          type="button"
          class="hidden cursor-pointer items-center gap-2 rounded-full px-3.5 py-1.5 text-xs font-medium transition-colors sm:inline-flex"
          style="
            background-color: var(--primary-soft);
            color: var(--primary);
            border: 1px solid rgba(33, 150, 243, 0.28);
          "
          @click="selectNav('download')"
        >
          <span class="h-2 w-2 animate-pulse rounded-full" style="background-color: var(--status-ok)" />
          <span class="max-w-[160px] truncate">
            {{ progress.work_code || progress.target_name || t('topbar.runningBanner') }}
          </span>
          <span v-if="progress.speed_bps > 0" class="font-mono-num font-semibold">
            {{ formatSpeed(progress.speed_bps) }}
          </span>
        </button>

        <!-- SublinkPro-style Rounded Utility Pill -->
        <div
          class="flex items-center gap-1 rounded-full p-1"
          style="
            background-color: var(--bg-surface-2);
            border: 1px solid var(--border-hairline);
          "
        >
          <!-- Language Toggle -->
          <button
            type="button"
            class="flex h-8 cursor-pointer items-center gap-1.5 rounded-full px-3 text-xs font-semibold transition-colors"
            style="color: var(--text-primary)"
            :title="t('topbar.langSwitch')"
            @click="toggleLanguage"
          >
            <Languages class="h-3.5 w-3.5" style="color: var(--primary)" />
            <span>{{ config.language === 'en-US' ? 'EN' : t('topbar.langZh') }}</span>
          </button>

          <span class="h-4 w-px" style="background-color: var(--border-hairline)" />

          <!-- Theme Segmented Buttons -->
          <div class="flex items-center gap-0.5">
            <button
              type="button"
              class="flex h-8 cursor-pointer items-center gap-1 rounded-full px-2.5 text-xs font-medium transition-colors"
              :style="
                config.theme === 'light'
                  ? { backgroundColor: 'var(--accent)', color: '#ffffff' }
                  : { color: 'var(--text-secondary)' }
              "
              :title="t('topbar.themeLight')"
              @click="setThemeQuick('light')"
            >
              <Sun class="h-3.5 w-3.5" />
              <span class="hidden lg:inline">{{ t('topbar.themeLight') }}</span>
            </button>
            <button
              type="button"
              class="flex h-8 cursor-pointer items-center gap-1 rounded-full px-2.5 text-xs font-medium transition-colors"
              :style="
                config.theme === 'dark'
                  ? { backgroundColor: 'var(--accent)', color: '#ffffff' }
                  : { color: 'var(--text-secondary)' }
              "
              :title="t('topbar.themeDark')"
              @click="setThemeQuick('dark')"
            >
              <Moon class="h-3.5 w-3.5" />
              <span class="hidden lg:inline">{{ t('topbar.themeDark') }}</span>
            </button>
            <button
              type="button"
              class="flex h-8 cursor-pointer items-center gap-1 rounded-full px-2.5 text-xs font-medium transition-colors"
              :style="
                config.theme === 'system'
                  ? { backgroundColor: 'var(--accent)', color: '#ffffff' }
                  : { color: 'var(--text-secondary)' }
              "
              :title="t('topbar.themeSystem')"
              @click="setThemeQuick('system')"
            >
              <Monitor class="h-3.5 w-3.5" />
              <span class="hidden xl:inline">{{ t('topbar.themeSystem') }}</span>
            </button>
          </div>
        </div>
      </div>
    </header>

    <!-- Body Shell: Collapsible Sidebar + Full-Width Main Workspace -->
    <div class="relative flex min-h-0 flex-1 overflow-hidden">
      <!-- Mobile Drawer Backdrop -->
      <div
        v-if="mobileDrawerOpen"
        class="fixed inset-0 z-40 bg-black/50 backdrop-blur-[1px] md:hidden"
        @click="mobileDrawerOpen = false"
      />

      <!-- Mobile Slide-Over Sidebar -->
      <aside
        v-if="mobileDrawerOpen"
        class="fixed inset-y-0 left-0 z-50 flex w-[260px] flex-col p-4 md:hidden"
        style="
          background-color: var(--bg-surface-1);
          border-right: 1px solid var(--border-hairline);
          box-shadow: var(--shadow-card);
        "
      >
        <div class="mb-4 flex items-center justify-between px-1">
          <div class="flex items-center gap-2">
            <AppLogo :size="32" />
            <span class="text-base font-bold" style="color: var(--text-heading)">
              Kikoeru DL
            </span>
          </div>
          <button
            type="button"
            class="flex h-8 w-8 items-center justify-center rounded-lg"
            style="color: var(--text-muted)"
            @click="mobileDrawerOpen = false"
          >
            <X class="h-5 w-5" />
          </button>
        </div>

        <nav class="flex flex-1 flex-col gap-1.5">
          <button
            v-for="item in navItems"
            :key="`mob-nav-${item.key}`"
            type="button"
            class="flex w-full items-center gap-3 rounded-xl px-3.5 py-2.5 text-sm font-medium transition-colors"
            :style="
              activeNav === item.key
                ? {
                    backgroundColor: 'var(--accent-soft)',
                    color: 'var(--accent-text)',
                    fontWeight: '600',
                  }
                : { color: 'var(--text-secondary)' }
            "
            @click="selectNav(item.key)"
          >
            <component
              :is="item.icon"
              class="h-5 w-5 shrink-0"
              :style="{ color: activeNav === item.key ? 'var(--accent)' : '' }"
            />
            <span class="truncate">{{ item.label }}</span>
            <span
              v-if="item.dot"
              class="ml-auto h-2 w-2 rounded-full"
              style="background-color: var(--status-ok)"
            />
          </button>
        </nav>

        <div class="mt-auto pt-4">
          <div class="panel-sub p-3 text-xs" style="color: var(--text-muted)">
            <div class="font-semibold" style="color: var(--text-primary)">
              {{ systemInfo.mode === 'desktop' ? t('app.modeDesktop') : t('app.modeServer') }}
            </div>
            <div class="mt-1.5 flex items-center gap-2">
              <span
                class="h-2 w-2 rounded-full"
                :style="{ background: schedulerStatus.enabled ? 'var(--status-ok)' : 'var(--text-muted)' }"
              />
              <span>{{ schedulerStatus.enabled ? t('status.scheduledActive') : t('status.scheduledOff') }}</span>
            </div>
          </div>
        </div>
      </aside>

      <!-- Desktop Collapsible Sidebar -->
      <aside
        class="hidden shrink-0 flex-col py-4 transition-all duration-200 md:flex"
        :class="sidebarCollapsed ? 'w-[72px] px-2.5' : 'w-[260px] px-3.5'"
        style="
          background-color: var(--bg-surface-1);
          border-right: 1px solid var(--border-hairline);
        "
      >
        <nav class="flex flex-1 flex-col gap-1.5">
          <button
            v-for="item in navItems"
            :key="`desk-nav-${item.key}`"
            type="button"
            class="group flex w-full cursor-pointer items-center rounded-xl py-2.5 text-sm font-medium transition-colors"
            :class="sidebarCollapsed ? 'justify-center px-2' : 'gap-3 px-3.5'"
            :style="
              activeNav === item.key
                ? {
                    backgroundColor: 'var(--accent-soft)',
                    color: 'var(--accent-text)',
                    fontWeight: '600',
                  }
                : { color: 'var(--text-secondary)' }
            "
            :title="sidebarCollapsed ? item.label : undefined"
            @click="selectNav(item.key)"
          >
            <div class="relative flex items-center justify-center shrink-0">
              <component
                :is="item.icon"
                class="h-5 w-5 transition-transform duration-150 group-hover:scale-105"
                :style="{ color: activeNav === item.key ? 'var(--accent)' : '' }"
              />
              <span
                v-if="sidebarCollapsed && item.dot"
                class="absolute -right-1 -top-1 h-2 w-2 rounded-full"
                style="background-color: var(--status-ok)"
              />
            </div>
            <span v-if="!sidebarCollapsed" class="truncate">{{ item.label }}</span>
            <span
              v-if="!sidebarCollapsed && item.dot"
              class="ml-auto h-2 w-2 rounded-full"
              style="background-color: var(--status-ok)"
            />
          </button>
        </nav>

        <!-- Bottom Runtime Pill -->
        <div v-if="!sidebarCollapsed" class="mt-auto pt-4">
          <div class="panel-sub p-3.5 text-xs" style="color: var(--text-muted)">
            <div class="font-semibold" style="color: var(--text-primary)">
              {{ systemInfo.mode === 'desktop' ? t('app.modeDesktop') : t('app.modeServer') }}
            </div>
            <div class="mt-1.5 flex items-center gap-2">
              <span
                class="h-2 w-2 rounded-full"
                :style="{ background: schedulerStatus.enabled ? 'var(--status-ok)' : 'var(--text-muted)' }"
              />
              <span class="truncate">
                {{ schedulerStatus.enabled ? t('status.scheduledActive') : t('status.scheduledOff') }}
              </span>
            </div>
          </div>
        </div>
      </aside>

      <!-- Main Content (Full Width, NO max-w-6xl cap) -->
      <main class="flex-1 min-w-0 overflow-y-auto p-4 md:p-6">
        <div class="flex min-h-full w-full flex-col">
          <div class="flex-1 w-full">
            <TaskOverviewView
              v-if="activeNav === 'overview'"
              :history="taskHistory"
              :loading="historyLoading"
              :progress="progress"
              :scheduler-status="schedulerStatus"
              @refresh="fetchTaskHistory"
              @delete-record="handleDeleteRecord"
              @clear-history="handleClearHistory"
              @go-download="selectNav('download')"
              @trigger-scheduled="handleTriggerScheduledNow"
            />

            <DownloadCenterView
              v-else-if="activeNav === 'download'"
              :config="config"
              :progress="progress"
              :scanning-local="scanningLocal"
              :cleaning-incomplete="cleaningIncomplete"
              @start-batch="handleStartBatch"
              @start-custom="handleStartCustom"
              @stop="handleStop"
              @scan-local="handleScanLocal"
              @clean-incomplete="handleCleanIncomplete"
              @pick-directory="handlePickDirectory"
            />

            <LogsView
              v-else-if="activeNav === 'logs'"
              :logs="logs"
              @clear-logs="handleClearLogs"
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
              :saving="saving"
              @save-config="handleSaveConfig"
            />
          </div>

          <!-- Subtle SublinkPro-style Footer -->
          <footer
            class="mt-8 flex flex-wrap items-center justify-between gap-2 pt-4 text-xs"
            style="border-top: 1px solid var(--border-hairline); color: var(--text-muted)"
          >
            <span>{{ t('topbar.footerCopy', { version: systemInfo.version }) }}</span>
            <span>{{ systemInfo.display_name }}</span>
          </footer>
        </div>
      </main>
    </div>

    <!-- Floating Task Progress Card (hidden on Download Center) -->
    <TaskProgressFab
      :progress="progress"
      :visible="activeNav !== 'download'"
      @open-download="selectNav('download')"
      @stop="handleStop"
    />

    <!-- Toast Notification -->
    <div
      v-if="toast"
      class="panel fixed top-20 right-5 z-50 flex items-center gap-2.5 px-4 py-3 text-sm font-medium"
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
