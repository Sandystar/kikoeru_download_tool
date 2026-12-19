package service

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"kikoeru_download_tool/internal/kikoeru"
)

const maxTaskHistoryRecords = 200

// TaskWorkItem captures per-work outcome details within a task execution record.
type TaskWorkItem struct {
	Code        string `json:"code"`
	Title       string `json:"title"`
	ReleaseDate string `json:"release_date"`
	TargetName  string `json:"target_name"`
	SaveDir     string `json:"save_dir,omitempty"`
	Error       string `json:"error,omitempty"`
}

// TaskRecord captures a completed, partial, failed, or cancelled download session.
type TaskRecord struct {
	ID                 string                `json:"id"`
	Trigger            string                `json:"trigger"`
	DryRun             bool                  `json:"dry_run"`
	Status             string                `json:"status"`
	StartedAt          string                `json:"started_at"`
	FinishedAt         string                `json:"finished_at"`
	ElapsedSeconds     float64               `json:"elapsed_seconds"`
	TargetNames        []string              `json:"target_names"`
	DownloadedCount    int                   `json:"downloaded_count"`
	FailedCount        int                   `json:"failed_count"`
	SkippedCount       int                   `json:"skipped_count"`
	LocalSyncedCount   int                   `json:"local_synced_count"`
	DryRunPendingCount int                   `json:"dry_run_pending_count"`
	Error              string                `json:"error,omitempty"`
	DownloadedWorks    []TaskWorkItem        `json:"downloaded_works"`
	FailedWorks        []TaskWorkItem        `json:"failed_works"`
	DryRunGroups       []kikoeru.DryRunGroup `json:"dry_run_groups"`
}

// TaskHistorySummary aggregates counts across stored task execution records.
type TaskHistorySummary struct {
	TotalRuns       int    `json:"total_runs"`
	SuccessRuns     int    `json:"success_runs"`
	PartialRuns     int    `json:"partial_runs"`
	FailedRuns      int    `json:"failed_runs"`
	CancelledRuns   int    `json:"cancelled_runs"`
	TotalDownloaded int    `json:"total_downloaded"`
	TotalFailed     int    `json:"total_failed"`
	LastRunAt       string `json:"last_run_at"`
}

// TaskHistoryResponse is returned by TaskHistoryStore.List and GetTaskHistory.
type TaskHistoryResponse struct {
	Records []TaskRecord       `json:"records"`
	Summary TaskHistorySummary `json:"summary"`
}

// TaskHistoryStore manages persistent task execution records in <dataDir>/task_history.json.
type TaskHistoryStore struct {
	mu         sync.Mutex
	filePath   string
	maxRecords int
	records    []TaskRecord
}

// NewTaskHistoryStore initializes a TaskHistoryStore and loads existing history if present.
func NewTaskHistoryStore(dataDir string, maxRecords int) *TaskHistoryStore {
	if maxRecords <= 0 {
		maxRecords = maxTaskHistoryRecords
	}
	s := &TaskHistoryStore{
		filePath:   filepath.Join(dataDir, "task_history.json"),
		maxRecords: maxRecords,
		records:    []TaskRecord{},
	}
	s.load()
	return s
}

// SetMaxRecords updates the history cap, trims older records if needed, and persists.
func (s *TaskHistoryStore) SetMaxRecords(limit int) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if limit <= 0 {
		limit = maxTaskHistoryRecords
	}
	s.maxRecords = limit

	if len(s.records) > s.maxRecords {
		s.records = s.records[:s.maxRecords]
		if err := s.saveLocked(s.records); err != nil {
			return err
		}
	}
	return nil
}

func (s *TaskHistoryStore) load() {
	data, err := os.ReadFile(s.filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return
		}
		return
	}
	var loaded []TaskRecord
	if err := json.Unmarshal(data, &loaded); err != nil {
		return
	}
	if len(loaded) > s.maxRecords {
		loaded = loaded[:s.maxRecords]
	}
	for i := range loaded {
		normalizeTaskRecord(&loaded[i])
	}
	s.records = loaded
}

// Add prepends a task record (newest first), enforces the maxRecords cap, and persists to disk.
func (s *TaskHistoryStore) Add(rec TaskRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	normalized := cloneTaskRecord(rec)
	next := make([]TaskRecord, 0, min(len(s.records)+1, s.maxRecords))
	next = append(next, normalized)
	next = append(next, s.records...)
	if len(next) > s.maxRecords {
		next = next[:s.maxRecords]
	}
	if err := s.saveLocked(next); err != nil {
		return err
	}
	s.records = next
	return nil
}

// List returns a copy of all stored task records alongside summary statistics.
func (s *TaskHistoryStore) List() TaskHistoryResponse {
	s.mu.Lock()
	defer s.mu.Unlock()

	recordsCopy := make([]TaskRecord, len(s.records))
	summary := TaskHistorySummary{
		TotalRuns: len(s.records),
	}
	for i, r := range s.records {
		recordsCopy[i] = cloneTaskRecord(r)
		switch r.Status {
		case "success":
			summary.SuccessRuns++
		case "partial":
			summary.PartialRuns++
		case "failed":
			summary.FailedRuns++
		case "cancelled":
			summary.CancelledRuns++
		}
		summary.TotalDownloaded += r.DownloadedCount
		summary.TotalFailed += r.FailedCount
	}
	if len(recordsCopy) > 0 {
		if recordsCopy[0].FinishedAt != "" {
			summary.LastRunAt = recordsCopy[0].FinishedAt
		} else {
			summary.LastRunAt = recordsCopy[0].StartedAt
		}
	}

	return TaskHistoryResponse{
		Records: recordsCopy,
		Summary: summary,
	}
}

// Delete removes the record with the given ID and persists the updated list.
func (s *TaskHistoryStore) Delete(id string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	idx := -1
	for i, r := range s.records {
		if r.ID == id {
			idx = i
			break
		}
	}
	if idx == -1 {
		return false, nil
	}

	next := make([]TaskRecord, 0, len(s.records)-1)
	next = append(next, s.records[:idx]...)
	next = append(next, s.records[idx+1:]...)
	if err := s.saveLocked(next); err != nil {
		return false, err
	}
	s.records = next
	return true, nil
}

// Clear removes all task history records and persists the empty list.
func (s *TaskHistoryStore) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	empty := []TaskRecord{}
	if err := s.saveLocked(empty); err != nil {
		return err
	}
	s.records = empty
	return nil
}

func (s *TaskHistoryStore) saveLocked(records []TaskRecord) error {
	if records == nil {
		records = []TaskRecord{}
	}
	if err := os.MkdirAll(filepath.Dir(s.filePath), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(records, "", "  ")
	if err != nil {
		return err
	}
	tmpPath := s.filePath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmpPath, s.filePath)
}

// DetermineTaskStatus computes the overall task status from session outcome fields.
func DetermineTaskStatus(stats kikoeru.TaskStats, cancelled bool, taskErr string) string {
	if cancelled {
		return "cancelled"
	}
	if taskErr != "" {
		if stats.Downloaded > 0 {
			return "partial"
		}
		return "failed"
	}
	if stats.Failed > 0 && stats.Downloaded > 0 {
		return "partial"
	}
	if stats.Failed > 0 {
		return "failed"
	}
	return "success"
}

func normalizeTaskRecord(r *TaskRecord) {
	if r.TargetNames == nil {
		r.TargetNames = []string{}
	}
	if r.DownloadedWorks == nil {
		r.DownloadedWorks = []TaskWorkItem{}
	}
	if r.FailedWorks == nil {
		r.FailedWorks = []TaskWorkItem{}
	}
	if r.DryRunGroups == nil {
		r.DryRunGroups = []kikoeru.DryRunGroup{}
	}
	for i := range r.DryRunGroups {
		if r.DryRunGroups[i].Codes == nil {
			r.DryRunGroups[i].Codes = []string{}
		}
	}
}

func cloneTaskRecord(r TaskRecord) TaskRecord {
	cp := r
	cp.TargetNames = append([]string{}, r.TargetNames...)
	cp.DownloadedWorks = append([]TaskWorkItem{}, r.DownloadedWorks...)
	cp.FailedWorks = append([]TaskWorkItem{}, r.FailedWorks...)
	cp.DryRunGroups = make([]kikoeru.DryRunGroup, len(r.DryRunGroups))
	for i, g := range r.DryRunGroups {
		cp.DryRunGroups[i] = kikoeru.DryRunGroup{
			TargetIndex: g.TargetIndex,
			TargetName:  g.TargetName,
			RootPath:    g.RootPath,
			Codes:       append([]string{}, g.Codes...),
		}
	}
	normalizeTaskRecord(&cp)
	return cp
}
