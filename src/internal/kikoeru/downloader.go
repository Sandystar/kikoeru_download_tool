package kikoeru

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"kikoeru_download_tool/internal/config"
)

const minSpeedSampleInterval = 250 * time.Millisecond

// FileEvent describes the progress snapshot of a single file transfer.
type FileEvent struct {
	Name            string  `json:"name"`
	Index           int     `json:"index"`
	Count           int     `json:"count"`
	DownloadedBytes int64   `json:"downloaded_bytes"`
	TotalBytes      *int64  `json:"total_bytes"`
	SpeedBPS        float64 `json:"speed_bps"`
}

// FileEventCallback receives file_start / file_progress / file_skip / file_done updates.
type FileEventCallback func(kind string, ev FileEvent)

// Downloader defines the local download surface used by the engine.
type Downloader interface {
	CollectFiles(tracks []any) []DownloadFile
	SaveMetadata(directory string, meta WorkMetadata) error
	DownloadFiles(ctx context.Context, directory string, files []DownloadFile, report FileEventCallback) error
}

// LocalDownloader downloads track trees to local disk with .part atomic writes.
type LocalDownloader struct {
	asmrCfg    config.AsmrConfig
	dlCfg      config.DownloadConfig
	httpClient *http.Client
}

// NewLocalDownloader constructs a LocalDownloader.
func NewLocalDownloader(asmrCfg config.AsmrConfig, dlCfg config.DownloadConfig, proxyCfg config.ProxyConfig) *LocalDownloader {
	timeout := time.Duration(dlCfg.FileTimeoutSeconds * float64(time.Second))
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	client, err := NewStreamingHTTPClient(timeout, proxyCfg)
	if err != nil {
		client = &http.Client{}
	}
	return &LocalDownloader{
		asmrCfg:    asmrCfg,
		dlCfg:      dlCfg,
		httpClient: client,
	}
}

// CollectFiles flattens a nested track tree into a list of downloadable files.
func (d *LocalDownloader) CollectFiles(tracks []any) []DownloadFile {
	var files []DownloadFile
	collectRecursive(tracks, d.asmrCfg.APIBaseURL, nil, &files)
	return files
}

// SaveMetadata writes metadata.json into the work directory when enabled.
func (d *LocalDownloader) SaveMetadata(directory string, meta WorkMetadata) error {
	if !d.dlCfg.SaveMetadataJSON {
		return nil
	}
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(meta.Raw, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(directory, "metadata.json"), raw, 0o644)
}

// DownloadFiles downloads files sequentially into directory, respecting ctx cancellation.
func (d *LocalDownloader) DownloadFiles(ctx context.Context, directory string, files []DownloadFile, report FileEventCallback) error {
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return err
	}
	total := len(files)
	for i, file := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		targetPath := resolveTargetPath(directory, file)
		if err := d.downloadOne(ctx, file, targetPath, i+1, total, report); err != nil {
			return err
		}
	}
	return nil
}

func (d *LocalDownloader) downloadOne(
	ctx context.Context,
	file DownloadFile,
	targetPath string,
	index, count int,
	report FileEventCallback,
) error {
	displayName := strings.Join(file.RelativeParts, "/")
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		return err
	}

	if !d.dlCfg.OverwriteExisting {
		if _, err := os.Stat(targetPath); err == nil {
			report("skip", FileEvent{Name: displayName, Index: index, Count: count})
			return nil
		}
	}

	tempPath := targetPath + ".part"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, file.URL, nil)
	if err != nil {
		return fmt.Errorf("build download request failed %s: %w", file.URL, err)
	}

	resp, err := d.httpClient.Do(req)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return context.Canceled
		}
		return fmt.Errorf("download failed %s -> %s: %w", file.URL, targetPath, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("download failed %s: HTTP %d", file.URL, resp.StatusCode)
	}

	totalBytes := responseTotalSize(resp, file)
	report("start", FileEvent{
		Name:       displayName,
		Index:      index,
		Count:      count,
		TotalBytes: totalBytes,
	})

	f, err := os.Create(tempPath)
	if err != nil {
		return fmt.Errorf("create temp file failed %s: %w", tempPath, err)
	}

	chunkSize := d.dlCfg.ChunkSizeBytes
	if chunkSize < 8192 {
		chunkSize = 1024 * 1024
	}
	buf := make([]byte, chunkSize)

	var downloaded int64
	startedAt := time.Now()
	lastSampleAt := startedAt
	var lastSampleBytes int64
	var speedBPS float64

	cleanup := func() {
		_ = f.Close()
		_ = os.Remove(tempPath)
	}

	for {
		if err := ctx.Err(); err != nil {
			cleanup()
			return err
		}

		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, writeErr := f.Write(buf[:n]); writeErr != nil {
				cleanup()
				return fmt.Errorf("write file failed %s: %w", targetPath, writeErr)
			}
			downloaded += int64(n)
			now := time.Now()
			elapsed := now.Sub(lastSampleAt)
			if elapsed >= minSpeedSampleInterval {
				speedBPS = float64(downloaded-lastSampleBytes) / elapsed.Seconds()
				lastSampleAt = now
				lastSampleBytes = downloaded
				report("progress", FileEvent{
					Name:            displayName,
					Index:           index,
					Count:           count,
					DownloadedBytes: downloaded,
					TotalBytes:      totalBytes,
					SpeedBPS:        speedBPS,
				})
			} else if speedBPS == 0 {
				totalElapsed := now.Sub(startedAt).Seconds()
				if totalElapsed < 0.001 {
					totalElapsed = 0.001
				}
				speedBPS = float64(downloaded) / totalElapsed
			}
		}

		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			cleanup()
			if errors.Is(readErr, context.Canceled) {
				return context.Canceled
			}
			return fmt.Errorf("read stream failed %s: %w", file.URL, readErr)
		}
	}

	if err := f.Close(); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("close temp file failed %s: %w", tempPath, err)
	}

	if downloaded > lastSampleBytes {
		elapsed := time.Since(lastSampleAt).Seconds()
		if elapsed < 0.001 {
			elapsed = 0.001
		}
		speedBPS = float64(downloaded-lastSampleBytes) / elapsed
	}

	if err := os.Rename(tempPath, targetPath); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("rename file failed %s -> %s: %w", tempPath, targetPath, err)
	}

	report("done", FileEvent{
		Name:            displayName,
		Index:           index,
		Count:           count,
		DownloadedBytes: downloaded,
		TotalBytes:      totalBytes,
		SpeedBPS:        speedBPS,
	})
	return nil
}

func collectRecursive(nodes []any, apiBaseURL string, parentParts []string, out *[]DownloadFile) {
	for _, raw := range nodes {
		node, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		title := nodeTitle(node)
		if children, ok := node["children"].([]any); ok && len(children) > 0 {
			nextParts := append(append([]string{}, parentParts...), SanitizePathComponent(title, "untitled"))
			collectRecursive(children, apiBaseURL, nextParts, out)
			continue
		}

		dlURL, _ := node["mediaDownloadUrl"].(string)
		if dlURL == "" {
			continue
		}
		absURL := resolveAbsoluteURL(apiBaseURL, dlURL)
		fallbackName := filenameFromURL(absURL)
		if title == "" {
			title = fallbackName
		}
		filename := SanitizePathComponent(title, "download.bin")

		var sizePtr *int64
		if sz, ok := node["size"].(float64); ok && sz >= 0 {
			v := int64(sz)
			sizePtr = &v
		}

		rel := append(append([]string{}, parentParts...), filename)
		*out = append(*out, DownloadFile{
			URL:           absURL,
			RelativeParts: rel,
			Title:         filename,
			Size:          sizePtr,
		})
	}
}

func nodeTitle(node map[string]any) string {
	if s, ok := node["title"].(string); ok && s != "" {
		return s
	}
	if s, ok := node["name"].(string); ok && s != "" {
		return s
	}
	return ""
}

func resolveAbsoluteURL(baseURL, rawURL string) string {
	if strings.HasPrefix(rawURL, "http://") || strings.HasPrefix(rawURL, "https://") {
		return rawURL
	}
	base, err := url.Parse(baseURL)
	if err != nil {
		return rawURL
	}
	ref, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	return base.ResolveReference(ref).String()
}

func filenameFromURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "download.bin"
	}
	name := path.Base(u.Path)
	if name == "" || name == "." || name == "/" {
		return "download.bin"
	}
	return name
}

func resolveTargetPath(root string, file DownloadFile) string {
	parts := make([]string, 0, len(file.RelativeParts)+1)
	parts = append(parts, root)
	for _, p := range file.RelativeParts {
		parts = append(parts, SanitizePathComponent(p, "untitled"))
	}
	return filepath.Join(parts...)
}

func responseTotalSize(resp *http.Response, file DownloadFile) *int64 {
	if cl := resp.Header.Get("Content-Length"); cl != "" {
		if n, err := strconv.ParseInt(cl, 10, 64); err == nil && n >= 0 {
			return &n
		}
	}
	if resp.ContentLength >= 0 {
		v := resp.ContentLength
		return &v
	}
	return file.Size
}
