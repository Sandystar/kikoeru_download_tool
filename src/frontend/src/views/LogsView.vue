<script setup lang="ts">
import { ref, computed, watch, nextTick } from 'vue'
import { useI18n } from 'vue-i18n'
import MainCard from '../components/MainCard.vue'
import type { LogEntry } from '../types/api'
import { Search, Trash2, Copy, Check, ArrowDownToLine } from 'lucide-vue-next'

const props = defineProps<{
  logs: LogEntry[]
}>()

const emit = defineEmits<{
  (e: 'clear-logs'): void
}>()

const { t } = useI18n()

const selectedLevel = ref<string>('all')
const searchQuery = ref<string>('')
const autoScroll = ref<boolean>(true)
const copied = ref<boolean>(false)
const logContainerRef = ref<HTMLElement | null>(null)

const levels = [
  { key: 'all', labelKey: 'logs.all' },
  { key: 'info', labelKey: 'INFO' },
  { key: 'warn', labelKey: 'WARN' },
  { key: 'error', labelKey: 'ERROR' },
  { key: 'debug', labelKey: 'DEBUG' }
]

const filteredLogs = computed(() => {
  return props.logs.filter(log => {
    // Level filter
    if (selectedLevel.value !== 'all') {
      if (log.level.toUpperCase() !== selectedLevel.value.toUpperCase()) {
        return false
      }
    }
    // Search filter
    if (searchQuery.value.trim()) {
      const q = searchQuery.value.toLowerCase()
      const matchMsg = log.message.toLowerCase().includes(q)
      const matchTime = log.time.toLowerCase().includes(q)
      const matchLevel = log.level.toLowerCase().includes(q)
      if (!matchMsg && !matchTime && !matchLevel) {
        return false
      }
    }
    return true
  })
})

const scrollToBottom = () => {
  if (!autoScroll.value) return
  nextTick(() => {
    if (logContainerRef.value) {
      logContainerRef.value.scrollTop = logContainerRef.value.scrollHeight
    }
  })
}

watch(
  () => props.logs.length,
  () => {
    scrollToBottom()
  }
)

const handleCopy = async () => {
  try {
    const text = filteredLogs.value
      .map(l => `[${l.time}] [${l.level}] ${l.message}`)
      .join('\n')
    await navigator.clipboard.writeText(text)
    copied.value = true
    setTimeout(() => {
      copied.value = false
    }, 2000)
  } catch (e) {
    console.error('Failed to copy logs', e)
  }
}

const getLevelBadgeClass = (level: string) => {
  const l = level.toUpperCase()
  if (l === 'INFO') return 'bg-blue-500/10 text-blue-400 border-blue-500/20'
  if (l === 'WARN' || l === 'WARNING') return 'bg-amber-500/10 text-amber-400 border-amber-500/20'
  if (l === 'ERROR' || l === 'FATAL') return 'bg-rose-500/10 text-rose-400 border-rose-500/20'
  if (l === 'DEBUG') return 'bg-purple-500/10 text-purple-400 border-purple-500/20'
  return 'bg-slate-500/10 text-slate-400 border-slate-500/20'
}
</script>

<template>
  <MainCard :title="t('nav.logs')">
    <div class="flex flex-col h-full gap-3">
      <!-- #secondary horizontal toolbar (all uniform height 38px) -->
      <div class="flex flex-wrap items-center justify-between gap-2.5 bg-slate-800/40 px-3 py-2 rounded-xl border border-slate-700/50">
        <!-- Level filter pills -->
        <div class="flex items-center gap-1.5 flex-wrap">
          <button
            v-for="lvl in levels"
            :key="lvl.key"
            @click="selectedLevel = lvl.key"
            class="px-3 h-[38px] text-xs font-medium rounded-lg transition-all flex items-center justify-center border"
            :class="
              selectedLevel === lvl.key
                ? 'bg-primary-600 text-white border-primary-500 shadow-sm'
                : 'bg-slate-800/80 text-slate-300 border-slate-700/60 hover:bg-slate-700/60 hover:text-white'
            "
          >
            {{ lvl.key === 'all' ? t(lvl.labelKey) : lvl.labelKey }}
          </button>
        </div>

        <!-- Right actions toolbar -->
        <div class="flex items-center gap-2 flex-wrap ml-auto">
          <!-- Search input (w-56 md:w-72, placeholder t('logs.searchPlaceholder')) -->
          <div class="relative w-56 md:w-72 h-[38px]">
            <Search class="absolute left-3 top-1/2 -translate-y-1/2 w-4 h-4 text-slate-400" />
            <input
              v-model="searchQuery"
              type="text"
              :placeholder="t('logs.searchPlaceholder')"
              class="input-base h-full w-full pl-9 pr-3 text-xs"
            />
          </div>

          <!-- Auto-scroll toggle button -->
          <button
            @click="autoScroll = !autoScroll"
            class="px-3 h-[38px] text-xs font-medium rounded-lg transition-all flex items-center gap-1.5 border"
            :class="
              autoScroll
                ? 'bg-primary-500/20 text-primary-300 border-primary-500/40'
                : 'bg-slate-800/80 text-slate-400 border-slate-700/60 hover:bg-slate-700/60 hover:text-slate-200'
            "
            :title="t('logs.autoScroll')"
          >
            <ArrowDownToLine class="w-3.5 h-3.5" />
            <span class="hidden sm:inline">{{ t('logs.autoScroll') }}</span>
          </button>

          <!-- Copy button -->
          <button
            @click="handleCopy"
            class="btn btn-outlined h-[38px] px-3 text-xs"
            :title="t('logs.copy')"
          >
            <Check v-if="copied" class="w-3.5 h-3.5 text-emerald-400" />
            <Copy v-else class="w-3.5 h-3.5 text-slate-400" />
            <span class="hidden sm:inline">{{ copied ? t('logs.copied') : t('logs.copy') }}</span>
          </button>

          <!-- Clear logs button (btn-danger) -->
          <button
            @click="emit('clear-logs')"
            class="btn btn-danger h-[38px] px-3 text-xs"
            :title="t('logs.clear')"
          >
            <Trash2 class="w-3.5 h-3.5" />
            <span class="hidden sm:inline">{{ t('logs.clear') }}</span>
          </button>
        </div>
      </div>

      <div
        ref="logContainerRef"
        class="panel-sub flex h-[calc(100vh-240px)] min-h-[420px] w-full flex-col gap-1 overflow-y-auto p-3 font-mono text-xs select-text"
      >
        <template v-if="filteredLogs.length > 0">
          <div
            v-for="(log, idx) in filteredLogs"
            :key="idx"
            class="group flex items-start gap-2 rounded px-2 py-0.5 leading-relaxed transition-colors hover:bg-slate-900/60"
          >
            <span class="w-8 shrink-0 select-none pt-0.5 text-right text-slate-600">{{ idx + 1 }}</span>
            <span class="shrink-0 select-none pt-0.5 text-slate-500">{{ log.time }}</span>
            <!-- Level chip -->
            <span
              class="px-1.5 py-0.5 text-[10px] font-semibold rounded border shrink-0 select-none uppercase"
              :class="getLevelBadgeClass(log.level)"
            >
              {{ log.level }}
            </span>
            <!-- Message -->
            <span class="text-slate-200 break-all whitespace-pre-wrap flex-1">{{ log.message }}</span>
          </div>
        </template>
        <div v-else class="flex flex-col items-center justify-center h-full text-slate-500 gap-2 select-none">
          <RefreshCw class="w-6 h-6 animate-spin opacity-40" />
          <span>{{ t('logs.empty') }}</span>
        </div>
      </div>
    </div>
  </MainCard>
</template>
