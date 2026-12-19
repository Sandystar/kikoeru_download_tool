import type {
  ActionResult,
  AppConfig,
  AsmrConfig,
  CleanIncompleteResult,
  CronValidationResult,
  CustomDownloadRequest,
  DirectoryListResponse,
  LocalScanSummary,
  ProxyConfig,
  ProxyTestResult,
  SchedulerConfig,
  SchedulerStatus,
  StatusResponse,
  SystemInfo,
  TaskHistoryResponse,
} from '../types/api'

declare global {
  interface Window {
    go?: {
      main?: {
        DesktopBridge?: Record<string, (...args: unknown[]) => Promise<unknown>>
      }
    }
    runtime?: {
      EventsOn: (eventName: string, callback: (data: Record<string, unknown>) => void) => () => void
    }
  }
}

/** Returns true when running inside the Wails native desktop container. */
export function isDesktopMode(): boolean {
  return Boolean(window.go?.main?.DesktopBridge)
}

/**
 * Unified backend RPC caller.
 * - Desktop mode: invokes Wails JS Binding directly over IPC (zero TCP ports).
 * - Web / Docker mode: transparently falls back to POST /api/<method>.
 */
export async function callBackend<T>(method: string, payload?: unknown): Promise<T> {
  if (isDesktopMode()) {
    const bridge = window.go?.main?.DesktopBridge
    const fn = bridge?.[method]
    if (typeof fn !== 'function') {
      throw new Error(`Desktop bridge method not found: ${method}`)
    }
    if (payload === undefined) {
      return (await fn()) as T
    }
    return (await fn(payload)) as T
  }

  const res = await fetch(`/api/${method}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: payload === undefined ? '{}' : JSON.stringify(payload),
  })

  const data = await res.json().catch(() => ({}))
  if (!res.ok) {
    throw new Error(data?.error || `HTTP ${res.status}`)
  }
  return data as T
}

/**
 * Subscribes to live backend events (download progress, logs, scheduler updates).
 * - Desktop mode: Wails EventsOn("app:event")
 * - Web / Docker mode: Server-Sent Events (/api/events) with automatic reconnect
 */
export function subscribeEvents(handler: (payload: Record<string, unknown>) => void): () => void {
  if (isDesktopMode() && window.runtime?.EventsOn) {
    return window.runtime.EventsOn('app:event', handler)
  }

  let closed = false
  let es: EventSource | null = null
  let retryTimer: number | null = null

  const connect = () => {
    if (closed) return
    es = new EventSource('/api/events')
    es.onmessage = (ev) => {
      try {
        const parsed = JSON.parse(ev.data)
        if (parsed && typeof parsed === 'object') {
          handler(parsed)
        }
      } catch {
        // ignore malformed frames
      }
    }
    es.onerror = () => {
      es?.close()
      es = null
      if (!closed) {
        retryTimer = window.setTimeout(connect, 2500)
      }
    }
  }

  connect()

  return () => {
    closed = true
    if (retryTimer !== null) {
      window.clearTimeout(retryTimer)
    }
    es?.close()
  }
}

// Strongly-typed convenience wrappers around callBackend
export const api = {
  getSystemInfo: () => callBackend<SystemInfo>('GetSystemInfo'),
  getConfig: () => callBackend<AppConfig>('GetConfig'),
  updateConfig: (cfg: AppConfig) => callBackend<AppConfig>('UpdateConfig', cfg),
  testConnection: (asmr: AsmrConfig) => callBackend<ActionResult>('TestConnection', asmr),
  testProxy: (proxy: ProxyConfig) => callBackend<ProxyTestResult>('TestProxy', proxy),
  getStatus: () => callBackend<StatusResponse>('GetStatus'),
  clearLogs: () => callBackend<ActionResult>('ClearLogs'),
  startBatch: (names: string[]) => callBackend<ActionResult>('StartBatch', names),
  startCustom: (req: CustomDownloadRequest) => callBackend<ActionResult>('StartCustom', req),
  stopDownload: () => callBackend<ActionResult>('StopDownload'),
  scanLocalNow: () => callBackend<LocalScanSummary>('ScanLocalNow'),
  cleanIncompleteNow: () => callBackend<CleanIncompleteResult>('CleanIncompleteNow'),
  getSchedulerStatus: () => callBackend<SchedulerStatus>('GetSchedulerStatus'),
  validateCron: (cfg: SchedulerConfig) => callBackend<CronValidationResult>('ValidateCron', cfg),
  triggerScheduledNow: () => callBackend<ActionResult>('TriggerScheduledNow'),
  chooseDirectory: () => callBackend<string>('ChooseDirectory'),
  listDirectory: (path: string) =>
    isDesktopMode()
      ? callBackend<DirectoryListResponse>('ListDirectory', path)
      : callBackend<DirectoryListResponse>('ListDirectory', { path }),
  getTaskHistory: () => callBackend<TaskHistoryResponse>('GetTaskHistory'),
  deleteTaskHistory: (id: string) =>
    isDesktopMode()
      ? callBackend<ActionResult>('DeleteTaskHistory', id)
      : callBackend<ActionResult>('DeleteTaskHistory', { id }),
  clearTaskHistory: () => callBackend<ActionResult>('ClearTaskHistory'),
}
