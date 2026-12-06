<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Plus, Trash2, FolderOpen, Save, PlugZap, CheckCircle2, AlertCircle, ChevronDown, ChevronRight, Gauge } from 'lucide-vue-next'
import { api } from '../api/client'
import type { AppConfig } from '../types/api'

const props = defineProps<{
  config: AppConfig
  saving: boolean
}>()

const emit = defineEmits<{
  (e: 'save-config', next: AppConfig): void
  (e: 'pick-directory', currentPath: string, onPicked: (path: string) => void): void
}>()

const { t } = useI18n()

function cloneConfig(val: AppConfig): AppConfig {
  return JSON.parse(JSON.stringify(val))
}

const activeTab = ref<'targets' | 'site' | 'behavior'>('targets')
const draft = ref<AppConfig>(cloneConfig(props.config))
const collapsedTargets = ref<Record<number, boolean>>({})
const testingConn = ref(false)
const connResult = ref<{ ok: boolean; text: string } | null>(null)
const testingProxy = ref(false)
const proxyResult = ref<{ ok: boolean; text: string } | null>(null)

watch(
  () => props.config,
  (val) => {
    draft.value = cloneConfig(val)
  },
  { deep: true }
)

function toggleTargetCollapse(index: number) {
  collapsedTargets.value[index] = !collapsedTargets.value[index]
}

function setAllTargetsCollapsed(collapsed: boolean) {
  const next: Record<number, boolean> = {}
  draft.value.download.targets.forEach((_, idx) => {
    next[idx] = collapsed
  })
  collapsedTargets.value = next
}

function addTarget() {
  const newIdx = draft.value.download.targets.length
  draft.value.download.targets.push({
    name: `Target ${newIdx + 1}`,
    root_path: './downloads/NewTarget',
    playlist_urls: [],
    tags: [],
    schedule_enabled: true,
  })
  collapsedTargets.value[newIdx] = false
}

function removeTarget(index: number) {
  draft.value.download.targets.splice(index, 1)
  const rebuilt: Record<number, boolean> = {}
  Object.entries(collapsedTargets.value).forEach(([k, v]) => {
    const num = Number(k)
    if (num < index) rebuilt[num] = v
    else if (num > index) rebuilt[num - 1] = v
  })
  collapsedTargets.value = rebuilt
}

function linesToArray(text: string): string[] {
  return text
    .split(/\r?\n/)
    .map((s) => s.trim())
    .filter(Boolean)
}

async function testConnection() {
  testingConn.value = true
  connResult.value = null
  try {
    const res = await api.testConnection(draft.value.asmr)
    connResult.value = {
      ok: res.ok,
      text: res.ok ? res.message || 'OK' : res.error || 'Failed',
    }
  } catch (err) {
    connResult.value = {
      ok: false,
      text: err instanceof Error ? err.message : String(err),
    }
  } finally {
    testingConn.value = false
  }
}

function formatSpeed(bps: number): string {
  if (!bps || bps <= 0) return ''
  const kbps = bps / 1024
  if (kbps < 1024) return `${kbps.toFixed(1)} KB/s`
  return `${(kbps / 1024).toFixed(2)} MB/s`
}

async function testProxy() {
  testingProxy.value = true
  proxyResult.value = null
  try {
    const res = await api.testProxy(draft.value.proxy)
    if (res.ok) {
      const speedText = formatSpeed(res.speed_bps)
      proxyResult.value = {
        ok: true,
        text: speedText
          ? t('settings.proxyOkWithSpeed', { ms: res.latency_ms, speed: speedText })
          : t('settings.proxyOkNoSpeed', { ms: res.latency_ms }),
      }
    } else {
      proxyResult.value = { ok: false, text: res.error || 'Failed' }
    }
  } catch (err) {
    proxyResult.value = {
      ok: false,
      text: err instanceof Error ? err.message : String(err),
    }
  } finally {
    testingProxy.value = false
  }
}
</script>

<template>
  <div class="flex flex-col gap-4">
    <!-- Sub-tab header & global Save -->
    <div class="panel flex flex-wrap items-center justify-between gap-3 px-4 py-3">
      <div class="flex items-center gap-1">
        <button
          class="rounded-md px-3 py-1.5 text-xs font-medium transition-colors"
          :style="
            activeTab === 'targets'
              ? { background: 'var(--bg-surface-2)', color: 'var(--text-primary)' }
              : { color: 'var(--text-muted)' }
          "
          @click="activeTab = 'targets'"
        >
          {{ t('settings.tabTargets') }}
        </button>
        <button
          class="rounded-md px-3 py-1.5 text-xs font-medium transition-colors"
          :style="
            activeTab === 'site'
              ? { background: 'var(--bg-surface-2)', color: 'var(--text-primary)' }
              : { color: 'var(--text-muted)' }
          "
          @click="activeTab = 'site'"
        >
          {{ t('settings.tabSite') }}
        </button>
        <button
          class="rounded-md px-3 py-1.5 text-xs font-medium transition-colors"
          :style="
            activeTab === 'behavior'
              ? { background: 'var(--bg-surface-2)', color: 'var(--text-primary)' }
              : { color: 'var(--text-muted)' }
          "
          @click="activeTab = 'behavior'"
        >
          {{ t('settings.tabBehavior') }}
        </button>
      </div>

      <button class="btn btn-primary text-xs" :disabled="saving" @click="emit('save-config', draft)">
        <Save class="h-3.5 w-3.5" />
        {{ saving ? t('settings.saving') : t('settings.saveAll') }}
      </button>
    </div>

    <!-- Tab 1: Preset Targets (Vertical Row Layout: Label + Input + Action) -->
    <div v-if="activeTab === 'targets'" class="flex flex-col gap-3">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <button type="button" class="btn text-xs" @click="addTarget">
          <Plus class="h-3.5 w-3.5" />
          {{ t('settings.addTarget') }}
        </button>
        <div v-if="draft.download.targets.length > 0" class="flex items-center gap-2">
          <button type="button" class="btn !px-2.5 !py-1 text-xs" @click="setAllTargetsCollapsed(false)">
            {{ t('settings.expandAll') }}
          </button>
          <button type="button" class="btn !px-2.5 !py-1 text-xs" @click="setAllTargetsCollapsed(true)">
            {{ t('settings.collapseAll') }}
          </button>
        </div>
      </div>

      <div v-for="(target, idx) in draft.download.targets" :key="idx" class="panel overflow-hidden">
        <!-- Target Card Header (Click to collapse/expand) -->
        <div
          class="flex cursor-pointer select-none items-center justify-between gap-3 px-4 py-3 transition-colors hover:bg-[var(--bg-surface-3)]"
          :style="{
            borderBottom: collapsedTargets[idx] ? 'none' : '1px solid var(--border-hairline)',
            backgroundColor: 'var(--bg-surface-2)',
          }"
          @click="toggleTargetCollapse(idx)"
        >
          <div class="flex min-w-0 flex-1 items-center gap-2.5">
            <ChevronRight v-if="collapsedTargets[idx]" class="h-4 w-4 shrink-0" style="color: var(--text-secondary)" />
            <ChevronDown v-else class="h-4 w-4 shrink-0" style="color: var(--text-secondary)" />
            <span class="code-chip shrink-0 !text-[11px]">#{{ idx + 1 }}</span>
            <span class="truncate text-xs font-semibold">{{ target.name || `Target ${idx + 1}` }}</span>
            <span
              v-if="collapsedTargets[idx] && target.root_path"
              class="font-mono-num hidden truncate text-[11px] sm:inline"
              style="color: var(--text-muted)"
            >
              {{ target.root_path }}
            </span>
          </div>
          <div class="flex shrink-0 items-center gap-2">
            <span v-if="collapsedTargets[idx] && target.playlist_urls.length > 0" class="code-chip hidden !text-[11px] md:inline-flex">
              {{ t('download.playlistsCount', { n: target.playlist_urls.length }) }}
            </span>
            <span v-if="collapsedTargets[idx] && target.tags.length > 0" class="code-chip hidden !text-[11px] md:inline-flex">
              {{ t('download.tagsCount', { n: target.tags.length }) }}
            </span>
            <button
              type="button"
              class="btn btn-danger !px-2.5 !py-1 text-xs"
              @click.stop="removeTarget(idx)"
            >
              <Trash2 class="h-3.5 w-3.5" />
              {{ t('settings.deleteTarget') }}
            </button>
          </div>
        </div>

        <!-- Vertical Rows -->
        <div v-show="!collapsedTargets[idx]" class="flex flex-col divide-y divide-[var(--border-hairline)] px-5">
          <!-- Target Name -->
          <div class="flex flex-col gap-2 py-3.5 sm:flex-row sm:items-center sm:gap-4">
            <label class="text-xs font-medium sm:w-44 sm:shrink-0" style="color: var(--text-secondary)">
              {{ t('settings.targetName') }}
            </label>
            <div class="min-w-0 flex-1">
              <input v-model="target.name" class="input-base" />
            </div>
          </div>

          <!-- Root Path -->
          <div class="flex flex-col gap-2 py-3.5 sm:flex-row sm:items-center sm:gap-4">
            <label class="text-xs font-medium sm:w-44 sm:shrink-0" style="color: var(--text-secondary)">
              {{ t('settings.targetRootPath') }}
            </label>
            <div class="flex min-w-0 flex-1 items-center gap-2">
              <input v-model="target.root_path" class="input-base font-mono-num" />
              <button
                type="button"
                class="btn shrink-0 text-xs"
                @click="emit('pick-directory', target.root_path, (p) => (target.root_path = p))"
              >
                <FolderOpen class="h-3.5 w-3.5" />
                {{ t('settings.browse') }}
              </button>
            </div>
          </div>

          <!-- Playlist URLs -->
          <div class="flex flex-col gap-2 py-3.5 sm:flex-row sm:items-start sm:gap-4">
            <label class="text-xs font-medium sm:w-44 sm:shrink-0 sm:pt-2" style="color: var(--text-secondary)">
              {{ t('settings.targetPlaylists') }}
            </label>
            <div class="min-w-0 flex-1">
              <textarea
                :value="target.playlist_urls.join('\n')"
                rows="3"
                class="input-base font-mono-num resize-y"
                placeholder="https://example.com/playlist?id=..."
                @input="target.playlist_urls = linesToArray(($event.target as HTMLTextAreaElement).value)"
              />
            </div>
          </div>

          <!-- Tags -->
          <div class="flex flex-col gap-2 py-3.5 sm:flex-row sm:items-start sm:gap-4">
            <label class="text-xs font-medium sm:w-44 sm:shrink-0 sm:pt-2" style="color: var(--text-secondary)">
              {{ t('settings.targetTags') }}
            </label>
            <div class="min-w-0 flex-1">
              <textarea
                :value="target.tags.join('\n')"
                rows="3"
                class="input-base font-mono-num resize-y"
                placeholder="$va:Example$"
                @input="target.tags = linesToArray(($event.target as HTMLTextAreaElement).value)"
              />
            </div>
          </div>

          <!-- Schedule Enabled -->
          <div class="flex flex-col gap-2 py-3.5 sm:flex-row sm:items-center sm:gap-4">
            <label class="text-xs font-medium sm:w-44 sm:shrink-0" style="color: var(--text-secondary)">
              {{ t('settings.targetSchedule') }}
            </label>
            <div class="flex min-w-0 flex-1 items-center">
              <input v-model="target.schedule_enabled" type="checkbox" class="h-4 w-4 accent-[var(--accent)]" />
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- Tab 2: Site & API (Vertical Row Layout) -->
    <div v-else-if="activeTab === 'site'" class="flex flex-col gap-4">
      <section class="panel px-5">
        <div class="flex flex-col divide-y divide-[var(--border-hairline)]">
          <!-- API Base URL + Test Connection trailing button -->
          <div class="flex flex-col gap-2 py-3.5 sm:flex-row sm:items-start sm:gap-4">
            <label class="text-xs font-medium sm:w-44 sm:shrink-0 sm:pt-2" style="color: var(--text-secondary)">
              {{ t('settings.apiBaseUrl') }}
            </label>
            <div class="min-w-0 flex-1">
              <div class="flex items-center gap-2">
                <input
                  v-model="draft.asmr.api_base_url"
                  class="input-base font-mono-num"
                  placeholder="https://api.example.com"
                />
                <button type="button" class="btn shrink-0 text-xs" :disabled="testingConn" @click="testConnection">
                  <PlugZap class="h-3.5 w-3.5" />
                  {{ testingConn ? t('settings.testing') : t('settings.testConnection') }}
                </button>
              </div>
              <div
                v-if="connResult"
                class="mt-2 flex items-center gap-1.5 text-xs"
                :style="{ color: connResult.ok ? 'var(--status-ok)' : 'var(--status-err)' }"
              >
                <CheckCircle2 v-if="connResult.ok" class="h-3.5 w-3.5 shrink-0" />
                <AlertCircle v-else class="h-3.5 w-3.5 shrink-0" />
                <span>{{ connResult.text }}</span>
              </div>
            </div>
          </div>

          <!-- Username -->
          <div class="flex flex-col gap-2 py-3.5 sm:flex-row sm:items-center sm:gap-4">
            <label class="text-xs font-medium sm:w-44 sm:shrink-0" style="color: var(--text-secondary)">
              {{ t('settings.username') }}
            </label>
            <div class="min-w-0 flex-1">
              <input v-model="draft.asmr.username" class="input-base" />
            </div>
          </div>

          <!-- Password -->
          <div class="flex flex-col gap-2 py-3.5 sm:flex-row sm:items-center sm:gap-4">
            <label class="text-xs font-medium sm:w-44 sm:shrink-0" style="color: var(--text-secondary)">
              {{ t('settings.password') }}
            </label>
            <div class="min-w-0 flex-1">
              <input v-model="draft.asmr.password" type="password" class="input-base" />
            </div>
          </div>

          <!-- Page Size -->
          <div class="flex flex-col gap-2 py-3.5 sm:flex-row sm:items-center sm:gap-4">
            <label class="text-xs font-medium sm:w-44 sm:shrink-0" style="color: var(--text-secondary)">
              {{ t('settings.pageSize') }}
            </label>
            <div class="min-w-0 flex-1">
              <input v-model.number="draft.asmr.page_size" type="number" min="1" max="200" class="input-base font-mono-num" />
            </div>
          </div>

          <!-- Request Timeout -->
          <div class="flex flex-col gap-2 py-3.5 sm:flex-row sm:items-center sm:gap-4">
            <label class="text-xs font-medium sm:w-44 sm:shrink-0" style="color: var(--text-secondary)">
              {{ t('settings.requestTimeout') }}
            </label>
            <div class="min-w-0 flex-1">
              <input v-model.number="draft.asmr.request_timeout_seconds" type="number" min="5" class="input-base font-mono-num" />
            </div>
          </div>

          <!-- Tracks Version -->
          <div class="flex flex-col gap-2 py-3.5 sm:flex-row sm:items-center sm:gap-4">
            <label class="text-xs font-medium sm:w-44 sm:shrink-0" style="color: var(--text-secondary)">
              {{ t('settings.tracksVersion') }}
            </label>
            <div class="min-w-0 flex-1">
              <input v-model.number="draft.asmr.tracks_version" type="number" min="1" class="input-base font-mono-num" />
            </div>
          </div>
        </div>
      </section>

      <!-- Network Proxy Section -->
      <section class="panel px-5 py-4">
        <h3 class="mb-2 text-xs font-semibold uppercase tracking-wider" style="color: var(--text-secondary)">
          {{ t('settings.proxyTitle') }}
        </h3>
        <div class="flex flex-col divide-y divide-[var(--border-hairline)]">
          <label class="flex cursor-pointer flex-col gap-2 py-3.5 sm:flex-row sm:items-center sm:gap-4">
            <span class="text-xs font-medium sm:w-44 sm:shrink-0" style="color: var(--text-secondary)">
              {{ t('settings.proxyEnabled') }}
            </span>
            <div class="flex min-w-0 flex-1 items-center gap-3">
              <input v-model="draft.proxy.enabled" type="checkbox" class="h-4 w-4 shrink-0 accent-[var(--accent)]" />
              <span class="text-xs" style="color: var(--text-muted)">{{ t('settings.proxyEnabledDesc') }}</span>
            </div>
          </label>

          <div class="flex flex-col gap-2 py-3.5 sm:flex-row sm:items-start sm:gap-4">
            <label class="text-xs font-medium sm:w-44 sm:shrink-0 sm:pt-2" style="color: var(--text-secondary)">
              {{ t('settings.proxyUrl') }}
            </label>
            <div class="min-w-0 flex-1">
              <div class="flex items-center gap-2">
                <input
                  v-model="draft.proxy.url"
                  class="input-base font-mono-num"
                  placeholder="http://127.0.0.1:7890"
                />
                <button type="button" class="btn shrink-0 text-xs" :disabled="testingProxy" @click="testProxy">
                  <Gauge class="h-3.5 w-3.5" />
                  {{ testingProxy ? t('settings.testingProxy') : t('settings.testProxy') }}
                </button>
              </div>
              <div
                v-if="proxyResult"
                class="font-mono-num mt-2 flex items-center gap-1.5 text-xs"
                :style="{ color: proxyResult.ok ? 'var(--status-ok)' : 'var(--status-err)' }"
              >
                <CheckCircle2 v-if="proxyResult.ok" class="h-3.5 w-3.5 shrink-0" />
                <AlertCircle v-else class="h-3.5 w-3.5 shrink-0" />
                <span>{{ proxyResult.text }}</span>
              </div>
            </div>
          </div>
        </div>
      </section>

      <!-- Endpoints Section -->
      <section class="panel px-5 py-4">
        <h3 class="mb-2 text-xs font-semibold uppercase tracking-wider" style="color: var(--text-secondary)">
          {{ t('settings.endpoints') }}
        </h3>
        <div class="flex flex-col divide-y divide-[var(--border-hairline)]">
          <div class="flex flex-col gap-2 py-3 sm:flex-row sm:items-center sm:gap-4">
            <label class="font-mono-num text-xs sm:w-44 sm:shrink-0" style="color: var(--text-secondary)">login</label>
            <div class="min-w-0 flex-1">
              <input v-model="draft.asmr.endpoints.login" class="input-base font-mono-num" placeholder="/api/..." />
            </div>
          </div>
          <div class="flex flex-col gap-2 py-3 sm:flex-row sm:items-center sm:gap-4">
            <label class="font-mono-num text-xs sm:w-44 sm:shrink-0" style="color: var(--text-secondary)">playlist_works</label>
            <div class="min-w-0 flex-1">
              <input v-model="draft.asmr.endpoints.playlist_works" class="input-base font-mono-num" placeholder="/api/..." />
            </div>
          </div>
          <div class="flex flex-col gap-2 py-3 sm:flex-row sm:items-center sm:gap-4">
            <label class="font-mono-num text-xs sm:w-44 sm:shrink-0" style="color: var(--text-secondary)">work_info</label>
            <div class="min-w-0 flex-1">
              <input v-model="draft.asmr.endpoints.work_info" class="input-base font-mono-num" placeholder="/api/..." />
            </div>
          </div>
          <div class="flex flex-col gap-2 py-3 sm:flex-row sm:items-center sm:gap-4">
            <label class="font-mono-num text-xs sm:w-44 sm:shrink-0" style="color: var(--text-secondary)">tracks</label>
            <div class="min-w-0 flex-1">
              <input v-model="draft.asmr.endpoints.tracks" class="input-base font-mono-num" placeholder="/api/..." />
            </div>
          </div>
          <div class="flex flex-col gap-2 py-3 sm:flex-row sm:items-center sm:gap-4">
            <label class="font-mono-num text-xs sm:w-44 sm:shrink-0" style="color: var(--text-secondary)">search</label>
            <div class="min-w-0 flex-1">
              <input v-model="draft.asmr.endpoints.search" class="input-base font-mono-num" placeholder="/api/..." />
            </div>
          </div>
          <div class="flex flex-col gap-2 py-3 sm:flex-row sm:items-center sm:gap-4">
            <label class="font-mono-num text-xs sm:w-44 sm:shrink-0" style="color: var(--text-secondary)">playlists</label>
            <div class="min-w-0 flex-1">
              <input v-model="draft.asmr.endpoints.playlists" class="input-base font-mono-num" placeholder="/api/..." />
            </div>
          </div>
        </div>
      </section>
    </div>

    <!-- Tab 3: Download Behavior (Vertical Row Layout) -->
    <section v-else class="panel px-5">
      <div class="flex flex-col divide-y divide-[var(--border-hairline)]">
        <div class="flex flex-col gap-2 py-3.5 sm:flex-row sm:items-start sm:gap-4">
          <label class="text-xs font-medium sm:w-44 sm:shrink-0 sm:pt-2" style="color: var(--text-secondary)">
            {{ t('settings.pathTemplate') }}
          </label>
          <div class="min-w-0 flex-1">
            <input v-model="draft.download.path_template" class="input-base font-mono-num" />
            <p class="mt-1 text-[11px]" style="color: var(--text-muted)">{{ t('settings.pathTemplateHint') }}</p>
          </div>
        </div>

        <div class="flex flex-col gap-2 py-3.5 sm:flex-row sm:items-center sm:gap-4">
          <label class="text-xs font-medium sm:w-44 sm:shrink-0" style="color: var(--text-secondary)">
            {{ t('settings.unknownYearFolder') }}
          </label>
          <div class="min-w-0 flex-1">
            <input v-model="draft.download.unknown_year_folder" class="input-base font-mono-num" />
          </div>
        </div>

        <div class="flex flex-col gap-2 py-3.5 sm:flex-row sm:items-center sm:gap-4">
          <label class="text-xs font-medium sm:w-44 sm:shrink-0" style="color: var(--text-secondary)">
            {{ t('settings.archivePath') }}
          </label>
          <div class="min-w-0 flex-1">
            <input v-model="draft.download.archive_path" class="input-base font-mono-num" />
          </div>
        </div>

        <div class="flex flex-col gap-2 py-3.5 sm:flex-row sm:items-center sm:gap-4">
          <label class="text-xs font-medium sm:w-44 sm:shrink-0" style="color: var(--text-secondary)">
            {{ t('settings.fileTimeout') }}
          </label>
          <div class="min-w-0 flex-1">
            <input v-model.number="draft.download.file_timeout_seconds" type="number" min="10" class="input-base font-mono-num" />
          </div>
        </div>

        <div class="flex flex-col gap-2 py-3.5 sm:flex-row sm:items-center sm:gap-4">
          <label class="text-xs font-medium sm:w-44 sm:shrink-0" style="color: var(--text-secondary)">
            {{ t('settings.chunkSize') }}
          </label>
          <div class="min-w-0 flex-1">
            <input v-model.number="draft.download.chunk_size_bytes" type="number" min="8192" step="8192" class="input-base font-mono-num" />
          </div>
        </div>

        <label class="flex cursor-pointer flex-col gap-2 py-3.5 sm:flex-row sm:items-center sm:gap-4">
          <span class="text-xs font-medium sm:w-44 sm:shrink-0" style="color: var(--text-secondary)">
            {{ t('settings.scanLocalBefore') }}
          </span>
          <div class="flex min-w-0 flex-1 items-center gap-3">
            <input v-model="draft.download.scan_local_before_download" type="checkbox" class="h-4 w-4 shrink-0 accent-[var(--accent)]" />
            <span class="text-xs" style="color: var(--text-muted)">{{ t('settings.scanLocalBeforeDesc') }}</span>
          </div>
        </label>

        <label class="flex cursor-pointer flex-col gap-2 py-3.5 sm:flex-row sm:items-center sm:gap-4">
          <span class="text-xs font-medium sm:w-44 sm:shrink-0" style="color: var(--text-secondary)">
            {{ t('settings.saveMetadataJson') }}
          </span>
          <div class="flex min-w-0 flex-1 items-center">
            <input v-model="draft.download.save_metadata_json" type="checkbox" class="h-4 w-4 accent-[var(--accent)]" />
          </div>
        </label>

        <label class="flex cursor-pointer flex-col gap-2 py-3.5 sm:flex-row sm:items-center sm:gap-4">
          <span class="text-xs font-medium sm:w-44 sm:shrink-0" style="color: var(--text-secondary)">
            {{ t('settings.appendArchiveOnSuccess') }}
          </span>
          <div class="flex min-w-0 flex-1 items-center">
            <input v-model="draft.download.append_archive_on_success" type="checkbox" class="h-4 w-4 accent-[var(--accent)]" />
          </div>
        </label>

        <label class="flex cursor-pointer flex-col gap-2 py-3.5 sm:flex-row sm:items-center sm:gap-4">
          <span class="text-xs font-medium sm:w-44 sm:shrink-0" style="color: var(--text-secondary)">
            {{ t('settings.overwriteExisting') }}
          </span>
          <div class="flex min-w-0 flex-1 items-center">
            <input v-model="draft.download.overwrite_existing" type="checkbox" class="h-4 w-4 accent-[var(--accent)]" />
          </div>
        </label>

        <label class="flex cursor-pointer flex-col gap-2 py-3.5 sm:flex-row sm:items-center sm:gap-4">
          <span class="text-xs font-medium sm:w-44 sm:shrink-0" style="color: var(--text-secondary)">
            {{ t('settings.stopOnError') }}
          </span>
          <div class="flex min-w-0 flex-1 items-center">
            <input v-model="draft.download.stop_on_error" type="checkbox" class="h-4 w-4 accent-[var(--accent)]" />
          </div>
        </label>

        <label class="flex cursor-pointer flex-col gap-2 py-3.5 sm:flex-row sm:items-center sm:gap-4">
          <span class="text-xs font-medium sm:w-44 sm:shrink-0" style="color: var(--text-secondary)">
            {{ t('settings.dryRun') }}
          </span>
          <div class="flex min-w-0 flex-1 items-center">
            <input v-model="draft.download.dry_run" type="checkbox" class="h-4 w-4 accent-[var(--accent)]" />
          </div>
        </label>
      </div>
    </section>
  </div>
</template>
