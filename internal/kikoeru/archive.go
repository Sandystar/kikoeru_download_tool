package kikoeru

import (
	"bufio"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const DownloadingMarker = ".downloading"

var archiveFileExtensions = map[string]struct{}{
	".zip": {},
	".rar": {},
	".7z":  {},
	".tar": {},
	".gz":  {},
	".tgz": {},
	".cbz": {},
	".cbr": {},
}

// ReadArchive reads previously downloaded work codes from a line-based archive file.
func ReadArchive(path string) (map[string]struct{}, error) {
	codes := make(map[string]struct{})
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return codes, nil
		}
		return nil, err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		for _, code := range ExtractAllCodes(line) {
			codes[code] = struct{}{}
		}
	}
	return codes, scanner.Err()
}

// AppendArchive appends one or more work codes to the archive file.
func AppendArchive(path string, codes ...string) error {
	if len(codes) == 0 {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()

	for _, c := range codes {
		c = strings.ToUpper(strings.TrimSpace(c))
		if c == "" {
			continue
		}
		if _, err := f.WriteString(c + "\n"); err != nil {
			return err
		}
	}
	return nil
}

// RemoveFromArchive removes the specified work codes from the archive file while
// preserving comments and all other lines.
func RemoveFromArchive(path string, codes []string) (int, error) {
	if len(codes) == 0 || strings.TrimSpace(path) == "" {
		return 0, nil
	}
	removeSet := make(map[string]struct{}, len(codes))
	for _, c := range codes {
		if upper := strings.ToUpper(strings.TrimSpace(c)); upper != "" {
			removeSet[upper] = struct{}{}
		}
	}
	if len(removeSet) == 0 {
		return 0, nil
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}

	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	kept := make([]string, 0, len(lines))
	removed := 0

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			kept = append(kept, line)
			continue
		}
		lineCodes := ExtractAllCodes(trimmed)
		shouldDrop := false
		for _, lc := range lineCodes {
			if _, ok := removeSet[lc]; ok {
				shouldDrop = true
				break
			}
		}
		if shouldDrop {
			removed++
			continue
		}
		kept = append(kept, line)
	}

	if removed == 0 {
		return 0, nil
	}

	content := strings.Join(kept, "\n")
	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, []byte(content), 0o644); err != nil {
		return 0, err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return 0, err
	}
	return removed, nil
}

// CleanIncompleteResult summarizes what was removed by CleanIncompleteWorks.
type CleanIncompleteResult struct {
	ScannedDirs     int      `json:"scanned_dirs"`
	RemovedDirs     []string `json:"removed_dirs"`
	RemovedCodes    []string `json:"removed_codes"`
	ArchiveRemoved  int      `json:"archive_removed"`
}

// CleanIncompleteWorks scans rootDirs for work directories that are incomplete
// (have a .downloading marker or contain no completed content files besides .part/metadata.json)
// and deletes them so future downloads start fresh.
func CleanIncompleteWorks(rootDirs []string) (CleanIncompleteResult, error) {
	res := CleanIncompleteResult{
		RemovedDirs:  []string{},
		RemovedCodes: []string{},
	}
	seenDirs := make(map[string]struct{})
	codeSet := make(map[string]struct{})

	for _, rawDir := range rootDirs {
		dir := strings.TrimSpace(rawDir)
		if dir == "" {
			continue
		}
		cleaned := filepath.Clean(dir)
		if _, ok := seenDirs[cleaned]; ok {
			continue
		}
		seenDirs[cleaned] = struct{}{}

		info, err := os.Stat(cleaned)
		if err != nil || !info.IsDir() {
			continue
		}
		res.ScannedDirs++

		_ = filepath.WalkDir(cleaned, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil || path == cleaned || !d.IsDir() {
				return nil
			}
			codes := ExtractAllCodes(d.Name())
			if len(codes) == 0 {
				return nil
			}
			if !dirHasCompletedContent(path) {
				if rmErr := os.RemoveAll(path); rmErr == nil {
					res.RemovedDirs = append(res.RemovedDirs, path)
					for _, c := range codes {
						codeSet[c] = struct{}{}
					}
				}
			}
			return filepath.SkipDir
		})
	}

	for c := range codeSet {
		res.RemovedCodes = append(res.RemovedCodes, c)
	}
	sort.Strings(res.RemovedCodes)
	sort.Strings(res.RemovedDirs)
	return res, nil
}

// LocalScanResult summarizes what was discovered when scanning local download directories.
type LocalScanResult struct {
	ScannedDirs   int      `json:"scanned_dirs"`
	FoundCodes    []string `json:"found_codes"`
	NewlyArchived []string `json:"newly_archived"`
}

// ScanLocalWorks recursively scans the given root directories for existing works.
// A work is considered present if:
//   - A directory name contains an RJ/VJ/BJ code AND the directory contains at least one
//     completed file (ignoring empty folders or folders that only contain `.part` files), OR
//   - An archive file (.zip, .rar, .7z, etc.) has a filename containing an RJ/VJ/BJ code
//     and is non-empty.
func ScanLocalWorks(rootDirs []string) (map[string]struct{}, int) {
	found := make(map[string]struct{})
	seenDirs := make(map[string]struct{})
	scannedCount := 0

	for _, rawDir := range rootDirs {
		dir := strings.TrimSpace(rawDir)
		if dir == "" {
			continue
		}
		cleaned := filepath.Clean(dir)
		if _, ok := seenDirs[cleaned]; ok {
			continue
		}
		seenDirs[cleaned] = struct{}{}

		info, err := os.Stat(cleaned)
		if err != nil || !info.IsDir() {
			continue
		}
		scannedCount++

		_ = filepath.WalkDir(cleaned, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return nil
			}
			if path == cleaned {
				return nil
			}
			name := d.Name()
			if d.IsDir() {
				codes := ExtractAllCodes(name)
				if len(codes) > 0 {
					if dirHasCompletedContent(path) {
						for _, code := range codes {
							found[code] = struct{}{}
						}
					}
					// No need to descend deeply into an already-matched work folder
					return filepath.SkipDir
				}
				return nil
			}

			// File entry: check known archive extensions
			ext := strings.ToLower(filepath.Ext(name))
			if _, isArchive := archiveFileExtensions[ext]; isArchive {
				if fi, statErr := d.Info(); statErr == nil && fi.Size() > 0 {
					for _, code := range ExtractAllCodes(name) {
						found[code] = struct{}{}
					}
				}
			}
			return nil
		})
	}

	return found, scannedCount
}

// SyncLocalWorksToArchive scans rootDirs, merges discovered codes with the archive file,
// and optionally backfills newly discovered local codes into archivePath.
func SyncLocalWorksToArchive(archivePath string, rootDirs []string, backfill bool) (map[string]struct{}, LocalScanResult, error) {
	archived, err := ReadArchive(archivePath)
	if err != nil {
		return nil, LocalScanResult{}, err
	}

	localCodes, scannedDirs := ScanLocalWorks(rootDirs)
	foundSlice := make([]string, 0, len(localCodes))
	var newlyDiscovered []string

	for code := range localCodes {
		foundSlice = append(foundSlice, code)
		if _, exists := archived[code]; !exists {
			archived[code] = struct{}{}
			newlyDiscovered = append(newlyDiscovered, code)
		}
	}

	sort.Strings(foundSlice)
	sort.Strings(newlyDiscovered)

	if backfill && len(newlyDiscovered) > 0 && strings.TrimSpace(archivePath) != "" {
		if err := AppendArchive(archivePath, newlyDiscovered...); err != nil {
			return archived, LocalScanResult{
				ScannedDirs:   scannedDirs,
				FoundCodes:    foundSlice,
				NewlyArchived: newlyDiscovered,
			}, err
		}
	}

	return archived, LocalScanResult{
		ScannedDirs:   scannedDirs,
		FoundCodes:    foundSlice,
		NewlyArchived: newlyDiscovered,
	}, nil
}

// dirHasCompletedContent returns true if dir is NOT marked as in-progress (.downloading)
// and contains at least one completed content file (ignoring .part and standalone metadata.json).
func dirHasCompletedContent(dir string) bool {
	if _, err := os.Stat(filepath.Join(dir, DownloadingMarker)); err == nil {
		return false
	}
	hasFile := false
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		lower := strings.ToLower(d.Name())
		if strings.HasSuffix(lower, ".part") || lower == DownloadingMarker || lower == "metadata.json" {
			return nil
		}
		hasFile = true
		return fs.SkipAll
	})
	return hasFile
}
