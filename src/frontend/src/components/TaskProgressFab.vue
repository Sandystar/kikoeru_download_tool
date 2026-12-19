<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowUpRight, Square, Download } from 'lucide-vue-next'
import type { ProgressSnapshot } from '../types/api'

const props = defineProps<{
  progress: ProgressSnapshot
  visible: boolean
}>()

const emit = defineEmits<{
  (e: 'open-download'): void
  (e: 'stop'): void
}>()

const { t } = useI18n()

const filePct = computed(() => {
  if (!props.progress.file_total || props.progress.file_total <= 0) return 0
  return Math.min(100, Math.round((props.progress.file_downloaded / props.progress.file_total) * 100))
})

const workPct = computed(() => {
  if (!props.progress.work_total || props.progress.work_total <= 0) return 0
  return Math.min(100, Math.round((props.progress.work_index / props.progress.work_total) * 100))
})

const displayPct = computed(() => (props.progress.file_total ? filePct.value : workPct.value))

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
</script>

<template>
  <Transition
    enter-active-class="transition duration-200 ease-out"
    enter-from-class="translate-y-4 opacity-0"
    enter-to-class="translate-y-0 opacity-100"
    leave-active-class="transition duration-150 ease-in"
    leave-from-class="translate-y-0 opacity-100"
    leave-to-class="translate-y-4 opacity-0"
  >
    <div
      v-if="visible && progress.running"
      class="panel fixed bottom-5 right-5 z-40 w-80 p-4 md:w-96"
      style="border-color: var(--accent)"
    >
      <div class="flex items-start justify-between gap-3">
        <div class="flex min-w-0 items-center gap-2.5">
          <span
            class="relative flex h-9 w-9 shrink-0 items-center justify-center rounded-lg"
            style="background-color: var(--accent-soft); color: var(--accent-text)"
          >
            <Download class="h-4 w-4" />
            <span
              class="absolute -right-0.5 -top-0.5 h-2.5 w-2.5 animate-ping rounded-full"
              style="background-color: var(--status-ok)"
            />
            <span
              class="absolute -right-0.5 -top-0.5 h-2.5 w-2.5 rounded-full"
              style="background-color: var(--status-ok)"
            />
          </span>
          <div class="min-w-0">
            <div class="flex items-center gap-2">
              <span class="truncate text-sm font-semibold" style="color: var(--text-heading)">
                {{ progress.dry_run ? t('status.dryRun') : t('fab.runningTitle') }}
              </span>
              <span
                v-if="progress.target_name"
                class="chip truncate max-w-[120px]"
                style="background-color: var(--primary-soft); color: var(--primary); border-color: transparent"
              >
                {{ progress.target_name }}
              </span>
            </div>
            <div class="mt-0.5 truncate text-xs" style="color: var(--text-muted)">
              <template v-if="progress.work_code">
                <span class="font-mono-num font-medium" style="color: var(--accent-text)">
                  {{ progress.work_code }}
                </span>
                <span v-if="progress.work_title"> - {{ progress.work_title }}</span>
              </template>
              <template v-else>
                {{ t('fab.preparing') }}
              </template>
            </div>
          </div>
        </div>
      </div>

      <!-- Progress bar & speed -->
      <div class="mt-3">
        <div class="mb-1.5 flex items-center justify-between text-xs" style="color: var(--text-secondary)">
          <span class="truncate max-w-[65%]">
            <template v-if="progress.file_name">
              {{ progress.file_name }}
            </template>
            <template v-else-if="progress.work_total">
              {{ t('fab.workCounter', { cur: progress.work_index, total: progress.work_total }) }}
            </template>
            <template v-else>
              {{ t('fab.scanning') }}
            </template>
          </span>
          <span class="font-mono-num shrink-0 font-medium" style="color: var(--primary)">
            {{ formatSpeed(progress.speed_bps) }} | {{ displayPct }}%
          </span>
        </div>
        <div class="h-2 w-full overflow-hidden rounded-full" style="background-color: var(--bg-surface-3)">
          <div
            class="h-full rounded-full transition-all duration-300"
            :style="{
              width: `${Math.max(4, displayPct)}%`,
              background: 'linear-gradient(90deg, var(--primary), var(--accent))',
            }"
          />
        </div>
      </div>

      <!-- Actions -->
      <div class="mt-3 flex items-center justify-end gap-2">
        <button class="btn btn-outlined !min-h-[32px] !px-3 !py-1.5 !text-xs" @click="emit('open-download')">
          <ArrowUpRight class="h-3.5 w-3.5" />
          <span>{{ t('fab.openDownload') }}</span>
        </button>
        <button class="btn btn-danger !min-h-[32px] !px-3 !py-1.5 !text-xs" @click="emit('stop')">
          <Square class="h-3.5 w-3.5" />
          <span>{{ t('download.stop') }}</span>
        </button>
      </div>
    </div>
  </Transition>
</template>
