package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"kikoeru_download_tool/internal/config"
	"kikoeru_download_tool/internal/kikoeru"
	"kikoeru_download_tool/internal/logger"
	"kikoeru_download_tool/internal/version"
)

const maxLogHistory = 500

// SystemInfo describes runtime environment and portable paths.
type SystemInfo struct {
	AppName     string `json:"app_name"`
	DisplayName string `json:"display_name"`
	Version     string `json:"version"`
	Mode        string `json:"mode"` // "desktop" | "server"
	OS          string `json:"os"`
	Arch        string `json:"arch"`
	DataDir     string `json:"data_dir"`
	ConfigPath  string `json:"config_path"`
	LogsDir     string `json:"logs_dir"`
}

// LogEntry is a single UI-facing log line retained in memory.
type LogEntry struct {
	Time    string `json:"time"`
	Level   string `json:"level"`
	Message string `json:"message"`
}

// ProgressSnapshot captures the live state of a running or recently finished download session.
type ProgressSnapshot struct {
	Running        bool                   `json:"running"`
	DryRun         bool                   `json:"dry_run"`
	Trigger        string                 `json:"trigger"`
	TargetIndex    int                    `json:"target_index"`
	TargetTotal    int                    `json:"target_total"`
	TargetName     string                 `json:"target_name"`
	TargetFound    int                    `json:"target_found"`
	TargetPending  int                    `json:"target_pending"`
	TargetSkipped  int                    `json:"target_skipped"`
	WorkIndex      int                    `json:"work_index"`
	WorkTotal      int                    `json:"work_total"`
	WorkCode       string                 `json:"work_code"`
	WorkTitle      string                 `json:"work_title"`
	WorkRelease    string                 `json:"work_release"`
	FileIndex      int                    `json:"file_index"`
	FileCount      int                    `json:"file_count"`
	FileName       string                 `json:"file_name"`
	FileDownloaded int64                  `json:"file_downloaded"`
	FileTotal      *int64                 `json:"file_total"`
	SpeedBPS       float64                `json:"speed_bps"`
	LastStats      *kikoeru.TaskStats     `json:"last_stats"`
	LastOK         *bool                  `json:"last_ok"`
	LastCancelled  bool                   `json:"last_cancelled"`
	LastError      string                 `json:"last_error"`
	DryRunPending  []kikoeru.DryRunGroup  `json:"dry_run_pending"`
	LocalScan      *LocalScanSummary      `json:"local_scan"`
}

// LocalScanSummary summarizes the latest pre-download local scan.
type LocalScanSummary struct {
	ScannedDirs   int    `json:"scanned_dirs"`
	LocalFound    int    `json:"local_found"`
	NewlyArchived int    `json:"newly_archived"`
	TotalArchived int    `json:"total_archived"`
	ScannedAt     string `json:"scanned_at"`
}

// StatusResponse bundles current progress, recent logs, and scheduler status.
type StatusResponse struct {
	Progress  ProgressSnapshot        `json:"progress"`
	Logs      []LogEntry              `json:"logs"`
	Scheduler kikoeru.SchedulerStatus `json:"scheduler"`
}

// CustomDownloadRequest defines a one-off custom download task.
type CustomDownloadRequest struct {
	RootPath          string   `json:"root_path"`
	Mode              string   `json:"mode"` // "playlist" | "tag"
	Values            []string `json:"values"`
	PathTemplate      string   `json:"path_template"`
	UnknownYearFolder string   `json:"unknown_year_folder"`
	ArchivePath       string   `json:"archive_path"`
	DryRun            *bool    `json:"dry_run"`
}

// DirectoryEntry represents one directory in the server-side directory browser.
type DirectoryEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// DirectoryListResponse is returned by ListDirectory for Web/Docker path picking.
type DirectoryListResponse struct {
	CurrentPath string           `json:"current_path"`
	ParentPath  string           `json:"parent_path"`
	Entries     []DirectoryEntry `json:"entries"`
}

// ActionResult is a simple uniform result object.
type ActionResult struct {
	OK      bool   `json:"ok"`
	Message string `json:"message,omitempty"`
	Error   string `json:"error,omitempty"`
}

// ProxyTestResult reports proxy connectivity, latency (ms), and download speed (bytes/sec).
type ProxyTestResult struct {
	OK        bool    `json:"ok"`
	LatencyMS int64   `json:"latency_ms"`
	SpeedBPS  float64 `json:"speed_bps"`
	Error     string  `json:"error,omitempty"`
}

// CronValidationResult reports cron validation outcome and next run time.
type CronValidationResult struct {
	Valid     bool   `json:"valid"`
	CronSpec  string `json:"cron_spec"`
	NextRunAt string `json:"next_run_at,omitempty"`
	Error     string `json:"error,omitempty"`
}

// AppService encapsulates all core business logic, independent of Desktop/Web transport.
type AppService struct {
	mode       string
	dataDir    string
	cfgMgr     *config.Manager
	log        *logger.Logger
	scheduler  *kikoeru.Scheduler

	mu          sync.Mutex
	running     bool
	cancelFunc  context.CancelFunc
	progress    ProgressSnapshot
	logHistory  []LogEntry
	subscribers map[int]chan map[string]any
	nextSubID   int
	history     *TaskHistoryStore
	activeTask  *TaskRecord
	nextTaskSeq uint64

	// Optional hook injected by desktop mode for native folder picker; nil in server mode.
	NativeDirPicker func() (string, error)
}

// NewAppService initializes the service layer and starts the scheduler if configured.
func NewAppService(mode, dataDir string, cfgMgr *config.Manager, log *logger.Logger) *AppService {
	cfg := cfgMgr.GetConfig()
	s := &AppService{
		mode:        mode,
		dataDir:     dataDir,
		cfgMgr:      cfgMgr,
		log:         log,
		subscribers: make(map[int]chan map[string]any),
		history:     NewTaskHistoryStore(dataDir, cfg.TaskHistoryLimit),
		progress: ProgressSnapshot{
			DryRunPending: []kikoeru.DryRunGroup{},
		},
		logHistory: make([]LogEntry, 0, 64),
	}

	s.scheduler = kikoeru.NewScheduler(func() {
		s.handleScheduledTrigger()
	})

	if err := s.scheduler.ApplyConfig(cfg.Scheduler); err != nil {
		log.Slog().Warn("failed to initialize scheduler", "err", err)
	}
	return s
}

// Close releases background resources cleanly.
func (s *AppService) Close() {
	s.scheduler.Stop()
	s.mu.Lock()
	if s.cancelFunc != nil {
		s.cancelFunc()
	}
	s.mu.Unlock()
}

// GetSystemInfo returns version, runtime mode, and portable paths.
func (s *AppService) GetSystemInfo() SystemInfo {
	return SystemInfo{
		AppName:     version.AppName,
		DisplayName: version.DisplayName,
		Version:     version.Version,
		Mode:        s.mode,
		OS:          runtime.GOOS,
		Arch:        runtime.GOARCH,
		DataDir:     s.dataDir,
		ConfigPath:  s.cfgMgr.FilePath(),
		LogsDir:     config.GetLogsDir(s.dataDir),
	}
}

// GetConfig returns the current persisted configuration.
func (s *AppService) GetConfig() config.AppConfig {
	return s.cfgMgr.GetConfig()
}

// UpdateConfig validates, persists, and live-applies configuration changes.
func (s *AppService) UpdateConfig(next config.AppConfig) (config.AppConfig, error) {
	saved, err := s.cfgMgr.UpdateConfig(next)
	if err != nil {
		return config.AppConfig{}, err
	}
	s.log.UpdateSettings(saved.LogLevel, saved.LogRetentionDays)
	if err := s.history.SetMaxRecords(saved.TaskHistoryLimit); err != nil {
		s.log.Slog().Warn("failed to update task history limit", "err", err)
	}
	if schedErr := s.scheduler.ApplyConfig(saved.Scheduler); schedErr != nil {
		s.log.Slog().Warn("scheduler config error after update", "err", schedErr)
	}
	s.broadcast(map[string]any{
		"type":      "scheduler_updated",
		"scheduler": s.scheduler.Status(),
	})
	return saved, nil
}

// TestConnection verifies ASMR API login with the supplied AsmrConfig using current proxy settings.
func (s *AppService) TestConnection(asmr config.AsmrConfig) ActionResult {
	tmp := config.DefaultConfig()
	tmp.Asmr = asmr
	if err := tmp.NormalizeAndValidate(); err != nil {
		return ActionResult{OK: false, Error: err.Error()}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	cfg := s.cfgMgr.GetConfig()
	client := kikoeru.NewAsmrClient(tmp.Asmr, cfg.Proxy)
	if err := client.Login(ctx); err != nil {
		return ActionResult{OK: false, Error: fmt.Sprintf("Connection failed: %v", err)}
	}
	user := tmp.Asmr.Username
	if user == "" {
		user = "(anonymous)"
	}
	return ActionResult{OK: true, Message: fmt.Sprintf("Login succeeded: %s", user)}
}

// TestProxy tests whether the given proxy URL is reachable, measuring RTT latency and download throughput.
func (s *AppService) TestProxy(proxyCfg config.ProxyConfig) ProxyTestResult {
	proxyURL := strings.TrimSpace(proxyCfg.URL)
	if proxyURL == "" {
		return ProxyTestResult{OK: false, Error: "Proxy URL cannot be empty"}
	}
	if !strings.HasPrefix(proxyURL, "http://") &&
		!strings.HasPrefix(proxyURL, "https://") &&
		!strings.HasPrefix(proxyURL, "socks5://") &&
		!strings.HasPrefix(proxyURL, "socks5h://") {
		return ProxyTestResult{OK: false, Error: "Proxy URL must start with http://, https://, or socks5://"}
	}

	// Force enabled=true for testing even before user toggles the switch on
	testCfg := config.ProxyConfig{Enabled: true, URL: proxyURL}
	client, err := kikoeru.NewHTTPClient(12*time.Second, testCfg)
	if err != nil {
		return ProxyTestResult{OK: false, Error: err.Error()}
	}

	// Step 1: Connectivity & latency probe
	probeURLs := []string{
		"https://cp.cloudflare.com/generate_204",
		"https://www.gstatic.com/generate_204",
	}
	var latencyMS int64
	var probeErr error
	connected := false

	for _, targetURL := range probeURLs {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
		start := time.Now()
		resp, err := client.Do(req)
		elapsed := time.Since(start)
		cancel()
		if err != nil {
			probeErr = err
			continue
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode >= 200 && resp.StatusCode < 400 {
			latencyMS = elapsed.Milliseconds()
			if latencyMS < 1 {
				latencyMS = 1
			}
			connected = true
			break
		}
		probeErr = fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	if !connected {
		return ProxyTestResult{
			OK:    false,
			Error: fmt.Sprintf("Proxy connection failed: %v", probeErr),
		}
	}

	// Step 2: Throughput probe (download 2MB via Cloudflare speed endpoint)
	var speedBPS float64
	speedCtx, speedCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer speedCancel()

	speedReq, _ := http.NewRequestWithContext(speedCtx, http.MethodGet, "https://speed.cloudflare.com/__down?bytes=2097152", nil)
	speedStart := time.Now()
	speedResp, err := client.Do(speedReq)
	if err == nil {
		n, _ := io.Copy(io.Discard, speedResp.Body)
		_ = speedResp.Body.Close()
		dur := time.Since(speedStart).Seconds()
		if n > 0 && dur > 0 {
			speedBPS = float64(n) / dur
		}
	}

	return ProxyTestResult{
		OK:        true,
		LatencyMS: latencyMS,
		SpeedBPS:  speedBPS,
	}
}

// GetStatus returns the full live snapshot (progress + recent logs + scheduler).
func (s *AppService) GetStatus() StatusResponse {
	s.mu.Lock()
	prog := s.progress
	logsCopy := append([]LogEntry{}, s.logHistory...)
	s.mu.Unlock()
	return StatusResponse{
		Progress:  prog,
		Logs:      logsCopy,
		Scheduler: s.scheduler.Status(),
	}
}

// ClearLogs clears the in-memory UI log buffer.
func (s *AppService) ClearLogs() ActionResult {
	s.mu.Lock()
	s.logHistory = s.logHistory[:0]
	s.mu.Unlock()
	return ActionResult{OK: true}
}

// GetTaskHistory returns persisted task execution records and summary metrics.
func (s *AppService) GetTaskHistory() TaskHistoryResponse {
	return s.history.List()
}

// DeleteTaskHistory deletes a single task execution record by ID.
func (s *AppService) DeleteTaskHistory(id string) ActionResult {
	id = strings.TrimSpace(id)
	if id == "" {
		return ActionResult{OK: false, Error: "Task record ID cannot be empty"}
	}
	deleted, err := s.history.Delete(id)
	if err != nil {
		return ActionResult{OK: false, Error: fmt.Sprintf("Failed to delete task record: %v", err)}
	}
	if !deleted {
		return ActionResult{OK: false, Error: "Task record not found"}
	}
	return ActionResult{OK: true}
}

// ClearTaskHistory deletes all persisted task execution records.
func (s *AppService) ClearTaskHistory() ActionResult {
	if err := s.history.Clear(); err != nil {
		return ActionResult{OK: false, Error: fmt.Sprintf("Failed to clear task history: %v", err)}
	}
	return ActionResult{OK: true}
}

// StartBatch starts a download session for the selected preset target names.
func (s *AppService) StartBatch(names []string) ActionResult {
	cfg := s.cfgMgr.GetConfig()
	wanted := make(map[string]struct{}, len(names))
	for _, n := range names {
		if trimmed := strings.TrimSpace(n); trimmed != "" {
			wanted[trimmed] = struct{}{}
		}
	}

	var specs []kikoeru.TargetSpec
	for _, t := range cfg.Download.Targets {
		if _, ok := wanted[t.Name]; !ok {
			continue
		}
		spec, err := s.targetToSpec(t)
		if err != nil {
			return ActionResult{OK: false, Error: fmt.Sprintf("Invalid target %q: %v", t.Name, err)}
		}
		specs = append(specs, spec)
	}
	if len(specs) == 0 {
		return ActionResult{OK: false, Error: "Select at least one download target"}
	}

	scanDirs := s.collectAllScanDirs(cfg.Download.Targets, nil)
	return s.startTask(cfg.Asmr, cfg.Download, specs, scanDirs, "manual")
}

// StartCustom starts a one-off custom download task without modifying base.json.
func (s *AppService) StartCustom(req CustomDownloadRequest) ActionResult {
	cfg := s.cfgMgr.GetConfig()
	rootPath := strings.TrimSpace(req.RootPath)
	if rootPath == "" {
		return ActionResult{OK: false, Error: "Destination path is required for custom download"}
	}

	var cleanValues []string
	for _, v := range req.Values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			cleanValues = append(cleanValues, trimmed)
		}
	}
	if len(cleanValues) == 0 {
		return ActionResult{OK: false, Error: "Provide at least one playlist URL or tag value"}
	}

	spec := kikoeru.TargetSpec{
		Name:     "Custom Download",
		RootPath: config.ResolvePathRelativeToBase(s.dataDir, rootPath),
	}
	switch strings.TrimSpace(req.Mode) {
	case "playlist":
		for _, v := range cleanValues {
			id, err := kikoeru.ExtractPlaylistID(v)
			if err != nil {
				return ActionResult{OK: false, Error: err.Error()}
			}
			spec.PlaylistIDs = append(spec.PlaylistIDs, id)
		}
	case "tag":
		spec.Tags = cleanValues
	default:
		return ActionResult{OK: false, Error: "Unknown download mode; expected playlist or tag"}
	}

	dlCfg := cfg.Download
	if strings.TrimSpace(req.PathTemplate) != "" {
		dlCfg.PathTemplate = strings.TrimSpace(req.PathTemplate)
	}
	if strings.TrimSpace(req.UnknownYearFolder) != "" {
		dlCfg.UnknownYearFolder = strings.TrimSpace(req.UnknownYearFolder)
	}
	if strings.TrimSpace(req.ArchivePath) != "" {
		dlCfg.ArchivePath = strings.TrimSpace(req.ArchivePath)
	}
	if req.DryRun != nil {
		dlCfg.DryRun = *req.DryRun
	}

	scanDirs := s.collectAllScanDirs(cfg.Download.Targets, []string{spec.RootPath})
	return s.startTask(cfg.Asmr, dlCfg, []kikoeru.TargetSpec{spec}, scanDirs, "custom")
}

// StopDownload cancels the currently active download session.
func (s *AppService) StopDownload() ActionResult {
	s.mu.Lock()
	running := s.running
	cancel := s.cancelFunc
	s.mu.Unlock()

	if !running || cancel == nil {
		return ActionResult{OK: false, Error: "No active download task"}
	}
	cancel()
	s.appendLog("warn", "Stop signal sent; waiting for current operation to finish...")
	return ActionResult{OK: true, Message: "Stopping task"}
}

// ScanLocalNow triggers an immediate local folder verification & archive backfill.
func (s *AppService) ScanLocalNow() (LocalScanSummary, error) {
	cfg := s.cfgMgr.GetConfig()
	archivePath := config.ResolvePathRelativeToBase(s.dataDir, cfg.Download.ArchivePath)
	scanDirs := s.collectAllScanDirs(cfg.Download.Targets, nil)

	merged, res, err := kikoeru.SyncLocalWorksToArchive(archivePath, scanDirs, cfg.Download.AppendArchiveOnSuccess)
	summary := LocalScanSummary{
		ScannedDirs:   res.ScannedDirs,
		LocalFound:    len(res.FoundCodes),
		NewlyArchived: len(res.NewlyArchived),
		TotalArchived: len(merged),
		ScannedAt:     time.Now().Format(time.RFC3339),
	}

	s.mu.Lock()
	s.progress.LocalScan = &summary
	s.mu.Unlock()

	s.appendLog("info", fmt.Sprintf(
		"Manual local scan done: %d dirs, %d works found, %d newly archived (%d total)",
		summary.ScannedDirs, summary.LocalFound, summary.NewlyArchived, summary.TotalArchived,
	))
	return summary, err
}

// CleanIncompleteNow removes incomplete/failed work directories across all target roots
// and strips their codes from the archive file if present.
func (s *AppService) CleanIncompleteNow() (kikoeru.CleanIncompleteResult, error) {
	s.mu.Lock()
	running := s.running
	s.mu.Unlock()
	if running {
		return kikoeru.CleanIncompleteResult{}, fmt.Errorf("download task is running; stop it before cleaning incomplete folders")
	}

	cfg := s.cfgMgr.GetConfig()
	archivePath := config.ResolvePathRelativeToBase(s.dataDir, cfg.Download.ArchivePath)
	scanDirs := s.collectAllScanDirs(cfg.Download.Targets, nil)

	res, err := kikoeru.CleanIncompleteWorks(scanDirs)
	if err != nil {
		return res, err
	}
	if len(res.RemovedCodes) > 0 {
		if removedCount, rmErr := kikoeru.RemoveFromArchive(archivePath, res.RemovedCodes); rmErr == nil {
			res.ArchiveRemoved = removedCount
		}
	}

	if len(res.RemovedDirs) == 0 {
		s.appendLog("info", fmt.Sprintf("Clean incomplete done: scanned %d dirs, no incomplete works found", res.ScannedDirs))
	} else {
		s.appendLog("info", fmt.Sprintf(
			"Clean incomplete done: removed %d dirs (%s), removed %d archive entries",
			len(res.RemovedDirs), strings.Join(res.RemovedCodes, ", "), res.ArchiveRemoved,
		))
	}
	return res, nil
}

// GetSchedulerStatus returns the current scheduler status.
func (s *AppService) GetSchedulerStatus() kikoeru.SchedulerStatus {
	return s.scheduler.Status()
}

// ValidateCron validates a scheduler configuration and computes next run time.
func (s *AppService) ValidateCron(cfg config.SchedulerConfig) CronValidationResult {
	spec, next, err := kikoeru.ValidateCronSpec(cfg)
	if err != nil {
		return CronValidationResult{Valid: false, CronSpec: spec, Error: err.Error()}
	}
	return CronValidationResult{Valid: true, CronSpec: spec, NextRunAt: next}
}

// TriggerScheduledNow runs the scheduled targets immediately.
func (s *AppService) TriggerScheduledNow() ActionResult {
	return s.runScheduledTargets()
}

// ChooseDirectory invokes native picker in desktop mode; returns error in server mode.
func (s *AppService) ChooseDirectory() (string, error) {
	if s.NativeDirPicker == nil {
		return "", fmt.Errorf("native directory picker is unavailable in server mode")
	}
	return s.NativeDirPicker()
}

// ListDirectory lists subdirectories of the given path for the Web/Docker directory browser.
func (s *AppService) ListDirectory(rawPath string) (DirectoryListResponse, error) {
	target := strings.TrimSpace(rawPath)
	if target == "" {
		if runtime.GOOS == "windows" {
			target = filepath.Dir(s.dataDir)
		} else {
			if _, err := os.Stat("/downloads"); err == nil {
				target = "/downloads"
			} else {
				target = "/"
			}
		}
	}

	absPath, err := filepath.Abs(target)
	if err != nil {
		return DirectoryListResponse{}, fmt.Errorf("invalid path: %w", err)
	}
	info, err := os.Stat(absPath)
	if err != nil || !info.IsDir() {
		return DirectoryListResponse{}, fmt.Errorf("directory does not exist or is inaccessible: %s", absPath)
	}

	dirEntries, err := os.ReadDir(absPath)
	if err != nil {
		return DirectoryListResponse{}, fmt.Errorf("failed to read directory: %w", err)
	}

	entries := make([]DirectoryEntry, 0)
	for _, de := range dirEntries {
		if !de.IsDir() {
			continue
		}
		name := de.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		entries = append(entries, DirectoryEntry{
			Name: name,
			Path: filepath.Join(absPath, name),
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})

	parent := filepath.Dir(absPath)
	if parent == absPath {
		parent = ""
	}

	return DirectoryListResponse{
		CurrentPath: absPath,
		ParentPath:  parent,
		Entries:     entries,
	}, nil
}

// Subscribe registers an event listener (used by SSE in server mode and Wails Events in desktop mode).
func (s *AppService) Subscribe() (int, <-chan map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := s.nextSubID
	s.nextSubID++
	ch := make(chan map[string]any, 128)
	s.subscribers[id] = ch
	return id, ch
}

// Unsubscribe removes a previously registered event listener.
func (s *AppService) Unsubscribe(id int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ch, ok := s.subscribers[id]; ok {
		delete(s.subscribers, id)
		close(ch)
	}
}

func (s *AppService) handleScheduledTrigger() {
	res := s.runScheduledTargets()
	if !res.OK {
		s.scheduler.RecordRun("skipped", res.Error)
		s.appendLog("warn", fmt.Sprintf("Scheduled task skipped: %s", res.Error))
		s.broadcast(map[string]any{
			"type":      "scheduler_updated",
			"scheduler": s.scheduler.Status(),
		})
	}
}

func (s *AppService) runScheduledTargets() ActionResult {
	cfg := s.cfgMgr.GetConfig()
	var specs []kikoeru.TargetSpec
	for _, t := range cfg.Download.Targets {
		if !t.ScheduleEnabled {
			continue
		}
		spec, err := s.targetToSpec(t)
		if err != nil {
			return ActionResult{OK: false, Error: fmt.Sprintf("Invalid target %q: %v", t.Name, err)}
		}
		specs = append(specs, spec)
	}
	if len(specs) == 0 {
		return ActionResult{OK: false, Error: "No preset targets enabled for schedule"}
	}
	scanDirs := s.collectAllScanDirs(cfg.Download.Targets, nil)
	return s.startTask(cfg.Asmr, cfg.Download, specs, scanDirs, "schedule")
}

func (s *AppService) startTask(
	asmr config.AsmrConfig,
	dlCfg config.DownloadConfig,
	specs []kikoeru.TargetSpec,
	scanDirs []string,
	trigger string,
) ActionResult {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return ActionResult{OK: false, Error: "A download task is already running; stop it first"}
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.running = true
	s.cancelFunc = cancel
	targetNames := make([]string, len(specs))
	for i, sp := range specs {
		targetNames[i] = sp.Name
	}
	s.nextTaskSeq++
	s.activeTask = &TaskRecord{
		ID:              fmt.Sprintf("%d-%d", time.Now().UnixNano(), s.nextTaskSeq),
		Trigger:         trigger,
		DryRun:          dlCfg.DryRun,
		StartedAt:       time.Now().Format(time.RFC3339),
		TargetNames:     targetNames,
		DownloadedWorks: []TaskWorkItem{},
		FailedWorks:     []TaskWorkItem{},
		DryRunGroups:    []kikoeru.DryRunGroup{},
	}
	s.progress = ProgressSnapshot{
		Running:       true,
		DryRun:        dlCfg.DryRun,
		Trigger:       trigger,
		TargetTotal:   len(specs),
		DryRunPending: []kikoeru.DryRunGroup{},
		LocalScan:     s.progress.LocalScan,
	}
	s.mu.Unlock()

	archivePath := config.ResolvePathRelativeToBase(s.dataDir, dlCfg.ArchivePath)
	currentCfg := s.cfgMgr.GetConfig()
	engine := kikoeru.NewDownloadEngine(kikoeru.EngineOptions{
		Asmr:        asmr,
		Download:    dlCfg,
		Proxy:       currentCfg.Proxy,
		ArchivePath: archivePath,
		ScanDirs:    scanDirs,
		Targets:     specs,
		Trigger:     trigger,
		OnEvent:     s.handleEngineEvent,
	})

	go func() {
		stats, ok, cancelled, errMsg := engine.Run(ctx)

		s.mu.Lock()
		s.running = false
		s.cancelFunc = nil
		s.mu.Unlock()

		if trigger == "schedule" {
			result := "success"
			summary := fmt.Sprintf(
				"downloaded %d, skipped %d, failed %d, elapsed %.1fs",
				stats.Downloaded, stats.Skipped, stats.Failed, stats.ElapsedSeconds,
			)
			if cancelled {
				result = "cancelled"
				summary = "Scheduled task cancelled"
			} else if !ok {
				result = "failed"
				if errMsg != "" {
					summary = errMsg
				}
			}
			s.scheduler.RecordRun(result, summary)
			s.broadcast(map[string]any{
				"type":      "scheduler_updated",
				"scheduler": s.scheduler.Status(),
			})
		}
	}()

	return ActionResult{OK: true}
}

func (s *AppService) handleEngineEvent(payload map[string]any) {
	evType, _ := payload["type"].(string)
	var completedRecord *TaskRecord

	s.mu.Lock()
	switch evType {
	case "log":
		level, _ := payload["level"].(string)
		msg, _ := payload["message"].(string)
		s.appendLogLocked(level, msg)
	case "local_scan_done":
		s.progress.LocalScan = &LocalScanSummary{
			ScannedDirs:   asInt(payload["scanned_dirs"]),
			LocalFound:    asInt(payload["local_found"]),
			NewlyArchived: asInt(payload["newly_archived"]),
			TotalArchived: asInt(payload["total_archived"]),
			ScannedAt:     time.Now().Format(time.RFC3339),
		}
	case "target_start":
		s.progress.TargetIndex = asInt(payload["index"])
		s.progress.TargetTotal = asInt(payload["total"])
		s.progress.TargetName, _ = payload["name"].(string)
		s.progress.TargetFound = 0
		s.progress.TargetPending = 0
		s.progress.TargetSkipped = 0
		s.progress.WorkIndex = 0
		s.progress.WorkTotal = 0
		s.progress.WorkCode = ""
		s.progress.WorkTitle = ""
		s.progress.WorkRelease = ""
		s.progress.FileIndex = 0
		s.progress.FileCount = 0
		s.progress.FileName = ""
		s.progress.FileDownloaded = 0
		s.progress.FileTotal = nil
		s.progress.SpeedBPS = 0
	case "target_scan_done":
		s.progress.TargetFound = asInt(payload["found"])
		s.progress.TargetPending = asInt(payload["pending"])
		s.progress.TargetSkipped = asInt(payload["skipped_archived"])
	case "work_start":
		s.progress.WorkIndex = asInt(payload["index"])
		s.progress.WorkTotal = asInt(payload["total"])
		s.progress.WorkCode, _ = payload["code"].(string)
		s.progress.WorkTitle, _ = payload["title"].(string)
		s.progress.WorkRelease, _ = payload["release_date"].(string)
		s.progress.FileIndex = 0
		s.progress.FileCount = 0
		s.progress.FileName = ""
		s.progress.FileDownloaded = 0
		s.progress.FileTotal = nil
		s.progress.SpeedBPS = 0
	case "work_files":
		s.progress.FileCount = asInt(payload["count"])
	case "work_done":
		if s.activeTask != nil {
			item := TaskWorkItem{
				Code:        asString(payload["code"]),
				Title:       asString(payload["title"]),
				ReleaseDate: asString(payload["release_date"]),
				TargetName:  asString(payload["target_name"]),
				SaveDir:     asString(payload["save_dir"]),
				Error:       asString(payload["error"]),
			}
			if okVal, _ := payload["ok"].(bool); okVal {
				item.Error = ""
				s.activeTask.DownloadedWorks = append(s.activeTask.DownloadedWorks, item)
			} else {
				s.activeTask.FailedWorks = append(s.activeTask.FailedWorks, item)
			}
		}
	case "file_start", "file_progress", "file_skip", "file_done":
		s.progress.FileIndex = asInt(payload["index"])
		s.progress.FileCount = asInt(payload["count"])
		s.progress.FileName, _ = payload["name"].(string)
		s.progress.FileDownloaded = asInt64(payload["downloaded_bytes"])
		if ptr, ok := payload["total_bytes"].(*int64); ok {
			s.progress.FileTotal = ptr
		}
		if spd, ok := payload["speed_bps"].(float64); ok {
			s.progress.SpeedBPS = spd
		}
	case "task_done":
		s.progress.Running = false
		s.progress.SpeedBPS = 0
		var stats kikoeru.TaskStats
		if st, ok := payload["stats"].(kikoeru.TaskStats); ok {
			stats = st
			s.progress.LastStats = &st
		}
		if okVal, ok := payload["ok"].(bool); ok {
			s.progress.LastOK = &okVal
		}
		canc, _ := payload["cancelled"].(bool)
		s.progress.LastCancelled = canc
		errStr, _ := payload["error"].(string)
		s.progress.LastError = errStr
		var dryRunGroups []kikoeru.DryRunGroup
		if groups, ok := payload["dry_run_pending"].([]kikoeru.DryRunGroup); ok {
			dryRunGroups = groups
			s.progress.DryRunPending = groups
		}
		if s.activeTask != nil {
			s.activeTask.FinishedAt = time.Now().Format(time.RFC3339)
			s.activeTask.ElapsedSeconds = stats.ElapsedSeconds
			s.activeTask.DownloadedCount = stats.Downloaded
			s.activeTask.FailedCount = stats.Failed
			s.activeTask.SkippedCount = stats.Skipped
			s.activeTask.LocalSyncedCount = stats.LocalSynced
			if dryRunGroups != nil {
				s.activeTask.DryRunGroups = dryRunGroups
			}
			pendingCount := 0
			for _, g := range s.activeTask.DryRunGroups {
				pendingCount += len(g.Codes)
			}
			s.activeTask.DryRunPendingCount = pendingCount
			s.activeTask.Error = errStr
			s.activeTask.Status = DetermineTaskStatus(stats, canc, errStr)
			rec := cloneTaskRecord(*s.activeTask)
			completedRecord = &rec
			s.activeTask = nil
		}
	}
	s.mu.Unlock()

	if evType == "log" {
		level, _ := payload["level"].(string)
		msg, _ := payload["message"].(string)
		switch level {
		case "error":
			s.log.Slog().Error(msg)
		case "warn":
			s.log.Slog().Warn(msg)
		default:
			s.log.Slog().Info(msg)
		}
	}

	s.broadcast(payload)

	if completedRecord != nil {
		if err := s.history.Add(*completedRecord); err != nil {
			s.log.Slog().Warn("failed to persist task history", "err", err)
		}
		s.broadcast(map[string]any{
			"type":   "task_history_updated",
			"record": *completedRecord,
		})
	}
}

func (s *AppService) appendLog(level, message string) {
	s.mu.Lock()
	entry := s.appendLogLocked(level, message)
	s.mu.Unlock()

	switch level {
	case "error":
		s.log.Slog().Error(message)
	case "warn":
		s.log.Slog().Warn(message)
	default:
		s.log.Slog().Info(message)
	}
	s.broadcast(map[string]any{
		"type":    "log",
		"time":    entry.Time,
		"level":   entry.Level,
		"message": entry.Message,
	})
}

func (s *AppService) appendLogLocked(level, message string) LogEntry {
	entry := LogEntry{
		Time:    time.Now().Format("15:04:05"),
		Level:   level,
		Message: message,
	}
	if len(s.logHistory) >= maxLogHistory {
		s.logHistory = append(s.logHistory[1:], entry)
	} else {
		s.logHistory = append(s.logHistory, entry)
	}
	return entry
}

func (s *AppService) broadcast(payload map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, ch := range s.subscribers {
		select {
		case ch <- payload:
		default:
			// Drop if subscriber buffer is full to never block the download engine
		}
	}
}

func (s *AppService) targetToSpec(t config.DownloadTarget) (kikoeru.TargetSpec, error) {
	var ids []string
	for _, rawURL := range t.PlaylistURLs {
		id, err := kikoeru.ExtractPlaylistID(rawURL)
		if err != nil {
			return kikoeru.TargetSpec{}, err
		}
		ids = append(ids, id)
	}
	return kikoeru.TargetSpec{
		Name:        t.Name,
		RootPath:    config.ResolvePathRelativeToBase(s.dataDir, t.RootPath),
		PlaylistIDs: ids,
		Tags:        append([]string{}, t.Tags...),
	}, nil
}

func (s *AppService) collectAllScanDirs(targets []config.DownloadTarget, extra []string) []string {
	dirs := make([]string, 0, len(targets)+len(extra))
	for _, t := range targets {
		if resolved := config.ResolvePathRelativeToBase(s.dataDir, t.RootPath); resolved != "" {
			dirs = append(dirs, resolved)
		}
	}
	dirs = append(dirs, extra...)
	return dirs
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}

func asInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	default:
		return 0
	}
}

func asInt64(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case int:
		return int64(n)
	case float64:
		return int64(n)
	default:
		return 0
	}
}
