package kikoeru

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"time"

	"kikoeru_download_tool/internal/config"
)

// TargetSpec is a resolved download target passed into the engine.
type TargetSpec struct {
	Name        string
	RootPath    string
	PlaylistIDs []string
	Tags        []string
}

// DryRunGroup lists pending work codes discovered for one target during dry run.
type DryRunGroup struct {
	TargetIndex int      `json:"target_index"`
	TargetName  string   `json:"target_name"`
	RootPath    string   `json:"root_path"`
	Codes       []string `json:"codes"`
}

// TaskStats summarizes a completed download task.
type TaskStats struct {
	Downloaded     int     `json:"downloaded"`
	Failed         int     `json:"failed"`
	Skipped        int     `json:"skipped"`
	LocalSynced    int     `json:"local_synced"`
	ElapsedSeconds float64 `json:"elapsed_seconds"`
}

// EventCallback receives structured engine events.
type EventCallback func(payload map[string]any)

// EngineOptions configures a DownloadEngine run.
type EngineOptions struct {
	Asmr              config.AsmrConfig
	Download          config.DownloadConfig
	Proxy             config.ProxyConfig
	ArchivePath       string   // Resolved absolute path to archive file
	ScanDirs          []string // Resolved union of all target root directories to scan before download
	Targets           []TargetSpec
	Trigger           string // "manual" | "custom" | "schedule"
	OnEvent           EventCallback
	ClientFactory     func(config.AsmrConfig, config.ProxyConfig) WorksClient
	DownloaderFactory func(config.AsmrConfig, config.DownloadConfig, config.ProxyConfig) Downloader
}

// DownloadEngine executes a sequential download session emitting structured events.
type DownloadEngine struct {
	opts EngineOptions
}

// NewDownloadEngine creates a DownloadEngine.
func NewDownloadEngine(opts EngineOptions) *DownloadEngine {
	if opts.ClientFactory == nil {
		opts.ClientFactory = func(cfg config.AsmrConfig, proxyCfg config.ProxyConfig) WorksClient {
			return NewAsmrClient(cfg, proxyCfg)
		}
	}
	if opts.DownloaderFactory == nil {
		opts.DownloaderFactory = func(a config.AsmrConfig, d config.DownloadConfig, p config.ProxyConfig) Downloader {
			return NewLocalDownloader(a, d, p)
		}
	}
	if opts.Trigger == "" {
		opts.Trigger = "manual"
	}
	return &DownloadEngine{opts: opts}
}

// Run executes the full session synchronously until completion or ctx cancellation.
func (e *DownloadEngine) Run(ctx context.Context) (TaskStats, bool, bool, string) {
	startedAt := time.Now()
	stats := TaskStats{}
	var dryRunGroups []DryRunGroup
	taskSeen := make(map[string]struct{})

	targetNames := make([]string, len(e.opts.Targets))
	for i, t := range e.opts.Targets {
		targetNames[i] = t.Name
	}

	e.emit(map[string]any{
		"type":          "task_start",
		"total_targets": len(e.opts.Targets),
		"target_names":  targetNames,
		"dry_run":       e.opts.Download.DryRun,
		"trigger":       e.opts.Trigger,
	})

	var cancelled bool
	var taskErr string

	archived := make(map[string]struct{})
	if e.opts.Download.ScanLocalBeforeDownload {
		e.log("info", fmt.Sprintf("Scanning local download directories (%d dirs)...", len(e.opts.ScanDirs)))
		merged, scanRes, err := SyncLocalWorksToArchive(
			e.opts.ArchivePath,
			e.opts.ScanDirs,
			e.opts.Download.AppendArchiveOnSuccess && !e.opts.Download.DryRun,
		)
		if err != nil {
			e.log("warn", fmt.Sprintf("Local directory scan warning: %v", err))
		}
		if merged != nil {
			archived = merged
		}
		stats.LocalSynced = len(scanRes.NewlyArchived)
		e.emit(map[string]any{
			"type":           "local_scan_done",
			"scanned_dirs":   scanRes.ScannedDirs,
			"local_found":    len(scanRes.FoundCodes),
			"newly_archived": len(scanRes.NewlyArchived),
			"total_archived": len(archived),
		})
		e.log("info", fmt.Sprintf(
			"Local scan done: %d dirs, %d works found, %d newly archived (%d total)",
			scanRes.ScannedDirs, len(scanRes.FoundCodes), len(scanRes.NewlyArchived), len(archived),
		))
	} else {
		var err error
		archived, err = ReadArchive(e.opts.ArchivePath)
		if err != nil {
			e.log("warn", fmt.Sprintf("Failed to read archive file: %v", err))
			archived = make(map[string]struct{})
		}
	}

	client := e.opts.ClientFactory(e.opts.Asmr, e.opts.Proxy)
	var downloader Downloader
	if !e.opts.Download.DryRun {
		downloader = e.opts.DownloaderFactory(e.opts.Asmr, e.opts.Download, e.opts.Proxy)
	}

	e.log("info", "Logging into remote service...")
	if err := client.Login(ctx); err != nil {
		if errors.Is(err, context.Canceled) {
			cancelled = true
		} else {
			taskErr = err.Error()
			e.log("error", fmt.Sprintf("Login failed: %v", err))
		}
	}

	if taskErr == "" && !cancelled {
		for idx, target := range e.opts.Targets {
			if ctx.Err() != nil {
				cancelled = true
				break
			}
			err := e.runTarget(ctx, client, downloader, target, idx+1, archived, taskSeen, &stats, &dryRunGroups)
			if err != nil {
				if errors.Is(err, context.Canceled) {
					cancelled = true
					break
				}
				taskErr = err.Error()
				break
			}
		}
	}

	stats.ElapsedSeconds = math.Round(time.Since(startedAt).Seconds()*10) / 10
	ok := taskErr == "" && stats.Failed == 0 && !cancelled

	if dryRunGroups == nil {
		dryRunGroups = []DryRunGroup{}
	}
	e.emit(map[string]any{
		"type":            "task_done",
		"ok":              ok,
		"cancelled":       cancelled,
		"error":           taskErr,
		"dry_run":         e.opts.Download.DryRun,
		"dry_run_pending": dryRunGroups,
		"stats":           stats,
		"trigger":         e.opts.Trigger,
	})

	return stats, ok, cancelled, taskErr
}

func (e *DownloadEngine) runTarget(
	ctx context.Context,
	client WorksClient,
	downloader Downloader,
	target TargetSpec,
	index int,
	archived map[string]struct{},
	taskSeen map[string]struct{},
	stats *TaskStats,
	dryRunGroups *[]DryRunGroup,
) error {
	e.emit(map[string]any{
		"type":      "target_start",
		"index":     index,
		"total":     len(e.opts.Targets),
		"name":      target.Name,
		"root_path": target.RootPath,
	})

	var discovered []WorkCode
	for _, playlistID := range target.PlaylistIDs {
		if ctx.Err() != nil {
			return context.Canceled
		}
		e.log("info", fmt.Sprintf("Fetching playlist %s", playlistID))
		works, err := client.GetPlaylistWorks(ctx, playlistID)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return context.Canceled
			}
			e.log("error", fmt.Sprintf("Failed to fetch playlist %s: %v", playlistID, err))
			continue
		}
		foundCount := 0
		for _, w := range works {
			if wc := ExtractWorkCode(w, fmt.Sprintf("playlist %s", playlistID)); wc != nil {
				discovered = append(discovered, *wc)
				foundCount++
			}
		}
		e.log("info", fmt.Sprintf("Playlist %s found %d works", playlistID, foundCount))
	}

	for _, tag := range target.Tags {
		if ctx.Err() != nil {
			return context.Canceled
		}
		e.log("info", fmt.Sprintf("Searching tag %s", tag))
		works, err := client.SearchWorks(ctx, tag)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return context.Canceled
			}
			e.log("error", fmt.Sprintf("Search %s failed: %v", tag, err))
			continue
		}
		foundCount := 0
		for _, w := range works {
			if wc := ExtractWorkCode(w, fmt.Sprintf("search %s", tag)); wc != nil {
				discovered = append(discovered, *wc)
				foundCount++
			}
		}
		e.log("info", fmt.Sprintf("Search %s found %d works", tag, foundCount))
	}

	unique := UniqueCodesInOrder(discovered)
	skipSet := make(map[string]struct{}, len(archived)+len(taskSeen))
	for k := range archived {
		skipSet[k] = struct{}{}
	}
	for k := range taskSeen {
		skipSet[k] = struct{}{}
	}

	pending := FilterDownloaded(unique, skipSet)
	skipped := len(unique) - len(pending)

	e.emit(map[string]any{
		"type":             "target_scan_done",
		"index":            index,
		"found":            len(unique),
		"pending":          len(pending),
		"skipped_archived": skipped,
	})

	if e.opts.Download.DryRun || downloader == nil {
		codes := make([]string, len(pending))
		for i, item := range pending {
			codes[i] = item.Code
		}
		*dryRunGroups = append(*dryRunGroups, DryRunGroup{
			TargetIndex: index,
			TargetName:  target.Name,
			RootPath:    target.RootPath,
			Codes:       codes,
		})
		stats.Skipped += skipped
		e.emit(map[string]any{
			"type":       "target_done",
			"index":      index,
			"name":       target.Name,
			"downloaded": 0,
			"failed":     0,
			"skipped":    skipped,
		})
		return nil
	}

	downloadedCount := 0
	failedCount := 0
	for workIdx, item := range pending {
		if ctx.Err() != nil {
			return context.Canceled
		}
		ok, cancelled := e.downloadWork(ctx, client, downloader, item, target, workIdx+1, len(pending), index)
		if cancelled {
			return context.Canceled
		}
		if ok {
			downloadedCount++
			stats.Downloaded++
			taskSeen[item.Code] = struct{}{}
			archived[item.Code] = struct{}{}
			if e.opts.Download.AppendArchiveOnSuccess && e.opts.ArchivePath != "" {
				if err := AppendArchive(e.opts.ArchivePath, item.Code); err != nil {
					e.log("warn", fmt.Sprintf("Failed to append archive (%s): %v", item.Code, err))
				}
			}
		} else {
			failedCount++
			stats.Failed++
			if e.opts.Download.StopOnError {
				break
			}
		}
	}

	stats.Skipped += skipped
	e.emit(map[string]any{
		"type":       "target_done",
		"index":      index,
		"name":       target.Name,
		"downloaded": downloadedCount,
		"failed":     failedCount,
		"skipped":    skipped,
	})
	return nil
}

func (e *DownloadEngine) downloadWork(
	ctx context.Context,
	client WorksClient,
	downloader Downloader,
	item WorkCode,
	target TargetSpec,
	workIndex, workTotal, targetIndex int,
) (ok bool, cancelled bool) {
	title := item.Code
	releaseDate := ""
	saveDir := ""

	e.emit(map[string]any{
		"type":         "work_start",
		"target_index": targetIndex,
		"index":        workIndex,
		"total":        workTotal,
		"code":         item.Code,
		"title":        title,
		"release_date": releaseDate,
		"source":       item.Source,
	})

	meta, err := client.GetWorkMetadata(ctx, item.Code)
	if err != nil {
		return e.handleWorkError(item.Code, targetIndex, target.Name, title, releaseDate, saveDir, err)
	}
	title = meta.Title
	releaseDate = meta.ReleaseDate

	e.emit(map[string]any{
		"type":         "work_start",
		"target_index": targetIndex,
		"index":        workIndex,
		"total":        workTotal,
		"code":         meta.Code,
		"title":        title,
		"release_date": releaseDate,
		"source":       item.Source,
	})

	dir, err := RenderWorkDirectory(e.opts.Download, target.RootPath, meta, item.Source)
	if err != nil {
		return e.handleWorkError(item.Code, targetIndex, target.Name, title, releaseDate, saveDir, err)
	}
	saveDir = dir

	tracks, err := client.GetTracks(ctx, meta.WorkID)
	if err != nil {
		return e.handleWorkError(item.Code, targetIndex, target.Name, title, releaseDate, saveDir, err)
	}

	files := downloader.CollectFiles(tracks)
	if len(files) == 0 {
		noTracksErr := fmt.Errorf("work %s has no downloadable tracks", item.Code)
		return e.handleWorkError(item.Code, targetIndex, target.Name, title, releaseDate, saveDir, noTracksErr)
	}

	e.emit(map[string]any{
		"type":         "work_files",
		"target_index": targetIndex,
		"count":        len(files),
	})
	e.log("info", fmt.Sprintf("%s: %d files -> %s", meta.Code, len(files), dir))

	// Write .downloading marker before touching any files so interrupted/failed downloads
	// are never misidentified as completed works during local directory scans.
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return e.handleWorkError(item.Code, targetIndex, target.Name, title, releaseDate, saveDir, err)
	}
	markerPath := filepath.Join(dir, DownloadingMarker)
	if err := os.WriteFile(markerPath, []byte(meta.Code+"\n"), 0o644); err != nil {
		return e.handleWorkError(item.Code, targetIndex, target.Name, title, releaseDate, saveDir, err)
	}

	if err := downloader.SaveMetadata(dir, meta); err != nil {
		e.log("warn", fmt.Sprintf("Failed to save metadata.json: %v", err))
	}

	err = downloader.DownloadFiles(ctx, dir, files, func(kind string, fe FileEvent) {
		e.emit(map[string]any{
			"type":             "file_" + kind,
			"target_index":     targetIndex,
			"index":            fe.Index,
			"count":            fe.Count,
			"name":             fe.Name,
			"downloaded_bytes": fe.DownloadedBytes,
			"total_bytes":      fe.TotalBytes,
			"speed_bps":        math.Round(fe.SpeedBPS*10) / 10,
		})
	})
	if err != nil {
		return e.handleWorkError(item.Code, targetIndex, target.Name, title, releaseDate, saveDir, err)
	}

	// All files succeeded: remove .downloading marker
	_ = os.Remove(markerPath)

	e.emit(map[string]any{
		"type":         "work_done",
		"target_index": targetIndex,
		"target_name":  target.Name,
		"code":         item.Code,
		"title":        title,
		"release_date": releaseDate,
		"save_dir":     saveDir,
		"ok":           true,
		"error":        "",
	})
	return true, false
}

func (e *DownloadEngine) handleWorkError(
	code string,
	targetIndex int,
	targetName, title, releaseDate, saveDir string,
	err error,
) (bool, bool) {
	if errors.Is(err, context.Canceled) {
		return false, true
	}
	msg := err.Error()
	e.emit(map[string]any{
		"type":         "work_done",
		"target_index": targetIndex,
		"target_name":  targetName,
		"code":         code,
		"title":        title,
		"release_date": releaseDate,
		"save_dir":     saveDir,
		"ok":           false,
		"error":        msg,
	})
	e.log("error", fmt.Sprintf("Work %s download failed: %s", code, msg))
	return false, false
}

func (e *DownloadEngine) log(level, message string) {
	e.emit(map[string]any{
		"type":    "log",
		"level":   level,
		"message": message,
	})
}

func (e *DownloadEngine) emit(payload map[string]any) {
	if e.opts.OnEvent != nil {
		e.opts.OnEvent(payload)
	}
}
