<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Folder, ArrowUp, X, Check } from 'lucide-vue-next'
import { api } from '../api/client'
import type { DirectoryEntry } from '../types/api'

const props = defineProps<{
  open: boolean
  initialPath?: string
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'select', path: string): void
}>()

const { t } = useI18n()

const currentPath = ref('')
const parentPath = ref('')
const entries = ref<DirectoryEntry[]>([])
const loading = ref(false)
const error = ref('')

async function loadDir(path: string) {
  loading.value = true
  error.value = ''
  try {
    const res = await api.listDirectory(path)
    currentPath.value = res.current_path
    parentPath.value = res.parent_path
    entries.value = res.entries || []
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    loading.value = false
  }
}

watch(
  () => props.open,
  (isOpen) => {
    if (isOpen) {
      loadDir(props.initialPath || '')
    }
  }
)
</script>

<template>
  <div
    v-if="open"
    class="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4 backdrop-blur-[2px]"
    @click.self="emit('close')"
  >
    <div class="panel flex w-full max-w-lg flex-col overflow-hidden">
      <div
        class="flex items-center justify-between px-4 py-3"
        style="border-bottom: 1px solid var(--border-hairline)"
      >
        <h3 class="text-sm font-semibold tracking-tight">{{ t('dirBrowser.title') }}</h3>
        <button class="btn !p-1.5" @click="emit('close')">
          <X class="h-4 w-4" />
        </button>
      </div>

      <div class="flex items-center gap-2 px-4 py-2.5" style="border-bottom: 1px solid var(--border-hairline)">
        <button
          class="btn !px-2.5 !py-1.5 text-xs"
          :disabled="!parentPath || loading"
          @click="loadDir(parentPath)"
        >
          <ArrowUp class="h-3.5 w-3.5" />
          {{ t('dirBrowser.up') }}
        </button>
        <div
          class="font-mono-num flex-1 truncate rounded px-2.5 py-1 text-xs"
          style="background-color: var(--bg-surface-2); color: var(--text-secondary)"
          :title="currentPath"
        >
          {{ currentPath || '/' }}
        </div>
      </div>

      <div class="max-h-72 min-h-48 overflow-y-auto p-2">
        <div v-if="error" class="rounded p-3 text-xs" style="background: var(--status-err-soft); color: var(--status-err)">
          {{ error }}
        </div>
        <div v-else-if="loading" class="p-6 text-center text-xs" style="color: var(--text-muted)">
          ...
        </div>
        <div v-else-if="entries.length === 0" class="p-6 text-center text-xs" style="color: var(--text-muted)">
          {{ t('dirBrowser.empty') }}
        </div>
        <div v-else class="flex flex-col gap-0.5">
          <button
            v-for="entry in entries"
            :key="entry.path"
            class="flex items-center gap-2.5 rounded-md px-3 py-2 text-left text-xs transition-colors hover:bg-[var(--bg-surface-2)]"
            @click="loadDir(entry.path)"
          >
            <Folder class="h-4 w-4 shrink-0" style="color: var(--accent-text)" />
            <span class="truncate">{{ entry.name }}</span>
          </button>
        </div>
      </div>

      <div
        class="flex items-center justify-end gap-2 px-4 py-3"
        style="border-top: 1px solid var(--border-hairline)"
      >
        <button class="btn text-xs" @click="emit('close')">
          {{ t('dirBrowser.cancel') }}
        </button>
        <button
          class="btn btn-primary text-xs"
          :disabled="!currentPath"
          @click="emit('select', currentPath)"
        >
          <Check class="h-3.5 w-3.5" />
          {{ t('dirBrowser.select') }}
        </button>
      </div>
    </div>
  </div>
</template>
