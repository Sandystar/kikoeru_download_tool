<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  Activity,
  AlertTriangle,
  CalendarClock,
  CheckCircle2,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  Clock,
  Download,
  ExternalLink,
  FlaskConical,
  History,
  Play,
  RefreshCw,
  Search,
  Sparkles,
  Trash2,
  X,
  XCircle,
  Ban,
} from 'lucide-vue-next'
import MainCard from '../components/MainCard.vue'
import type {
  DryRunGroup,
  ProgressSnapshot,
  SchedulerStatus,
  TaskHistoryResponse,
  TaskRecord,
} from '../types/api'

const props = defineProps<{
  history: TaskHistoryResponse
  loading: boolean
  progress: ProgressSnapshot
  schedulerStatus: SchedulerStatus
}>()

const emit = defineEmits<{
  (e: 'refresh'): void
  (e: 'delete-record', id: string): void
  (e: 'clear-history'): void
  (e: 'go-download'): void
  (e: 'trigger-scheduled'): void
}>()

const { t, locale } = useI18n()

const PAGE_SIZE_KEY = 'task_overview_page_size'
const VALID_PAGE_SIZES = [10, 20, 50, 100]

function loadSavedPageSize(): number {
  try {
    const raw = Number(localStorage.getItem(PAGE_SIZE_KEY))
    if (VALID_PAGE_SIZES.includes(raw)) return raw
  } catch {
    // ignore storage access issues
  }
  return 10
}

// Filters & pagination state
const searchQuery = ref('')
const statusFilter = ref<'all' | 'success' | 'partial' | 'failed' | 'cancelled'>('all')
const triggerFilter = ref<'all' | 'schedule' | 'manual' | 'custom' | 'dry_run'>('all')
const onlyDownloaded = ref(false)
const onlyFailed = ref(false)

const currentPage = ref(1)
const pageSize = ref(loadSavedPageSize())
const expandedIds = ref<Set<string>>(new Set())
const confirmClear = ref(false)

watch(pageSize, (val) => {
  try {
    localStorage.setItem(PAGE_SIZE_KEY, String(val))
  } catch {
    // ignore
  }
  currentPage.value = 1
})

watch([searchQuery, statusFilter, triggerFilter, onlyDownloaded, onlyFailed], () => {
  currentPage.value = 1
})

const summary = computed(() => props.history.summary)
const records = computed(() => props.history.records || [])
const latestRecord = computed<TaskRecord | null>(() => records.value[0] || null)

const filteredRecords = computed(() => {
  const q = searchQuery.value.trim().toLowerCase()
  return records.value.filter((rec) => {
    if (statusFilter.value !== 'all' && rec.status !== statusFilter.value) {
      return false
    }
    if (triggerFilter.value === 'dry_run') {
      if (!rec.dry_run) return false
    } else if (triggerFilter.value !== 'all' && rec.trigger !== triggerFilter.value) {
      return false
    }
    if (onlyDownloaded.value && rec.downloaded_count <= 0) {
      return false
    }
    if (
      onlyFailed.value &&
      rec.failed_count <= 0 &&
      rec.status !== 'failed' &&
      rec.status !== 'partial'
    ) {
      return false
    }
    if (q) {
      const targetMatch = (rec.target_names || []).some((name) =>
        name.toLowerCase().includes(q)
      )
      const errorMatch = (rec.error || '').toLowerCase().includes(q)
      const downloadedMatch = (rec.downloaded_works || []).some(
        (w) =>
          w.code.toLowerCase().includes(q) ||
          w.title.toLowerCase().includes(q) ||
          (w.target_name || '').toLowerCase().includes(q)
      )
      const failedMatch = (rec.failed_works || []).some(
        (w) =>
          w.code.toLowerCase().includes(q) ||
          w.title.toLowerCase().includes(q) ||
          (w.error || '').toLowerCase().includes(q) ||
          (w.target_name || '').toLowerCase().includes(q)
      )
      const dryRunMatch = (rec.dry_run_groups || []).some(
        (g) =>
          g.target_name.toLowerCase().includes(q) ||
          g.codes.some((c) => c.toLowerCase().includes(q))
      )
      if (!targetMatch && !errorMatch && !downloadedMatch && !failedMatch && !dryRunMatch) {
        return false
      }
    }
    return true
  })
})

const totalFiltered = computed(() => filteredRecords.value.length)
const totalPages = computed(() => Math.max(1, Math.ceil(totalFiltered.value / pageSize.value)))

watch(totalPages, (tp) => {
  if (currentPage.value > tp) {
    currentPage.value = tp
  }
})

const pagedRecords = computed(() => {
  const start = (currentPage.value - 1) * pageSize.value
  return filteredRecords.value.slice(start, start + pageSize.value)
})

const hasActiveFilters = computed(() => {
  return (
    searchQuery.value.trim().length > 0 ||
    statusFilter.value !== 'all' ||
    triggerFilter.value !== 'all' ||
    onlyDownloaded.value ||
    onlyFailed.value
  )
})

function resetFilters() {
  searchQuery.value = ''
  statusFilter.value = 'all'
  triggerFilter.value = 'all'
  onlyDownloaded.value = false
  onlyFailed.value = false
}

function toggleExpand(id: string) {
  const next = new Set(expandedIds.value)
  if (next.has(id)) {
    next.delete(id)
  } else {
    next.add(id)
  }
  expandedIds.value = next
}

function isExpanded(id: string): boolean {
  return expandedIds.value.has(id)
}

function formatDateTime(iso: string): string {
  if (!iso) return '--'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  return d.toLocaleString(locale.value === 'en-US' ? 'en-US' : 'zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false,
  })
}

function formatRelativeTime(iso: string): string {
  if (!iso) return t('overview.neverExecuted')
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  const diffSec = Math.round((Date.now() - d.getTime()) / 1000)
  if (diffSec < 0) return formatDateTime(iso)
  if (diffSec < 60) return t('overview.justNow')
  if (diffSec < 3600) return t('overview.minutesAgo', { n: Math.floor(diffSec / 60) })
  if (diffSec < 86400) return t('overview.hoursAgo', { n: Math.floor(diffSec / 3600) })
  return t('overview.daysAgo', { n: Math.floor(diffSec / 86400) })
}

function formatDuration(seconds: number): string {
  if (!seconds || seconds < 0) return '0s'
  if (seconds < 60) return `${seconds.toFixed(seconds < 10 ? 1 : 0)}s`
  const mins = Math.floor(seconds / 60)
  const secs = Math.round(seconds % 60)
  if (mins < 60) return `${mins}m ${secs}s`
  const hrs = Math.floor(mins / 60)
  return `${hrs}h ${mins % 60}m`
}

function getStatusMeta(status: string) {
  switch (status) {
    case 'success':
      return {
        label: t('overview.statusSuccess'),
        color: 'var(--status-ok)',
        bg: 'var(--status-ok-soft)',
        icon: CheckCircle2,
      }
    case 'partial':
      return {
        label: t('overview.statusPartial'),
        color: 'var(--status-warn)',
        bg: 'var(--status-warn-soft)',
        icon: AlertTriangle,
      }
    case 'failed':
      return {
        label: t('overview.statusFailed'),
        color: 'var(--status-err)',
        bg: 'var(--status-err-soft)',
        icon: XCircle,
      }
    case 'cancelled':
      return {
        label: t('overview.statusCancelled'),
        color: 'var(--text-muted)',
        bg: 'var(--bg-surface-3)',
        icon: Ban,
      }
    default:
      return {
        label: status,
        color: 'var(--text-secondary)',
        bg: 'var(--bg-surface-2)',
        icon: Activity,
      }
  }
}

function getTriggerLabel(trigger: string): string {
  switch (trigger) {
    case 'schedule':
      return t('overview.triggerSchedule')
    case 'manual':
      return t('overview.triggerManual')
    case 'custom':
      return t('overview.triggerCustom')
    default:
      return trigger
  }
}

function getTriggerStyle(trigger: string) {
  switch (trigger) {
    case 'schedule':
      return {
        backgroundColor: 'var(--accent-soft)',
        color: 'var(--accent-text)',
        borderColor: 'transparent',
      }
    case 'custom':
      return {
        backgroundColor: 'var(--primary-soft)',
        color: 'var(--primary)',
        borderColor: 'transparent',
      }
    default:
      return {
        backgroundColor: 'var(--bg-surface-3)',
        color: 'var(--text-primary)',
        borderColor: 'transparent',
      }
  }
}

function hasDetailContent(rec: TaskRecord): boolean {
  return Boolean(
    rec.error ||
      (rec.downloaded_works && rec.downloaded_works.length > 0) ||
      (rec.failed_works && rec.failed_works.length > 0) ||
      (rec.dry_run_groups && rec.dry_run_groups.length > 0)
  )
}

function totalDryRunCodes(groups: DryRunGroup[] | undefined): number {
  if (!groups) return 0
  return groups.reduce((acc, g) => acc + (g.codes?.length || 0), 0)
}

function handleConfirmClear() {
  confirmClear.value = false
  emit('clear-history')
}
</script>

<template>
  <div class="w-full space-y-5">
    <!-- Top 4 KPI Stat Cards -->
    <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
      <!-- KPI 1: Total Runs -->
      <div class="panel flex h-full items-start justify-between gap-4 p-5">
        <div class="min-w-0">
          <div class="text-sm font-medium" style="color: var(--text-muted)">
            {{ t('overview.kpiTotalRuns') }}
          </div>
          <div
            class="font-mono-num mt-2 text-2xl font-bold tracking-tight md:text-3xl"
            style="color: var(--text-heading)"
          >
            {{ summary.total_runs }}
          </div>
          <div class="mt-2 flex flex-wrap items-center gap-x-2.5 gap-y-1 text-xs" style="color: var(--text-secondary)">
            <span style="color: var(--status-ok)">
              {{ t('overview.kpiSuccessCount', { n: summary.success_runs }) }}
            </span>
            <span v-if="summary.partial_runs > 0" style="color: var(--status-warn)">
              {{ t('overview.kpiPartialCount', { n: summary.partial_runs }) }}
            </span>
            <span v-if="summary.failed_runs > 0" style="color: var(--status-err)">
              {{ t('overview.kpiFailedCount', { n: summary.failed_runs }) }}
            </span>
          </div>
        </div>
        <div
          class="flex h-12 w-12 shrink-0 items-center justify-center rounded-xl"
          style="background-color: var(--accent-soft); color: var(--accent-text)"
        >
          <History class="h-6 w-6" />
        </div>
      </div>

      <!-- KPI 2: Total Downloaded Works -->
      <div class="panel flex items-start justify-between gap-4 p-5">
        <div class="min-w-0">
          <div class="text-sm font-medium" style="color: var(--text-muted)">
            {{ t('overview.kpiTotalDownloaded') }}
          </div>
          <div
            class="font-mono-num mt-2 text-2xl font-bold tracking-tight md:text-3xl"
            style="color: var(--status-ok)"
          >
            +{{ summary.total_downloaded }}
          </div>
          <div class="mt-2 text-xs" style="color: var(--text-secondary)">
            <span v-if="summary.total_failed > 0" style="color: var(--status-err)">
              {{ t('overview.kpiTotalFailedHint', { n: summary.total_failed }) }}
            </span>
            <span v-else>
              {{ t('overview.kpiNoFailedHint') }}
            </span>
          </div>
        </div>
        <div
          class="flex h-12 w-12 shrink-0 items-center justify-center rounded-xl"
          style="background-color: var(--status-ok-soft); color: var(--status-ok)"
        >
          <Download class="h-6 w-6" />
        </div>
      </div>

      <!-- KPI 3: Latest Run Status & Time -->
      <div class="panel flex items-start justify-between gap-4 p-5">
        <div class="min-w-0">
          <div class="text-sm font-medium" style="color: var(--text-muted)">
            {{ t('overview.kpiLastRun') }}
          </div>
          <div class="mt-2 flex items-center gap-2">
            <template v-if="progress.running">
              <span
                class="inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-semibold"
                style="background-color: var(--primary-soft); color: var(--primary)"
              >
                <span class="h-2 w-2 animate-pulse rounded-full" style="background-color: var(--primary)" />
                {{ progress.dry_run ? t('status.dryRun') : t('status.running') }}
              </span>
            </template>
            <template v-else-if="latestRecord">
              <span
                class="inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-semibold"
                :style="{
                  backgroundColor: getStatusMeta(latestRecord.status).bg,
                  color: getStatusMeta(latestRecord.status).color,
                }"
              >
                <component :is="getStatusMeta(latestRecord.status).icon" class="h-3.5 w-3.5" />
                {{ getStatusMeta(latestRecord.status).label }}
              </span>
              <span class="text-sm font-semibold" style="color: var(--text-heading)">
                {{ formatRelativeTime(latestRecord.started_at || summary.last_run_at) }}
              </span>
            </template>
            <template v-else>
              <span class="text-lg font-semibold" style="color: var(--text-muted)">
                {{ t('overview.neverExecuted') }}
              </span>
            </template>
          </div>
          <div class="mt-2 truncate text-xs" style="color: var(--text-secondary)">
            <template v-if="progress.running && progress.target_name">
              {{ progress.target_name }}
            </template>
            <template v-else-if="latestRecord">
              {{ formatDateTime(latestRecord.started_at || summary.last_run_at) }}
            </template>
            <template v-else>
              {{ t('overview.kpiLastRunEmptyHint') }}
            </template>
          </div>
        </div>
        <div
          class="flex h-12 w-12 shrink-0 items-center justify-center rounded-xl"
          style="background-color: var(--primary-soft); color: var(--primary)"
        >
          <Activity class="h-6 w-6" />
        </div>
      </div>

      <!-- KPI 4: Scheduler Status -->
      <div class="panel flex items-start justify-between gap-4 p-5">
        <div class="min-w-0">
          <div class="text-sm font-medium" style="color: var(--text-muted)">
            {{ t('overview.kpiScheduler') }}
          </div>
          <div class="mt-2 flex items-center gap-2">
            <span
              class="inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-semibold"
              :style="
                schedulerStatus.enabled
                  ? { backgroundColor: 'var(--status-ok-soft)', color: 'var(--status-ok)' }
                  : { backgroundColor: 'var(--bg-surface-3)', color: 'var(--text-muted)' }
              "
            >
              <span
                class="h-2 w-2 rounded-full"
                :style="{ backgroundColor: schedulerStatus.enabled ? 'var(--status-ok)' : 'var(--text-muted)' }"
              />
              {{ schedulerStatus.enabled ? t('overview.schedulerActive') : t('overview.schedulerDisabled') }}
            </span>
          </div>
          <div class="mt-2 truncate text-xs" style="color: var(--text-secondary)">
            <template v-if="schedulerStatus.enabled && schedulerStatus.next_run_at">
              {{ t('overview.nextRunAt', { time: formatDateTime(schedulerStatus.next_run_at) }) }}
            </template>
            <template v-else-if="schedulerStatus.config_error">
              <span style="color: var(--status-err)">{{ schedulerStatus.config_error }}</span>
            </template>
            <template v-else>
              {{ t('overview.schedulerOffHint') }}
            </template>
          </div>
        </div>
        <div
          class="flex h-12 w-12 shrink-0 items-center justify-center rounded-xl"
          :style="
            schedulerStatus.enabled
              ? { backgroundColor: 'var(--status-ok-soft)', color: 'var(--status-ok)' }
              : { backgroundColor: 'var(--bg-surface-3)', color: 'var(--text-muted)' }
          "
        >
          <CalendarClock class="h-6 w-6" />
        </div>
      </div>
    </div>

    <!-- MainCard: Task Execution History -->
    <MainCard :title="t('overview.cardTitle')" no-padding>
      <template #secondary>
        <button class="btn btn-outlined" @click="emit('go-download')">
          <ExternalLink class="h-4 w-4" />
          <span>{{ t('overview.goDownload') }}</span>
        </button>

        <button
          class="btn btn-primary"
          :disabled="progress.running"
          @click="emit('trigger-scheduled')"
        >
          <Play class="h-4 w-4" />
          <span>{{ t('overview.triggerScheduled') }}</span>
        </button>

        <button
          class="btn"
          :disabled="loading"
          :title="t('overview.refresh')"
          @click="emit('refresh')"
        >
          <RefreshCw class="h-4 w-4" :class="{ 'animate-spin': loading }" />
          <span class="hidden sm:inline">{{ t('overview.refresh') }}</span>
        </button>

        <!-- Inline Confirm Clear History -->
        <div
          v-if="confirmClear"
          class="flex items-center gap-2 rounded-lg px-2.5 py-1"
          style="background-color: var(--status-err-soft); border: 1px solid rgba(244, 67, 54, 0.3)"
        >
          <span class="text-xs font-medium" style="color: var(--status-err)">
            {{ t('overview.confirmClearText') }}
          </span>
          <button class="btn btn-danger !min-h-[30px] !px-2.5 !py-1 !text-xs" @click="handleConfirmClear">
            {{ t('overview.confirmYes') }}
          </button>
          <button class="btn !min-h-[30px] !px-2.5 !py-1 !text-xs" @click="confirmClear = false">
            {{ t('overview.confirmCancel') }}
          </button>
        </div>
        <button
          v-else
          class="btn btn-danger"
          :disabled="records.length === 0"
          @click="confirmClear = true"
        >
          <Trash2 class="h-4 w-4" />
          <span>{{ t('overview.clearHistory') }}</span>
        </button>
      </template>

      <!-- Filter Toolbar -->
      <div
        class="flex flex-col gap-3.5 px-5 py-4 md:px-6"
        style="border-bottom: 1px solid var(--border-hairline); background-color: var(--bg-surface-2)"
      >
        <div class="flex flex-col gap-3 lg:flex-row lg:items-center lg:justify-between">
          <!-- Search input -->
          <div class="relative w-full md:w-[420px]">
            <Search
              class="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2"
              style="color: var(--text-muted)"
            />
            <input
              v-model="searchQuery"
              type="text"
              class="input-base !pl-10 !pr-9"
              :placeholder="t('overview.searchPlaceholder')"
            />
            <button
              v-if="searchQuery"
              type="button"
              class="absolute right-2.5 top-1/2 -translate-y-1/2 rounded p-1 transition-colors"
              style="color: var(--text-muted)"
              @click="searchQuery = ''"
            >
              <X class="h-4 w-4" />
            </button>
          </div>

          <!-- Status select + quick toggles -->
          <div class="flex flex-wrap items-center gap-2.5">
            <select v-model="statusFilter" class="input-base !w-auto min-w-[140px]">
              <option value="all">{{ t('overview.statusAll') }}</option>
              <option value="success">{{ t('overview.statusSuccess') }}</option>
              <option value="partial">{{ t('overview.statusPartial') }}</option>
              <option value="failed">{{ t('overview.statusFailed') }}</option>
              <option value="cancelled">{{ t('overview.statusCancelled') }}</option>
            </select>

            <button
              type="button"
              class="btn !min-h-[38px] !px-3.5 !text-[13px]"
              :style="
                onlyDownloaded
                  ? {
                      backgroundColor: 'var(--status-ok-soft)',
                      borderColor: 'var(--status-ok)',
                      color: 'var(--status-ok)',
                    }
                  : undefined
              "
              @click="onlyDownloaded = !onlyDownloaded"
            >
              <Sparkles class="h-3.5 w-3.5" />
              <span>{{ t('overview.onlyDownloaded') }}</span>
            </button>

            <button
              type="button"
              class="btn !min-h-[38px] !px-3.5 !text-[13px]"
              :style="
                onlyFailed
                  ? {
                      backgroundColor: 'var(--status-err-soft)',
                      borderColor: 'var(--status-err)',
                      color: 'var(--status-err)',
                    }
                  : undefined
              "
              @click="onlyFailed = !onlyFailed"
            >
              <AlertTriangle class="h-3.5 w-3.5" />
              <span>{{ t('overview.onlyFailed') }}</span>
            </button>

            <button
              v-if="hasActiveFilters"
              type="button"
              class="btn btn-outlined !min-h-[38px] !px-3 !text-[13px]"
              @click="resetFilters"
            >
              {{ t('overview.resetFilters') }}
            </button>
          </div>
        </div>

        <!-- Trigger / Mode Filter Pills -->
        <div class="flex flex-wrap items-center gap-2">
          <span class="mr-1 text-xs font-medium" style="color: var(--text-muted)">
            {{ t('overview.triggerFilterLabel') }}:
          </span>
          <button
            v-for="item in [
              { key: 'all', label: t('overview.triggerAll') },
              { key: 'schedule', label: t('overview.triggerSchedule') },
              { key: 'manual', label: t('overview.triggerManual') },
              { key: 'custom', label: t('overview.triggerCustom') },
              { key: 'dry_run', label: t('overview.triggerDryRun') },
            ] as const"
            :key="item.key"
            type="button"
            class="cursor-pointer rounded-full px-3.5 py-1.5 text-xs font-medium transition-colors"
            :style="
              triggerFilter === item.key
                ? {
                    backgroundColor: 'var(--accent)',
                    color: '#ffffff',
                  }
                : {
                    backgroundColor: 'var(--bg-surface-1)',
                    color: 'var(--text-secondary)',
                    border: '1px solid var(--border-hairline)',
                  }
            "
            @click="triggerFilter = item.key"
          >
            {{ item.label }}
          </button>
        </div>
      </div>

      <!-- Empty state -->
      <div v-if="pagedRecords.length === 0" class="flex flex-col items-center justify-center px-6 py-16 text-center">
        <div
          class="mb-4 flex h-14 w-14 items-center justify-center rounded-2xl"
          style="background-color: var(--bg-surface-2); color: var(--text-muted)"
        >
          <History class="h-7 w-7" />
        </div>
        <h3 class="text-base font-semibold" style="color: var(--text-heading)">
          {{ hasActiveFilters ? t('overview.emptyFilteredTitle') : t('overview.emptyTitle') }}
        </h3>
        <p class="mt-1.5 max-w-md text-sm" style="color: var(--text-muted)">
          {{ hasActiveFilters ? t('overview.emptyFilteredDesc') : t('overview.emptyDesc') }}
        </p>
        <div class="mt-5 flex items-center gap-3">
          <button v-if="hasActiveFilters" class="btn btn-outlined" @click="resetFilters">
            {{ t('overview.resetFilters') }}
          </button>
          <button v-else class="btn btn-primary" @click="emit('go-download')">
            <Download class="h-4 w-4" />
            <span>{{ t('overview.goDownload') }}</span>
          </button>
        </div>
      </div>

      <!-- Desktop Full-Width Expandable Table -->
      <div v-else class="hidden md:block overflow-x-auto">
        <table class="w-full border-collapse text-left">
          <thead>
            <tr
              class="text-xs font-semibold uppercase tracking-wider"
              style="
                color: var(--text-muted);
                background-color: var(--bg-surface-2);
                border-bottom: 1px solid var(--border-hairline);
              "
            >
              <th class="w-12 px-4 py-3.5 text-center"></th>
              <th class="px-4 py-3.5">{{ t('overview.colTime') }}</th>
              <th class="px-4 py-3.5">{{ t('overview.colType') }}</th>
              <th class="px-4 py-3.5">{{ t('overview.colTargets') }}</th>
              <th class="px-4 py-3.5">{{ t('overview.colStatus') }}</th>
              <th class="px-4 py-3.5">{{ t('overview.colSummary') }}</th>
              <th class="w-28 px-4 py-3.5 text-right">{{ t('overview.colActions') }}</th>
            </tr>
          </thead>
          <tbody>
            <template v-for="rec in pagedRecords" :key="rec.id">
              <tr
                class="cursor-pointer transition-colors"
                style="border-bottom: 1px solid var(--border-hairline)"
                :style="
                  isExpanded(rec.id)
                    ? { backgroundColor: 'var(--bg-surface-2)' }
                    : undefined
                "
                @mouseenter="
                  ($event.currentTarget as HTMLElement).style.backgroundColor = 'var(--bg-surface-2)'
                "
                @mouseleave="
                  ($event.currentTarget as HTMLElement).style.backgroundColor = isExpanded(rec.id)
                    ? 'var(--bg-surface-2)'
                    : ''
                "
                @click="toggleExpand(rec.id)"
              >
                <!-- Expand chevron -->
                <td class="px-4 py-4 text-center">
                  <button
                    type="button"
                    class="inline-flex h-7 w-7 items-center justify-center rounded-md transition-colors"
                    style="color: var(--text-secondary)"
                    :aria-label="isExpanded(rec.id) ? t('overview.collapse') : t('overview.expand')"
                  >
                    <ChevronDown v-if="isExpanded(rec.id)" class="h-4 w-4" />
                    <ChevronRight v-else class="h-4 w-4" />
                  </button>
                </td>

                <!-- Time & Elapsed -->
                <td class="px-4 py-4 whitespace-nowrap">
                  <div class="font-mono-num text-sm font-medium" style="color: var(--text-heading)">
                    {{ formatDateTime(rec.started_at) }}
                  </div>
                  <div class="mt-0.5 flex items-center gap-1.5 text-xs" style="color: var(--text-muted)">
                    <Clock class="h-3.5 w-3.5" />
                    <span class="font-mono-num">{{ formatDuration(rec.elapsed_seconds) }}</span>
                    <span>|</span>
                    <span>{{ formatRelativeTime(rec.started_at) }}</span>
                  </div>
                </td>

                <!-- Type / Trigger -->
                <td class="px-4 py-4">
                  <div class="flex flex-wrap items-center gap-1.5">
                    <span class="chip" :style="getTriggerStyle(rec.trigger)">
                      {{ getTriggerLabel(rec.trigger) }}
                    </span>
                    <span
                      v-if="rec.dry_run"
                      class="chip"
                      style="
                        background-color: var(--status-warn-soft);
                        color: var(--status-warn);
                        border-color: transparent;
                      "
                    >
                      <FlaskConical class="h-3 w-3" />
                      {{ t('overview.dryRunBadge') }}
                    </span>
                  </div>
                </td>

                <!-- Targets -->
                <td class="px-4 py-4 max-w-[260px]">
                  <div v-if="rec.target_names && rec.target_names.length > 0" class="flex flex-wrap gap-1.5">
                    <span
                      v-for="(target, idx) in rec.target_names.slice(0, 3)"
                      :key="`${rec.id}-t-${idx}`"
                      class="chip max-w-[160px] truncate"
                    >
                      {{ target }}
                    </span>
                    <span v-if="rec.target_names.length > 3" class="chip">
                      +{{ rec.target_names.length - 3 }}
                    </span>
                  </div>
                  <span v-else class="text-xs" style="color: var(--text-muted)">--</span>
                </td>

                <!-- Status -->
                <td class="px-4 py-4 whitespace-nowrap">
                  <span
                    class="chip font-semibold"
                    :style="{
                      backgroundColor: getStatusMeta(rec.status).bg,
                      color: getStatusMeta(rec.status).color,
                      borderColor: 'transparent',
                    }"
                  >
                    <component :is="getStatusMeta(rec.status).icon" class="h-3.5 w-3.5" />
                    {{ getStatusMeta(rec.status).label }}
                  </span>
                </td>

                <!-- Summary Chips -->
                <td class="px-4 py-4">
                  <div class="flex flex-wrap items-center gap-1.5">
                    <span
                      v-if="rec.downloaded_count > 0"
                      class="chip font-mono-num font-semibold"
                      style="
                        background-color: var(--status-ok-soft);
                        color: var(--status-ok);
                        border-color: transparent;
                      "
                    >
                      {{ t('overview.chipAdded', { n: rec.downloaded_count }) }}
                    </span>
                    <span
                      v-else-if="!rec.dry_run"
                      class="chip font-mono-num"
                    >
                      {{ t('overview.chipNoAdded') }}
                    </span>

                    <span
                      v-if="rec.failed_count > 0"
                      class="chip font-mono-num font-semibold"
                      style="
                        background-color: var(--status-err-soft);
                        color: var(--status-err);
                        border-color: transparent;
                      "
                    >
                      {{ t('overview.chipFailed', { n: rec.failed_count }) }}
                    </span>

                    <span
                      v-if="rec.skipped_count > 0"
                      class="chip font-mono-num"
                    >
                      {{ t('overview.chipSkipped', { n: rec.skipped_count }) }}
                    </span>

                    <span
                      v-if="rec.local_synced_count > 0"
                      class="chip font-mono-num"
                      style="
                        background-color: var(--primary-soft);
                        color: var(--primary);
                        border-color: transparent;
                      "
                    >
                      {{ t('overview.chipLocalSynced', { n: rec.local_synced_count }) }}
                    </span>

                    <span
                      v-if="rec.dry_run && (rec.dry_run_pending_count > 0 || totalDryRunCodes(rec.dry_run_groups) > 0)"
                      class="chip font-mono-num font-semibold"
                      style="
                        background-color: var(--status-warn-soft);
                        color: var(--status-warn);
                        border-color: transparent;
                      "
                    >
                      {{
                        t('overview.chipDryRunPending', {
                          n: rec.dry_run_pending_count || totalDryRunCodes(rec.dry_run_groups),
                        })
                      }}
                    </span>
                  </div>
                </td>

                <!-- Actions -->
                <td class="px-4 py-4 text-right whitespace-nowrap" @click.stop>
                  <div class="inline-flex items-center gap-1.5">
                    <button
                      type="button"
                      class="btn !min-h-[32px] !px-2.5 !py-1 !text-xs"
                      @click="toggleExpand(rec.id)"
                    >
                      {{ isExpanded(rec.id) ? t('overview.collapse') : t('overview.expand') }}
                    </button>
                    <button
                      type="button"
                      class="btn btn-danger !min-h-[32px] !px-2.5 !py-1 !text-xs"
                      :title="t('overview.deleteRecord')"
                      @click="emit('delete-record', rec.id)"
                    >
                      <Trash2 class="h-3.5 w-3.5" />
                    </button>
                  </div>
                </td>
              </tr>

              <!-- Expanded Detail Row -->
              <tr
                v-if="isExpanded(rec.id)"
                style="
                  background-color: var(--bg-ground);
                  border-bottom: 1px solid var(--border-hairline);
                "
              >
                <td colspan="7" class="px-6 py-5">
                  <div class="space-y-4">
                    <!-- Session Error Banner -->
                    <div
                      v-if="rec.error"
                      class="flex items-start gap-3 rounded-lg p-3.5 text-sm"
                      style="
                        background-color: var(--status-err-soft);
                        border: 1px solid rgba(244, 67, 54, 0.28);
                        color: var(--status-err);
                      "
                    >
                      <XCircle class="mt-0.5 h-4 w-4 shrink-0" />
                      <div class="min-w-0 break-all">
                        <div class="font-semibold">{{ t('overview.sessionErrorLabel') }}</div>
                        <div class="mt-0.5 font-mono-num text-xs">{{ rec.error }}</div>
                      </div>
                    </div>

                    <!-- Newly Downloaded Works -->
                    <div v-if="rec.downloaded_works && rec.downloaded_works.length > 0">
                      <div class="mb-2.5 flex items-center gap-2 text-sm font-semibold" style="color: var(--status-ok)">
                        <CheckCircle2 class="h-4 w-4" />
                        <span>{{ t('overview.downloadedWorksTitle', { n: rec.downloaded_works.length }) }}</span>
                      </div>
                      <div class="grid grid-cols-1 gap-2.5 lg:grid-cols-2 2xl:grid-cols-3">
                        <div
                          v-for="(w, wIdx) in rec.downloaded_works"
                          :key="`${rec.id}-dl-${wIdx}`"
                          class="panel-sub flex flex-col justify-between gap-2 p-3.5"
                          style="background-color: var(--bg-surface-1)"
                        >
                          <div class="flex items-start justify-between gap-2">
                            <span class="code-chip">{{ w.code }}</span>
                            <span v-if="w.target_name" class="chip truncate max-w-[160px]">
                              {{ w.target_name }}
                            </span>
                          </div>
                          <div class="text-sm font-medium leading-snug" style="color: var(--text-heading)">
                            {{ w.title || '--' }}
                          </div>
                          <div class="flex flex-wrap items-center justify-between gap-2 text-xs" style="color: var(--text-muted)">
                            <span v-if="w.release_date" class="font-mono-num">
                              {{ t('overview.releaseDate') }}: {{ w.release_date }}
                            </span>
                            <span v-if="w.save_dir" class="truncate max-w-full font-mono-num" :title="w.save_dir">
                              {{ w.save_dir }}
                            </span>
                          </div>
                        </div>
                      </div>
                    </div>

                    <!-- Failed Works -->
                    <div v-if="rec.failed_works && rec.failed_works.length > 0">
                      <div class="mb-2.5 flex items-center gap-2 text-sm font-semibold" style="color: var(--status-err)">
                        <XCircle class="h-4 w-4" />
                        <span>{{ t('overview.failedWorksTitle', { n: rec.failed_works.length }) }}</span>
                      </div>
                      <div class="space-y-2">
                        <div
                          v-for="(w, fIdx) in rec.failed_works"
                          :key="`${rec.id}-fail-${fIdx}`"
                          class="flex flex-col gap-1.5 rounded-lg p-3.5 sm:flex-row sm:items-center sm:justify-between"
                          style="
                            background-color: var(--bg-surface-1);
                            border: 1px solid rgba(244, 67, 54, 0.25);
                          "
                        >
                          <div class="min-w-0 space-y-1">
                            <div class="flex flex-wrap items-center gap-2">
                              <span class="code-chip">{{ w.code }}</span>
                              <span class="text-sm font-medium" style="color: var(--text-heading)">
                                {{ w.title || '--' }}
                              </span>
                              <span v-if="w.target_name" class="chip">{{ w.target_name }}</span>
                            </div>
                            <div v-if="w.error" class="font-mono-num text-xs break-all" style="color: var(--status-err)">
                              {{ w.error }}
                            </div>
                          </div>
                          <span v-if="w.release_date" class="font-mono-num shrink-0 text-xs" style="color: var(--text-muted)">
                            {{ w.release_date }}
                          </span>
                        </div>
                      </div>
                    </div>

                    <!-- Dry-Run Pending Groups -->
                    <div v-if="rec.dry_run_groups && rec.dry_run_groups.length > 0">
                      <div class="mb-2.5 flex items-center gap-2 text-sm font-semibold" style="color: var(--status-warn)">
                        <FlaskConical class="h-4 w-4" />
                        <span>{{ t('overview.dryRunGroupsTitle') }}</span>
                      </div>
                      <div class="grid grid-cols-1 gap-3 lg:grid-cols-2">
                        <div
                          v-for="(grp, gIdx) in rec.dry_run_groups"
                          :key="`${rec.id}-dry-${gIdx}`"
                          class="panel-sub p-3.5"
                          style="background-color: var(--bg-surface-1)"
                        >
                          <div class="mb-2 flex items-center justify-between gap-2">
                            <span class="text-sm font-semibold" style="color: var(--text-heading)">
                              {{ grp.target_name }}
                            </span>
                            <span class="chip font-mono-num">
                              {{ t('overview.dryRunGroupCount', { n: grp.codes.length }) }}
                            </span>
                          </div>
                          <div v-if="grp.root_path" class="mb-2 truncate font-mono-num text-xs" style="color: var(--text-muted)">
                            {{ grp.root_path }}
                          </div>
                          <div class="flex flex-wrap gap-1.5">
                            <span v-for="code in grp.codes" :key="code" class="code-chip">
                              {{ code }}
                            </span>
                          </div>
                        </div>
                      </div>
                    </div>

                    <!-- Friendly empty details -->
                    <div
                      v-if="!hasDetailContent(rec)"
                      class="rounded-lg px-4 py-3 text-sm"
                      style="background-color: var(--bg-surface-1); color: var(--text-muted); border: 1px dashed var(--border-strong)"
                    >
                      {{ t('overview.noNewWorksMessage') }}
                    </div>
                  </div>
                </td>
              </tr>
            </template>
          </tbody>
        </table>
      </div>

      <!-- Mobile Card List -->
      <div v-if="pagedRecords.length > 0" class="divide-y md:hidden" style="border-color: var(--border-hairline)">
        <div
          v-for="rec in pagedRecords"
          :key="`mob-${rec.id}`"
          class="p-4"
          style="border-bottom: 1px solid var(--border-hairline)"
        >
          <div class="flex items-start justify-between gap-2" @click="toggleExpand(rec.id)">
            <div class="min-w-0 space-y-1.5">
              <div class="flex flex-wrap items-center gap-1.5">
                <span
                  class="chip font-semibold"
                  :style="{
                    backgroundColor: getStatusMeta(rec.status).bg,
                    color: getStatusMeta(rec.status).color,
                    borderColor: 'transparent',
                  }"
                >
                  <component :is="getStatusMeta(rec.status).icon" class="h-3.5 w-3.5" />
                  {{ getStatusMeta(rec.status).label }}
                </span>
                <span class="chip" :style="getTriggerStyle(rec.trigger)">
                  {{ getTriggerLabel(rec.trigger) }}
                </span>
                <span
                  v-if="rec.dry_run"
                  class="chip"
                  style="background-color: var(--status-warn-soft); color: var(--status-warn); border-color: transparent"
                >
                  {{ t('overview.dryRunBadge') }}
                </span>
              </div>
              <div class="font-mono-num text-xs" style="color: var(--text-muted)">
                {{ formatDateTime(rec.started_at) }} | {{ formatDuration(rec.elapsed_seconds) }}
              </div>
            </div>

            <div class="flex items-center gap-1.5 shrink-0" @click.stop>
              <button
                type="button"
                class="btn !min-h-[32px] !px-2 !py-1"
                @click="toggleExpand(rec.id)"
              >
                <ChevronDown v-if="isExpanded(rec.id)" class="h-4 w-4" />
                <ChevronRight v-else class="h-4 w-4" />
              </button>
              <button
                type="button"
                class="btn btn-danger !min-h-[32px] !px-2 !py-1"
                @click="emit('delete-record', rec.id)"
              >
                <Trash2 class="h-3.5 w-3.5" />
              </button>
            </div>
          </div>

          <div v-if="rec.target_names && rec.target_names.length > 0" class="mt-2.5 flex flex-wrap gap-1.5">
            <span v-for="(target, idx) in rec.target_names" :key="`mob-${rec.id}-t-${idx}`" class="chip">
              {{ target }}
            </span>
          </div>

          <div class="mt-2.5 flex flex-wrap gap-1.5">
            <span
              v-if="rec.downloaded_count > 0"
              class="chip font-mono-num font-semibold"
              style="background-color: var(--status-ok-soft); color: var(--status-ok); border-color: transparent"
            >
              {{ t('overview.chipAdded', { n: rec.downloaded_count }) }}
            </span>
            <span v-else-if="!rec.dry_run" class="chip font-mono-num">
              {{ t('overview.chipNoAdded') }}
            </span>
            <span
              v-if="rec.failed_count > 0"
              class="chip font-mono-num font-semibold"
              style="background-color: var(--status-err-soft); color: var(--status-err); border-color: transparent"
            >
              {{ t('overview.chipFailed', { n: rec.failed_count }) }}
            </span>
            <span v-if="rec.skipped_count > 0" class="chip font-mono-num">
              {{ t('overview.chipSkipped', { n: rec.skipped_count }) }}
            </span>
            <span
              v-if="rec.local_synced_count > 0"
              class="chip font-mono-num"
              style="background-color: var(--primary-soft); color: var(--primary); border-color: transparent"
            >
              {{ t('overview.chipLocalSynced', { n: rec.local_synced_count }) }}
            </span>
          </div>

          <!-- Mobile Expanded Details -->
          <div v-if="isExpanded(rec.id)" class="mt-3 space-y-3 rounded-lg p-3" style="background-color: var(--bg-ground)">
            <div
              v-if="rec.error"
              class="rounded-lg p-2.5 text-xs break-all"
              style="background-color: var(--status-err-soft); color: var(--status-err)"
            >
              {{ rec.error }}
            </div>

            <div v-if="rec.downloaded_works && rec.downloaded_works.length > 0" class="space-y-2">
              <div class="text-xs font-semibold" style="color: var(--status-ok)">
                {{ t('overview.downloadedWorksTitle', { n: rec.downloaded_works.length }) }}
              </div>
              <div
                v-for="(w, wIdx) in rec.downloaded_works"
                :key="`mob-${rec.id}-dl-${wIdx}`"
                class="panel-sub p-2.5 space-y-1"
                style="background-color: var(--bg-surface-1)"
              >
                <div class="flex items-center justify-between gap-2">
                  <span class="code-chip">{{ w.code }}</span>
                  <span v-if="w.target_name" class="text-xs truncate" style="color: var(--text-muted)">
                    {{ w.target_name }}
                  </span>
                </div>
                <div class="text-xs font-medium" style="color: var(--text-heading)">
                  {{ w.title || '--' }}
                </div>
              </div>
            </div>

            <div v-if="rec.failed_works && rec.failed_works.length > 0" class="space-y-2">
              <div class="text-xs font-semibold" style="color: var(--status-err)">
                {{ t('overview.failedWorksTitle', { n: rec.failed_works.length }) }}
              </div>
              <div
                v-for="(w, fIdx) in rec.failed_works"
                :key="`mob-${rec.id}-fail-${fIdx}`"
                class="panel-sub p-2.5 space-y-1"
                style="background-color: var(--bg-surface-1)"
              >
                <span class="code-chip">{{ w.code }}</span>
                <div class="text-xs font-medium" style="color: var(--text-heading)">{{ w.title || '--' }}</div>
                <div v-if="w.error" class="font-mono-num text-xs break-all" style="color: var(--status-err)">
                  {{ w.error }}
                </div>
              </div>
            </div>

            <div v-if="rec.dry_run_groups && rec.dry_run_groups.length > 0" class="space-y-2">
              <div class="text-xs font-semibold" style="color: var(--status-warn)">
                {{ t('overview.dryRunGroupsTitle') }}
              </div>
              <div
                v-for="(grp, gIdx) in rec.dry_run_groups"
                :key="`mob-${rec.id}-dry-${gIdx}`"
                class="panel-sub p-2.5 space-y-1.5"
                style="background-color: var(--bg-surface-1)"
              >
                <div class="text-xs font-semibold" style="color: var(--text-heading)">{{ grp.target_name }}</div>
                <div class="flex flex-wrap gap-1">
                  <span v-for="code in grp.codes" :key="code" class="code-chip">{{ code }}</span>
                </div>
              </div>
            </div>

            <div v-if="!hasDetailContent(rec)" class="text-xs" style="color: var(--text-muted)">
              {{ t('overview.noNewWorksMessage') }}
            </div>
          </div>
        </div>
      </div>

      <!-- Pagination Bar -->
      <div
        v-if="totalFiltered > 0"
        class="flex flex-col gap-3 px-5 py-4 sm:flex-row sm:items-center sm:justify-between md:px-6"
        style="border-top: 1px solid var(--border-hairline)"
      >
        <div class="flex items-center gap-3 text-sm" style="color: var(--text-secondary)">
          <span>{{ t('overview.totalRecords', { n: totalFiltered }) }}</span>
          <div class="flex items-center gap-2">
            <span class="text-xs" style="color: var(--text-muted)">{{ t('overview.pageSize') }}</span>
            <select v-model.number="pageSize" class="input-base !w-auto !min-h-[32px] !py-1 !px-2.5 !text-xs">
              <option v-for="sz in VALID_PAGE_SIZES" :key="sz" :value="sz">{{ sz }}</option>
            </select>
          </div>
        </div>

        <div class="flex items-center gap-2">
          <button
            type="button"
            class="btn !min-h-[34px] !px-3 !py-1.5 !text-xs"
            :disabled="currentPage <= 1"
            @click="currentPage--"
          >
            <ChevronLeft class="h-4 w-4" />
            <span>{{ t('overview.prevPage') }}</span>
          </button>
          <span class="font-mono-num px-2 text-xs font-medium" style="color: var(--text-secondary)">
            {{ currentPage }} / {{ totalPages }}
          </span>
          <button
            type="button"
            class="btn !min-h-[34px] !px-3 !py-1.5 !text-xs"
            :disabled="currentPage >= totalPages"
            @click="currentPage++"
          >
            <span>{{ t('overview.nextPage') }}</span>
            <ChevronRight class="h-4 w-4" />
          </button>
        </div>
      </div>
    </MainCard>
  </div>
</template>
