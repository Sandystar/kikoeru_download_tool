<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Plus, Trash2, FolderOpen, Save, PlugZap, CheckCircle2, AlertCircle, ChevronDown, ChevronRight, Gauge } from 'lucide-vue-next'
import { api } from '../api/client'
import type { AppConfig } from '../types/api'
import MainCard from '../components/MainCard.vue'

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
  <div class="flex flex-col gap-5">
    <!-- Sub-tab header & global Save -->
    <MainCard :no-padding="true">
      <div class="flex flex-wrap items-center justify-between gap-3 px-6 py-4">
        <div class="flex items-center gap-1.5">
          <button
            class="rounded-lg px-4 py-2 text-sm font-semibold transition-colors"
            :style="
              activeTab === 'targets'
                ? { background: 'var(--bg-surface-2)', color: 'var(--text-heading)', border: '1px solid var(--border-hairline)' }
                : { color: 'var(--text-muted)' }
            "
            @click="activeTab = 'targets'"
          >
            {{ t('settings.tabTargets') }}
          </button>
          <button
            class="rounded-lg px-4 py-2 text-sm font-semibold transition-colors"
            :style="
              activeTab === 'site'
                ? { background: 'var(--bg-surface-2)', color: 'var(--text-heading)', border: '1px solid var(--border-hairline)' }
                : { color: 'var(--text-muted)' }
            "
            @click="activeTab = 'site'"
          >
            {{ t('settings.siteAndProxy') }}
          </button>
          <button
            class="rounded-lg px-4 py-2 text-sm font-semibold transition-colors"
            :style="
              activeTab === 'behavior'
                ? { background: 'var(--bg-surface-2)', color: 'var(--text-heading)', border: '1px solid var(--border-hairline)' }
                : { color: 'var(--text-muted)' }
            "
            @click="activeTab = 'behavior'"
          >
            {{ t('settings.tabBehavior') }}
          </button>
        </div>

        <button class="btn btn-primary text-sm font-semibold h-[38px]" :disabled="saving" @click="emit('save-config', draft)">
          <Save class="h-4 w-4" />
          {{ saving ? t('settings.saving') : t('settings.saveAll') }}
        </button>
      </div>
    </MainCard>

    <!-- Tab 1: Preset Targets -->
    <div v-if="activeTab === 'targets'" class="flex flex-col gap-4">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <button type="button" class="btn btn-outlined text-sm font-medium h-[38px]" @click="addTarget">
          <Plus class="h-4 w-4" />
          {{ t('settings.addTarget') }}
        </button>
        <div v-if="draft.download.targets.length > 0" class="flex items-center gap-2">
          <button type="button" class="btn btn-outlined !px-3 !py-1.5 text-xs font-medium h-[38px]" @click="setAllTargetsCollapsed(false)">
            {{ t('settings.expandAll') }}
          </button>
          <button type="button" class="btn btn-outlined !px-3 !py-1.5 text-xs font-medium h-[38px]" @click="setAllTargetsCollapsed(true)">
            {{ t('settings.collapseAll') }}
          </button>
        </div>
      </div>

      <div v-for="(target, idx) in draft.download.targets" :key="idx" class="panel overflow-hidden">
        <!-- Target Card Header -->
        <div
          class="flex cursor-pointer select-none items-center justify-between gap-4 px-6 py-4 transition-colors"
          :style="{
            borderBottom: collapsedTargets[idx] ? 'none' : '1px solid var(--border-hairline)',
            backgroundColor: 'var(--bg-surface-2)',
          }"
          @click="toggleTargetCollapse(idx)"
        >
          <div class="flex min-w-0 flex-1 items-center gap-3">
            <ChevronRight v-if="collapsedTargets[idx]" class="h-5 w-5 shrink-0" style="color: var(--text-secondary)" />
            <ChevronDown v-else class="h-5 w-5 shrink-0" style="color: var(--text-secondary)" />
            <span class="code-chip">#{{ idx + 1 }}</span>
            <span class="truncate text-sm font-semibold" style="color: var(--text-heading)">{{ target.name || `Target ${idx + 1}` }}</span>
            <span
              v-if="collapsedTargets[idx] && target.root_path"
              class="font-mono-num hidden truncate text-xs sm:inline"
              style="color: var(--text-muted)"
            >
              {{ target.root_path }}
            </span>
          </div>
          <div class="flex shrink-0 items-center gap-3">
            <span v-if="collapsedTargets[idx] && target.playlist_urls.length > 0" class="code-chip hidden md:inline-flex">
              {{ t('download.playlistsCount', { n: target.playlist_urls.length }) }}
            </span>
            <span v-if="collapsedTargets[idx] && target.tags.length > 0" class="code-chip hidden md:inline-flex">
              {{ t('download.tagsCount', { n: target.tags.length }) }}
            </span>
            <button
              type="button"
              class="btn btn-danger !px-3 !py-1.5 text-xs font-medium h-[38px]"
              @click.stop="removeTarget(idx)"
            >
              <Trash2 class="h-4 w-4" />
              {{ t('settings.deleteTarget') }}
            </button>
          </div>
        </div>

        <!-- Single-row Horizontal Form Grid -->
        <div v-show="!collapsedTargets[idx]" class="grid grid-cols-1 gap-5 p-6 xl:grid-cols-2">
          <!-- Target Name -->
          <div class="flex items-center gap-3 min-h-[42px]">
            <label class="w-36 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('settings.targetName') }}
            </label>
            <input v-model="target.name" class="input-base flex-1 min-w-0 h-[38px]" />
          </div>

          <!-- Root Path -->
          <div class="flex items-center gap-3 min-h-[42px]">
            <label class="w-36 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('settings.targetRootPath') }}
            </label>
            <input v-model="target.root_path" class="input-base flex-1 min-w-0 font-mono-num h-[38px]" />
            <button
              type="button"
              class="btn btn-outlined shrink-0 text-sm h-[38px] px-3"
              @click="emit('pick-directory', target.root_path, (p) => (target.root_path = p))"
            >
              <FolderOpen class="h-4 w-4" />
              {{ t('settings.browse') }}
            </button>
          </div>

          <!-- Playlist URLs -->
          <div class="flex items-start gap-3 min-h-[42px]">
            <label class="w-36 shrink-0 text-sm font-medium pt-2" style="color: var(--text-secondary)">
              {{ t('settings.targetPlaylists') }}
            </label>
            <textarea
              :value="target.playlist_urls.join('\n')"
              rows="4"
              class="input-base flex-1 min-w-0 font-mono-num resize-y"
              placeholder="https://example.com/playlist?id=..."
              @input="target.playlist_urls = linesToArray(($event.target as HTMLTextAreaElement).value)"
            />
          </div>

          <!-- Tags -->
          <div class="flex items-start gap-3 min-h-[42px]">
            <label class="w-36 shrink-0 text-sm font-medium pt-2" style="color: var(--text-secondary)">
              {{ t('settings.targetTags') }}
            </label>
            <textarea
              :value="target.tags.join('\n')"
              rows="4"
              class="input-base flex-1 min-w-0 font-mono-num resize-y"
              placeholder="$va:Example$"
              @input="target.tags = linesToArray(($event.target as HTMLTextAreaElement).value)"
            />
          </div>

          <!-- Schedule Enabled -->
          <div class="flex items-center gap-3 min-h-[42px] xl:col-span-2 panel-sub px-4 rounded-xl">
            <input v-model="target.schedule_enabled" type="checkbox" class="h-5 w-5 accent-[var(--accent)] rounded cursor-pointer" />
            <label
              class="cursor-pointer text-sm font-medium"
              style="color: var(--text-heading)"
              @click="target.schedule_enabled = !target.schedule_enabled"
            >
              {{ t('settings.targetSchedule') }}
            </label>
          </div>
        </div>
      </div>
    </div>

    <div v-else-if="activeTab === 'site'" class="flex flex-col gap-5">
      <MainCard :title="t('settings.tabSite')">
        <div class="flex flex-col gap-4">
          <div class="flex min-h-[42px] items-center gap-3">
            <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('settings.apiBaseUrl') }}
            </label>
            <input
              v-model="draft.asmr.api_base_url"
              class="input-base font-mono-num h-[38px] flex-1 min-w-0"
              placeholder="https://api.example.com"
            />
            <button
              type="button"
              class="btn btn-outlined h-[38px] shrink-0 text-sm font-medium"
              :disabled="testingConn"
              @click="testConnection"
            >
              <PlugZap class="h-4 w-4" />
              {{ testingConn ? t('settings.testing') : t('settings.testConnection') }}
            </button>
          </div>
          <div
            v-if="connResult"
            class="flex items-center gap-2 pl-40 text-sm font-medium"
            :style="{ color: connResult.ok ? 'var(--status-ok)' : 'var(--status-err)' }"
          >
            <CheckCircle2 v-if="connResult.ok" class="h-4 w-4 shrink-0" />
            <AlertCircle v-else class="h-4 w-4 shrink-0" />
            <span>{{ connResult.text }}</span>
          </div>

          <div class="grid grid-cols-1 gap-4 md:grid-cols-2">
            <div
              v-for="(_val, key) in (draft.asmr.endpoints as Record<string, string>)"
              :key="key"
              class="flex min-h-[42px] items-center gap-3"
            >
              <label
                class="font-mono-num w-40 shrink-0 text-xs font-semibold uppercase tracking-wider"
                style="color: var(--text-secondary)"
              >
                {{ key }}
              </label>
              <input
                v-model="(draft.asmr.endpoints as Record<string, string>)[key]"
                class="input-base font-mono-num h-[38px] flex-1 min-w-0"
                placeholder="/api/..."
              />
            </div>
          </div>

          <div class="grid grid-cols-1 gap-4 md:grid-cols-2">
            <div class="flex min-h-[42px] items-center gap-3">
              <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
                {{ t('settings.username') }}
              </label>
              <input v-model="draft.asmr.username" class="input-base h-[38px] flex-1 min-w-0" />
            </div>
            <div class="flex min-h-[42px] items-center gap-3">
              <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
                {{ t('settings.password') }}
              </label>
              <input v-model="draft.asmr.password" type="password" class="input-base h-[38px] flex-1 min-w-0" />
            </div>
            <div class="flex min-h-[42px] items-center gap-3">
              <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
                {{ t('settings.pageSize') }}
              </label>
              <input
                v-model.number="draft.asmr.page_size"
                type="number"
                min="1"
                max="200"
                class="input-base font-mono-num h-[38px] flex-1 min-w-0"
              />
            </div>
            <div class="flex min-h-[42px] items-center gap-3">
              <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
                {{ t('settings.requestTimeout') }}
              </label>
              <input
                v-model.number="draft.asmr.request_timeout_seconds"
                type="number"
                min="5"
                class="input-base font-mono-num h-[38px] flex-1 min-w-0"
              />
            </div>
            <div class="flex min-h-[42px] items-center gap-3 md:col-span-2">
              <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
                {{ t('settings.tracksVersion') }}
              </label>
              <input
                v-model.number="draft.asmr.tracks_version"
                type="number"
                min="1"
                class="input-base font-mono-num h-[38px] flex-1 min-w-0"
              />
            </div>
          </div>
        </div>
      </MainCard>

      <MainCard :title="t('settings.proxyTitle')">
        <div class="flex flex-col gap-4">
          <div class="panel-sub flex min-h-[42px] items-center justify-between gap-4 rounded-xl px-4 py-3">
            <label class="cursor-pointer text-sm font-semibold" style="color: var(--text-heading)">
              {{ t('settings.proxyEnabled') }}
            </label>
            <input
              v-model="draft.proxy.enabled"
              type="checkbox"
              class="h-5 w-5 shrink-0 cursor-pointer rounded accent-[var(--accent)]"
            />
          </div>

          <div class="flex min-h-[42px] items-center gap-3">
            <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('settings.proxyUrl') }}
            </label>
            <input
              v-model="draft.proxy.url"
              class="input-base font-mono-num h-[38px] flex-1 min-w-0"
              placeholder="http://127.0.0.1:7890"
            />
            <button
              type="button"
              class="btn btn-outlined h-[38px] shrink-0 text-sm font-medium"
              :disabled="testingProxy"
              @click="testProxy"
            >
              <Gauge class="h-4 w-4" />
              {{ testingProxy ? t('settings.testingProxy') : t('settings.testProxy') }}
            </button>
          </div>
          <div
            v-if="proxyResult"
            class="font-mono-num flex items-center gap-2 pl-40 text-sm font-medium"
            :style="{ color: proxyResult.ok ? 'var(--status-ok)' : 'var(--status-err)' }"
          >
            <CheckCircle2 v-if="proxyResult.ok" class="h-4 w-4 shrink-0" />
            <AlertCircle v-else class="h-4 w-4 shrink-0" />
            <span>{{ proxyResult.text }}</span>
          </div>
        </div>
      </MainCard>
    </div>

    <MainCard v-else :title="t('settings.tabBehavior')">
      <div class="flex flex-col gap-5">
        <div class="flex min-h-[42px] items-center gap-3">
          <label class="w-44 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
            {{ t('settings.pathTemplate') }}
          </label>
          <input v-model="draft.download.path_template" class="input-base font-mono-num h-[38px] flex-1 min-w-0" />
        </div>

        <div class="grid grid-cols-1 gap-4 md:grid-cols-2">
          <div class="flex min-h-[42px] items-center gap-3">
            <label class="w-44 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('settings.unknownYearFolder') }}
            </label>
            <input
              v-model="draft.download.unknown_year_folder"
              class="input-base font-mono-num h-[38px] flex-1 min-w-0"
            />
          </div>

          <div class="flex min-h-[42px] items-center gap-3">
            <label class="w-44 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('settings.archivePath') }}
            </label>
            <input
              v-model="draft.download.archive_path"
              class="input-base font-mono-num h-[38px] flex-1 min-w-0"
            />
          </div>

          <div class="flex min-h-[42px] items-center gap-3">
            <label class="w-44 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('settings.fileTimeout') }}
            </label>
            <input
              v-model.number="draft.download.file_timeout_seconds"
              type="number"
              min="10"
              class="input-base font-mono-num h-[38px] flex-1 min-w-0"
            />
          </div>

          <div class="flex min-h-[42px] items-center gap-3">
            <label class="w-44 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('settings.chunkSize') }}
            </label>
            <input
              v-model.number="draft.download.chunk_size_bytes"
              type="number"
              min="8192"
              step="8192"
              class="input-base font-mono-num h-[38px] flex-1 min-w-0"
            />
          </div>
        </div>

        <div class="grid grid-cols-1 gap-3 pt-2 md:grid-cols-2 xl:grid-cols-3">
          <div
            class="panel-sub flex h-12 cursor-pointer items-center justify-between rounded-lg px-4"
            @click="draft.download.scan_local_before_download = !draft.download.scan_local_before_download"
          >
            <span class="text-sm font-semibold" style="color: var(--text-heading)">
              {{ t('settings.scanLocalBefore') }}
            </span>
            <input
              v-model="draft.download.scan_local_before_download"
              type="checkbox"
              class="h-5 w-5 cursor-pointer rounded accent-[var(--accent)]"
              @click.stop
            />
          </div>

          <div
            class="panel-sub flex h-12 cursor-pointer items-center justify-between rounded-lg px-4"
            @click="draft.download.save_metadata_json = !draft.download.save_metadata_json"
          >
            <span class="text-sm font-semibold" style="color: var(--text-heading)">
              {{ t('settings.saveMetadataJson') }}
            </span>
            <input
              v-model="draft.download.save_metadata_json"
              type="checkbox"
              class="h-5 w-5 cursor-pointer rounded accent-[var(--accent)]"
              @click.stop
            />
          </div>

          <div
            class="panel-sub flex h-12 cursor-pointer items-center justify-between rounded-lg px-4"
            @click="draft.download.append_archive_on_success = !draft.download.append_archive_on_success"
          >
            <span class="text-sm font-semibold" style="color: var(--text-heading)">
              {{ t('settings.appendArchiveOnSuccess') }}
            </span>
            <input
              v-model="draft.download.append_archive_on_success"
              type="checkbox"
              class="h-5 w-5 cursor-pointer rounded accent-[var(--accent)]"
              @click.stop
            />
          </div>

          <div
            class="panel-sub flex h-12 cursor-pointer items-center justify-between rounded-lg px-4"
            @click="draft.download.overwrite_existing = !draft.download.overwrite_existing"
          >
            <span class="text-sm font-semibold" style="color: var(--text-heading)">
              {{ t('settings.overwriteExisting') }}
            </span>
            <input
              v-model="draft.download.overwrite_existing"
              type="checkbox"
              class="h-5 w-5 cursor-pointer rounded accent-[var(--accent)]"
              @click.stop
            />
          </div>

          <div
            class="panel-sub flex h-12 cursor-pointer items-center justify-between rounded-lg px-4"
            @click="draft.download.stop_on_error = !draft.download.stop_on_error"
          >
            <span class="text-sm font-semibold" style="color: var(--text-heading)">
              {{ t('settings.stopOnError') }}
            </span>
            <input
              v-model="draft.download.stop_on_error"
              type="checkbox"
              class="h-5 w-5 cursor-pointer rounded accent-[var(--accent)]"
              @click.stop
            />
          </div>

          <div
            class="panel-sub flex h-12 cursor-pointer items-center justify-between rounded-lg px-4"
            @click="draft.download.dry_run = !draft.download.dry_run"
          >
            <span class="text-sm font-semibold" style="color: var(--text-heading)">
              {{ t('settings.dryRun') }}
            </span>
            <input
              v-model="draft.download.dry_run"
              type="checkbox"
              class="h-5 w-5 cursor-pointer rounded accent-[var(--accent)]"
              @click.stop
            />
          </div>
        </div>
      </div>
    </MainCard>
  </div>
</template>
