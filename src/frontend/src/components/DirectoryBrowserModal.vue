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
    class="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4 backdrop-blur-[3px]"
    @click.self="emit('close')"
  >
    <div
      class="panel flex w-full max-w-2xl flex-col overflow-hidden rounded-2xl"
      style="box-shadow: var(--shadow-card); background-color: var(--bg-surface-1)"
    >
      <div
        class="flex items-center justify-between px-6 py-4"
        style="border-bottom: 1px solid var(--border-hairline)"
      >
        <h3 class="text-base font-semibold tracking-tight" style="color: var(--text-heading)">{{ t('dirBrowser.title') }}</h3>
        <button class="btn btn-outlined !p-2" @click="emit('close')">
          <X class="h-4 w-4" />
        </button>
      </div>

      <div class="flex items-center gap-3 px-6 py-3.5" style="border-bottom: 1px solid var(--border-hairline)">
        <button
          class="btn btn-outlined text-sm font-medium"
          :disabled="!parentPath || loading"
          @click="loadDir(parentPath)"
        >
          <ArrowUp class="h-4 w-4" />
          {{ t('dirBrowser.up') }}
        </button>
        <div
          class="font-mono-num flex-1 truncate rounded-lg px-3.5 py-2 text-sm"
          style="background-color: var(--bg-surface-2); color: var(--text-primary); border: 1px solid var(--border-hairline)"
          :title="currentPath"
        >
          {{ currentPath || '/' }}
        </div>
      </div>

      <div class="max-h-96 min-h-64 overflow-y-auto p-3">
        <div v-if="error" class="rounded-xl p-4 text-sm font-medium" style="background: var(--status-err-soft); color: var(--status-err)">
          {{ error }}
        </div>
        <div v-else-if="loading" class="p-12 text-center text-sm" style="color: var(--text-muted)">
          ...
        </div>
        <div v-else-if="entries.length === 0" class="p-12 text-center text-sm" style="color: var(--text-muted)">
          {{ t('dirBrowser.empty') }}
        </div>
        <div v-else class="flex flex-col gap-1">
          <button
            v-for="entry in entries"
            :key="entry.path"
            class="flex items-center gap-3 rounded-xl px-4 py-2.5 text-left text-sm font-medium transition-colors"
            style="color: var(--text-primary)"
            @click="loadDir(entry.path)"
          >
            <Folder class="h-4 w-4 shrink-0" style="color: var(--accent-text)" />
            <span class="truncate">{{ entry.name }}</span>
          </button>
        </div>
      </div>

      <div
        class="flex items-center justify-end gap-3 px-6 py-4"
        style="border-top: 1px solid var(--border-hairline)"
      >
        <button class="btn btn-outlined text-sm font-semibold" @click="emit('close')">
          {{ t('dirBrowser.cancel') }}
        </button>
        <button
          class="btn btn-primary text-sm font-semibold"
          :disabled="!currentPath"
          @click="emit('select', currentPath)"
        >
          <Check class="h-4 w-4" />
          {{ t('dirBrowser.select') }}
        </button>
      </div>
    </div>
  </div>
</template>
