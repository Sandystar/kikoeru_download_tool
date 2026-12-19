package service

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"kikoeru_download_tool/internal/kikoeru"
)

func TestTaskHistoryStoreAddReloadAndSummary(t *testing.T) {
	tmp := t.TempDir()
	store := NewTaskHistoryStore(tmp, 200)

	emptyResp := store.List()
	if emptyResp.Records == nil || len(emptyResp.Records) != 0 {
		t.Fatalf("expected non-nil empty records slice, got %+v", emptyResp.Records)
	}
	if emptyResp.Summary.TotalRuns != 0 || emptyResp.Summary.LastRunAt != "" {
		t.Fatalf("unexpected empty summary: %+v", emptyResp.Summary)
	}

	records := []TaskRecord{
		{
			ID:              "rec-1",
			Trigger:         "manual",
			Status:          "success",
			StartedAt:       "2026-01-01T10:00:00Z",
			FinishedAt:      "2026-01-01T10:01:00Z",
			ElapsedSeconds:  60,
			TargetNames:     []string{"Target A"},
			DownloadedCount: 3,
			DownloadedWorks: []TaskWorkItem{{Code: "RJ01", Title: "Work 1", TargetName: "Target A", SaveDir: "/dl/RJ01"}},
		},
		{
			ID:              "rec-2",
			Trigger:         "schedule",
			Status:          "partial",
			StartedAt:       "2026-01-02T10:00:00Z",
			FinishedAt:      "2026-01-02T10:02:00Z",
			ElapsedSeconds:  120,
			TargetNames:     []string{"Target B"},
			DownloadedCount: 2,
			FailedCount:     1,
			DownloadedWorks: []TaskWorkItem{{Code: "RJ02", Title: "Work 2", TargetName: "Target B"}},
			FailedWorks:     []TaskWorkItem{{Code: "RJ03", Title: "Work 3", TargetName: "Target B", Error: "timeout"}},
		},
		{
			ID:          "rec-3",
			Trigger:     "custom",
			Status:      "failed",
			StartedAt:   "2026-01-03T10:00:00Z",
			FinishedAt:  "2026-01-03T10:00:10Z",
			FailedCount: 2,
			Error:       "login failed",
		},
		{
			ID:         "rec-4",
			Trigger:    "manual",
			Status:     "cancelled",
			StartedAt:  "2026-01-04T10:00:00Z",
			FinishedAt: "2026-01-04T10:00:30Z",
		},
	}

	for _, r := range records {
		if err := store.Add(r); err != nil {
			t.Fatalf("Add(%s) failed: %v", r.ID, err)
		}
	}

	if _, err := os.Stat(filepath.Join(tmp, "task_history.json")); err != nil {
		t.Fatalf("expected task_history.json to exist: %v", err)
	}

	reloaded := NewTaskHistoryStore(tmp, 200)
	resp := reloaded.List()
	if len(resp.Records) != 4 {
		t.Fatalf("expected 4 records after reload, got %d", len(resp.Records))
	}
	// Newest first
	if resp.Records[0].ID != "rec-4" || resp.Records[3].ID != "rec-1" {
		t.Fatalf("unexpected ordering after prepend: first=%s last=%s", resp.Records[0].ID, resp.Records[3].ID)
	}
	if resp.Records[1].FailedWorks == nil || len(resp.Records[1].FailedWorks) != 0 {
		t.Fatalf("expected normalized non-nil slices on reload for rec-3, got %+v", resp.Records[1].FailedWorks)
	}
	if len(resp.Records[2].FailedWorks) != 1 || resp.Records[2].FailedWorks[0].Code != "RJ03" {
		t.Fatalf("expected 1 failed work RJ03 on rec-2, got %+v", resp.Records[2].FailedWorks)
	}

	sum := resp.Summary
	if sum.TotalRuns != 4 || sum.SuccessRuns != 1 || sum.PartialRuns != 1 || sum.FailedRuns != 1 || sum.CancelledRuns != 1 {
		t.Fatalf("unexpected status counts in summary: %+v", sum)
	}
	if sum.TotalDownloaded != 5 || sum.TotalFailed != 3 {
		t.Fatalf("unexpected totals in summary: %+v", sum)
	}
	if sum.LastRunAt != "2026-01-04T10:00:30Z" {
		t.Fatalf("expected LastRunAt 2026-01-04T10:00:30Z, got %q", sum.LastRunAt)
	}

	// Mutating returned slice must not mutate store state
	resp.Records[0].TargetNames = append(resp.Records[0].TargetNames, "mutated")
	if len(reloaded.List().Records[0].TargetNames) != 0 {
		t.Fatal("mutating List() output leaked into store")
	}
}

func TestTaskHistoryStoreCap200(t *testing.T) {
	tmp := t.TempDir()
	store := NewTaskHistoryStore(tmp, 200)

	for i := 1; i <= 210; i++ {
		err := store.Add(TaskRecord{
			ID:         fmt.Sprintf("id-%03d", i),
			Trigger:    "manual",
			Status:     "success",
			StartedAt:  "2026-01-01T00:00:00Z",
			FinishedAt: fmt.Sprintf("2026-01-01T00:00:%02dZ", i%60),
		})
		if err != nil {
			t.Fatalf("Add #%d failed: %v", i, err)
		}
	}

	resp := store.List()
	if len(resp.Records) != maxTaskHistoryRecords {
		t.Fatalf("expected %d records, got %d", maxTaskHistoryRecords, len(resp.Records))
	}
	if resp.Records[0].ID != "id-210" {
		t.Fatalf("expected newest id-210 at index 0, got %s", resp.Records[0].ID)
	}
	if resp.Records[maxTaskHistoryRecords-1].ID != "id-011" {
		t.Fatalf("expected oldest kept id-011 at tail, got %s", resp.Records[maxTaskHistoryRecords-1].ID)
	}
}

func TestTaskHistoryStoreDeleteAndClear(t *testing.T) {
	tmp := t.TempDir()
	store := NewTaskHistoryStore(tmp, 200)

	_ = store.Add(TaskRecord{ID: "a", Status: "success"})
	_ = store.Add(TaskRecord{ID: "b", Status: "failed"})

	deleted, err := store.Delete("missing")
	if err != nil || deleted {
		t.Fatalf("expected (false, nil) for missing id, got (%v, %v)", deleted, err)
	}

	deleted, err = store.Delete("a")
	if err != nil || !deleted {
		t.Fatalf("expected (true, nil) for deleting 'a', got (%v, %v)", deleted, err)
	}

	reloaded := NewTaskHistoryStore(tmp, 200)
	if len(reloaded.List().Records) != 1 || reloaded.List().Records[0].ID != "b" {
		t.Fatalf("unexpected records after delete: %+v", reloaded.List().Records)
	}

	if err := reloaded.Clear(); err != nil {
		t.Fatalf("Clear failed: %v", err)
	}
	reloaded2 := NewTaskHistoryStore(tmp, 200)
	if len(reloaded2.List().Records) != 0 {
		t.Fatalf("expected 0 records after Clear, got %d", len(reloaded2.List().Records))
	}
}

func TestTaskHistoryStoreSetMaxRecordsTrimsAndPersists(t *testing.T) {
	tmp := t.TempDir()
	store := NewTaskHistoryStore(tmp, 200)

	for i := 1; i <= 10; i++ {
		_ = store.Add(TaskRecord{ID: fmt.Sprintf("rec-%d", i), Status: "success"})
	}

	if len(store.List().Records) != 10 {
		t.Fatalf("expected 10 records, got %d", len(store.List().Records))
	}

	if err := store.SetMaxRecords(5); err != nil {
		t.Fatalf("SetMaxRecords failed: %v", err)
	}

	resp := store.List()
	if len(resp.Records) != 5 {
		t.Fatalf("expected 5 records after trimming, got %d", len(resp.Records))
	}

	// Verify persistence
	reloaded := NewTaskHistoryStore(tmp, 5)
	if len(reloaded.List().Records) != 5 {
		t.Fatalf("expected 5 records after reload, got %d", len(reloaded.List().Records))
	}
}
func TestDetermineTaskStatus(t *testing.T) {
	cases := []struct {
		name       string
		stats      kikoeru.TaskStats
		cancelled  bool
		sessionErr string
		want       string
	}{
		{"cancelled takes precedence", kikoeru.TaskStats{Downloaded: 2, Failed: 1}, true, "err", "cancelled"},
		{"sessionErr with downloads", kikoeru.TaskStats{Downloaded: 1}, false, "network error", "partial"},
		{"sessionErr without downloads", kikoeru.TaskStats{Downloaded: 0}, false, "login failed", "failed"},
		{"both downloaded and failed", kikoeru.TaskStats{Downloaded: 3, Failed: 1}, false, "", "partial"},
		{"only failed", kikoeru.TaskStats{Downloaded: 0, Failed: 2}, false, "", "failed"},
		{"all success", kikoeru.TaskStats{Downloaded: 2, Failed: 0, Skipped: 5}, false, "", "success"},
		{"dry run or nothing new", kikoeru.TaskStats{}, false, "", "success"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := DetermineTaskStatus(tc.stats, tc.cancelled, tc.sessionErr)
			if got != tc.want {
				t.Fatalf("DetermineTaskStatus(%+v, %v, %q) = %q, want %q",
					tc.stats, tc.cancelled, tc.sessionErr, got, tc.want)
			}
		})
	}
}
