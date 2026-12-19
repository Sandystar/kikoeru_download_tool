package kikoeru

import (
	"os"
	"path/filepath"
	"testing"

	"kikoeru_download_tool/internal/config"
)

func TestExtractCodesAndPlaylistID(t *testing.T) {
	if got := ExtractFirstCode("source RJ01234567 title"); got != "RJ01234567" {
		t.Fatalf("expected RJ01234567, got %q", got)
	}
	if got := ExtractFirstCode("[2025]vj123456_Sample"); got != "VJ123456" {
		t.Fatalf("expected VJ123456, got %q", got)
	}
	id, err := ExtractPlaylistID("https://www.asmr.one/playlist?id=158f832b-b2d2-4fbc-b99a-212d80723229")
	if err != nil || id != "158f832b-b2d2-4fbc-b99a-212d80723229" {
		t.Fatalf("unexpected playlist id: %q err=%v", id, err)
	}
	if _, err := ExtractPlaylistID("https://www.asmr.one/playlist"); err == nil {
		t.Fatal("expected error for missing id param")
	}
}

func TestSyncLocalWorksToArchive(t *testing.T) {
	tmp := t.TempDir()
	archivePath := filepath.Join(tmp, "downloaded_archive.txt")
	if err := AppendArchive(archivePath, "RJ00000001"); err != nil {
		t.Fatal(err)
	}

	rootA := filepath.Join(tmp, "Japanese")
	// Completed work directory
	workDir1 := filepath.Join(rootA, "2025", "RJ01234567")
	if err := os.MkdirAll(workDir1, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workDir1, "track01.mp3"), []byte("audio"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Incomplete work directory (only .part file -> must be ignored)
	workDirPart := filepath.Join(rootA, "2025", "RJ09999999")
	if err := os.MkdirAll(workDirPart, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workDirPart, "track01.mp3.part"), []byte("partial"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Interrupted work directory (has .downloading marker + partial completed tracks -> must be ignored)
	workDirDownloading := filepath.Join(rootA, "2025", "RJ08888888")
	if err := os.MkdirAll(workDirDownloading, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workDirDownloading, DownloadingMarker), []byte("RJ08888888\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workDirDownloading, "01.mp3"), []byte("audio"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Metadata-only directory (must be ignored)
	workDirMetaOnly := filepath.Join(rootA, "2025", "RJ07777777")
	if err := os.MkdirAll(workDirMetaOnly, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workDirMetaOnly, "metadata.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Archive file (.zip) in another target dir
	rootB := filepath.Join(tmp, "Chinese")
	if err := os.MkdirAll(rootB, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rootB, "[SUB] RJ02223333.zip"), []byte("zipdata"), 0o644); err != nil {
		t.Fatal(err)
	}

	merged, res, err := SyncLocalWorksToArchive(archivePath, []string{rootA, rootB}, true)
	if err != nil {
		t.Fatalf("sync failed: %v", err)
	}
	if res.ScannedDirs != 2 {
		t.Fatalf("expected 2 scanned dirs, got %d", res.ScannedDirs)
	}
	if _, ok := merged["RJ00000001"]; !ok {
		t.Fatal("missing existing archive code RJ00000001")
	}
	if _, ok := merged["RJ01234567"]; !ok {
		t.Fatal("missing local folder code RJ01234567")
	}
	if _, ok := merged["RJ02223333"]; !ok {
		t.Fatal("missing local zip code RJ02223333")
	}
	if _, ok := merged["RJ09999999"]; ok {
		t.Fatal("incomplete .part-only folder RJ09999999 should NOT be marked downloaded")
	}
	if _, ok := merged["RJ08888888"]; ok {
		t.Fatal("interrupted .downloading folder RJ08888888 should NOT be marked downloaded")
	}
	if _, ok := merged["RJ07777777"]; ok {
		t.Fatal("metadata-only folder RJ07777777 should NOT be marked downloaded")
	}
	if len(res.NewlyArchived) != 2 {
		t.Fatalf("expected 2 newly archived codes, got %v", res.NewlyArchived)
	}

	// Re-read archive file to confirm backfill persisted
	reRead, err := ReadArchive(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	if len(reRead) != 3 {
		t.Fatalf("expected 3 codes persisted in archive, got %d", len(reRead))
	}
}

func TestRenderWorkDirectoryAndSanitize(t *testing.T) {
	cfg := config.DefaultConfig().Download
	meta := WorkMetadata{
		Code:        "RJ01234567",
		WorkID:      1234567,
		Title:       "Test:Title*With?Chars",
		Circle:      "CON",
		ReleaseDate: "2025-06-01",
		Year:        "2025",
	}
	dir, err := RenderWorkDirectory(cfg, "/downloads", meta, "playlist")
	if err != nil {
		t.Fatal(err)
	}
	expected := filepath.Join("/downloads", "2025", "RJ01234567")
	if dir != expected {
		t.Fatalf("expected %q, got %q", expected, dir)
	}
	if got := SanitizePathComponent("CON", "untitled"); got != "_CON" {
		t.Fatalf("expected _CON, got %q", got)
	}
}

func TestSchedulerValidation(t *testing.T) {
	spec, next, err := ValidateCronSpec(config.SchedulerConfig{Mode: "daily", DailyTime: "03:30"})
	if err != nil || spec != "30 3 * * *" || next == "" {
		t.Fatalf("unexpected daily spec=%q next=%q err=%v", spec, next, err)
	}
	spec, next, err = ValidateCronSpec(config.SchedulerConfig{Mode: "cron", CronExpression: "0 */6 * * *"})
	if err != nil || spec != "0 */6 * * *" || next == "" {
		t.Fatalf("unexpected cron spec=%q next=%q err=%v", spec, next, err)
	}
	if _, _, err := ValidateCronSpec(config.SchedulerConfig{Mode: "cron", CronExpression: "bad cron"}); err == nil {
		t.Fatal("expected error for invalid cron expression")
	}
}

func TestCleanIncompleteAndRemoveArchive(t *testing.T) {
	tmp := t.TempDir()
	archivePath := filepath.Join(tmp, "downloaded_archive.txt")
	if err := AppendArchive(archivePath, "RJ01111111", "RJ02222222"); err != nil {
		t.Fatal(err)
	}

	// Complete folder -> must be kept
	okDir := filepath.Join(tmp, "2025", "RJ01111111")
	if err := os.MkdirAll(okDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(okDir, "01.mp3"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Incomplete folder with .downloading -> must be deleted
	badDir := filepath.Join(tmp, "2025", "RJ02222222")
	if err := os.MkdirAll(badDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(badDir, DownloadingMarker), []byte("RJ02222222\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(badDir, "01.mp3"), []byte("partial"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := CleanIncompleteWorks([]string{tmp})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.RemovedDirs) != 1 || len(res.RemovedCodes) != 1 || res.RemovedCodes[0] != "RJ02222222" {
		t.Fatalf("unexpected clean result: %+v", res)
	}
	if _, err := os.Stat(okDir); err != nil {
		t.Fatalf("complete dir should still exist: %v", err)
	}
	if _, err := os.Stat(badDir); !os.IsNotExist(err) {
		t.Fatalf("incomplete dir should have been removed")
	}

	removed, err := RemoveFromArchive(archivePath, res.RemovedCodes)
	if err != nil || removed != 1 {
		t.Fatalf("expected 1 archive entry removed, got %d err=%v", removed, err)
	}
	remaining, err := ReadArchive(archivePath)
	if err != nil || len(remaining) != 1 {
		t.Fatalf("expected 1 remaining archive code, got %v err=%v", remaining, err)
	}
	if _, ok := remaining["RJ01111111"]; !ok {
		t.Fatal("expected RJ01111111 to remain in archive")
	}
}
