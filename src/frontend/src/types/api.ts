export interface AsmrEndpoints {
  login: string
  playlists: string
  playlist_works: string
  work_info: string
  tracks: string
  search: string
}

export interface AsmrConfig {
  api_base_url: string
  username: string
  password: string
  page_size: number
  request_timeout_seconds: number
  tracks_version: number | null
  endpoints: AsmrEndpoints
}

export interface DownloadTarget {
  name: string
  root_path: string
  playlist_urls: string[]
  tags: string[]
  schedule_enabled: boolean
}

export interface DownloadConfig {
  path_template: string
  unknown_year_folder: string
  archive_path: string
  scan_local_before_download: boolean
  overwrite_existing: boolean
  save_metadata_json: boolean
  file_timeout_seconds: number
  chunk_size_bytes: number
  append_archive_on_success: boolean
  stop_on_error: boolean
  dry_run: boolean
  targets: DownloadTarget[]
}

export interface SchedulerConfig {
  enabled: boolean
  mode: 'interval' | 'daily' | 'cron'
  interval_minutes: number
  daily_time: string
  cron_expression: string
}

export interface ProxyConfig {
  enabled: boolean
  url: string
}

export interface AppConfig {
  language: string
  theme: 'dark' | 'light' | 'system'
  log_level: 'debug' | 'info' | 'warn' | 'error' | string
  log_retention_days: number
  task_history_limit: number
  proxy: ProxyConfig
  asmr: AsmrConfig
  download: DownloadConfig
  scheduler: SchedulerConfig
}

export interface SystemInfo {
  app_name: string
  display_name: string
  version: string
  mode: 'desktop' | 'server'
  os: string
  arch: string
  data_dir: string
  config_path: string
  logs_dir: string
}

export interface LogEntry {
  time: string
  level: string
  message: string
}

export interface DryRunGroup {
  target_index: number
  target_name: string
  root_path: string
  codes: string[]
}

export interface TaskStats {
  downloaded: number
  failed: number
  skipped: number
  local_synced: number
  elapsed_seconds: number
}

export interface LocalScanSummary {
  scanned_dirs: number
  local_found: number
  newly_archived: number
  total_archived: number
  scanned_at: string
}

export interface CleanIncompleteResult {
  scanned_dirs: number
  removed_dirs: string[]
  removed_codes: string[]
  archive_removed: number
}

export interface ProgressSnapshot {
  running: boolean
  dry_run: boolean
  trigger: string
  target_index: number
  target_total: number
  target_name: string
  target_found: number
  target_pending: number
  target_skipped: number
  work_index: number
  work_total: number
  work_code: string
  work_title: string
  work_release: string
  file_index: number
  file_count: number
  file_name: string
  file_downloaded: number
  file_total: number | null
  speed_bps: number
  last_stats: TaskStats | null
  last_ok: boolean | null
  last_cancelled: boolean
  last_error: string
  dry_run_pending: DryRunGroup[]
  local_scan: LocalScanSummary | null
}

export interface SchedulerStatus {
  enabled: boolean
  mode: string
  cron_spec: string
  next_run_at: string
  last_run_at: string
  last_result: string
  last_summary: string
  config_error: string
}

export interface StatusResponse {
  progress: ProgressSnapshot
  logs: LogEntry[]
  scheduler: SchedulerStatus
}

export interface ActionResult {
  ok: boolean
  message?: string
  error?: string
}

export interface ProxyTestResult {
  ok: boolean
  latency_ms: number
  speed_bps: number
  error?: string
}

export interface CronValidationResult {
  valid: boolean
  cron_spec: string
  next_run_at?: string
  error?: string
}

export interface CustomDownloadRequest {
  root_path: string
  mode: 'playlist' | 'tag'
  values: string[]
  path_template?: string
  unknown_year_folder?: string
  archive_path?: string
  dry_run?: boolean | null
}

export interface DirectoryEntry {
  name: string
  path: string
}

export interface DirectoryListResponse {
  current_path: string
  parent_path: string
  entries: DirectoryEntry[]
}

export interface TaskWorkItem {
  code: string
  title: string
  release_date: string
  target_name: string
  save_dir?: string
  error?: string
}

export interface TaskRecord {
  id: string
  trigger: 'manual' | 'custom' | 'schedule' | string
  dry_run: boolean
  status: 'success' | 'partial' | 'failed' | 'cancelled' | string
  started_at: string
  finished_at: string
  elapsed_seconds: number
  target_names: string[]
  downloaded_count: number
  failed_count: number
  skipped_count: number
  local_synced_count: number
  dry_run_pending_count: number
  error?: string
  downloaded_works: TaskWorkItem[]
  failed_works: TaskWorkItem[]
  dry_run_groups: DryRunGroup[]
}

export interface TaskHistorySummary {
  total_runs: number
  success_runs: number
  partial_runs: number
  failed_runs: number
  cancelled_runs: number
  total_downloaded: number
  total_failed: number
  last_run_at: string
}

export interface TaskHistoryResponse {
  records: TaskRecord[]
  summary: TaskHistorySummary
}
