package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// AsmrEndpoints defines the remote API endpoint paths.
type AsmrEndpoints struct {
	Login         string `json:"login"`
	Playlists     string `json:"playlists"`
	PlaylistWorks string `json:"playlist_works"`
	WorkInfo      string `json:"work_info"`
	Tracks        string `json:"tracks"`
	Search        string `json:"search"`
}

// AsmrConfig holds remote audio site connection settings.
type AsmrConfig struct {
	APIBaseURL            string        `json:"api_base_url"`
	Username              string        `json:"username"`
	Password              string        `json:"password"`
	PageSize              int           `json:"page_size"`
	RequestTimeoutSeconds float64       `json:"request_timeout_seconds"`
	TracksVersion         *int          `json:"tracks_version"`
	Endpoints             AsmrEndpoints `json:"endpoints"`
}

// DownloadTarget represents one preset download target.
type DownloadTarget struct {
	Name            string   `json:"name"`
	RootPath        string   `json:"root_path"`
	PlaylistURLs    []string `json:"playlist_urls"`
	Tags            []string `json:"tags"`
	ScheduleEnabled bool     `json:"schedule_enabled"`
}

// DownloadConfig holds shared download behavior and preset targets.
type DownloadConfig struct {
	PathTemplate            string           `json:"path_template"`
	UnknownYearFolder       string           `json:"unknown_year_folder"`
	ArchivePath             string           `json:"archive_path"`
	ScanLocalBeforeDownload bool             `json:"scan_local_before_download"`
	OverwriteExisting       bool             `json:"overwrite_existing"`
	SaveMetadataJSON        bool             `json:"save_metadata_json"`
	FileTimeoutSeconds      float64          `json:"file_timeout_seconds"`
	ChunkSizeBytes          int              `json:"chunk_size_bytes"`
	AppendArchiveOnSuccess  bool             `json:"append_archive_on_success"`
	StopOnError             bool             `json:"stop_on_error"`
	DryRun                  bool             `json:"dry_run"`
	Targets                 []DownloadTarget `json:"targets"`
}

// SchedulerConfig controls automated/scheduled downloads.
type SchedulerConfig struct {
	Enabled         bool   `json:"enabled"`
	Mode            string `json:"mode"`             // "interval" | "daily" | "cron"
	IntervalMinutes int    `json:"interval_minutes"` // used when mode == "interval"
	DailyTime       string `json:"daily_time"`       // "HH:MM", used when mode == "daily"
	CronExpression  string `json:"cron_expression"`  // 5-field cron, used when mode == "cron"
}

// ProxyConfig controls outbound HTTP/SOCKS5 proxy routing.
type ProxyConfig struct {
	Enabled bool   `json:"enabled"`
	URL     string `json:"url"`
}

// AppConfig is the unified configuration persisted in ./data/configs/base.json.
type AppConfig struct {
	Language         string          `json:"language"`
	Theme            string          `json:"theme"` // "dark" | "light" | "system"
	LogLevel         string          `json:"log_level"`
	LogRetentionDays int             `json:"log_retention_days"`
	Proxy            ProxyConfig     `json:"proxy"`
	Asmr             AsmrConfig      `json:"asmr"`
	Download         DownloadConfig  `json:"download"`
	Scheduler        SchedulerConfig `json:"scheduler"`
	TaskHistoryLimit int             `json:"task_history_limit"`
}

// DefaultConfig returns a valid AppConfig populated with sensible defaults.
func DefaultConfig() AppConfig {
	tracksV := 2
	return AppConfig{
		Language:         "zh-CN",
		Theme:            "dark",
		LogLevel:         "info",
		LogRetentionDays: 7,
		Proxy: ProxyConfig{
			Enabled: false,
			URL:     "http://127.0.0.1:7890",
		},
		Asmr: AsmrConfig{
			APIBaseURL:            "",
			Username:              "",
			Password:              "",
			PageSize:              100,
			RequestTimeoutSeconds: 30,
			TracksVersion:         &tracksV,
			Endpoints: AsmrEndpoints{
				Login:         "",
				Playlists:     "",
				PlaylistWorks: "",
				WorkInfo:      "",
				Tracks:        "",
				Search:        "",
			},
		},
		Download: DownloadConfig{
			PathTemplate:            "{year}/{code}",
			UnknownYearFolder:       "unknown-year",
			ArchivePath:             "./data/downloaded_archive.txt",
			ScanLocalBeforeDownload: true,
			OverwriteExisting:       false,
			SaveMetadataJSON:        true,
			FileTimeoutSeconds:      120,
			ChunkSizeBytes:          1024 * 1024,
			AppendArchiveOnSuccess:  true,
			StopOnError:             false,
			DryRun:                  false,
			Targets:                 []DownloadTarget{},
		},
		Scheduler: SchedulerConfig{
			Enabled:         false,
			Mode:            "interval",
			IntervalMinutes: 360,
			DailyTime:       "03:00",
			CronExpression:  "0 3 * * *",
		},
		TaskHistoryLimit: 200,
	}
}

// NormalizeAndValidate cleans fields, fills missing defaults, and validates constraints.
func (c *AppConfig) NormalizeAndValidate() error {
	def := DefaultConfig()

	c.Language = strings.TrimSpace(c.Language)
	if c.Language == "" {
		c.Language = def.Language
	}
	switch c.Theme {
	case "dark", "light", "system":
	default:
		c.Theme = def.Theme
	}
	switch strings.ToLower(strings.TrimSpace(c.LogLevel)) {
	case "debug", "info", "warn", "error":
		c.LogLevel = strings.ToLower(strings.TrimSpace(c.LogLevel))
	default:
		c.LogLevel = def.LogLevel
	}
	if c.LogRetentionDays < 1 {
		c.LogRetentionDays = def.LogRetentionDays
	}
	if c.TaskHistoryLimit < 10 {
		c.TaskHistoryLimit = def.TaskHistoryLimit
	} else if c.TaskHistoryLimit > 5000 {
		c.TaskHistoryLimit = 5000
	}

	// Proxy settings
	c.Proxy.URL = strings.TrimSpace(c.Proxy.URL)
	if c.Proxy.URL == "" {
		c.Proxy.URL = def.Proxy.URL
	}
	if c.Proxy.Enabled {
		if !strings.HasPrefix(c.Proxy.URL, "http://") &&
			!strings.HasPrefix(c.Proxy.URL, "https://") &&
			!strings.HasPrefix(c.Proxy.URL, "socks5://") &&
			!strings.HasPrefix(c.Proxy.URL, "socks5h://") {
			return errors.New("proxy.url must start with http://, https://, or socks5://")
		}
	}

	// ASMR settings
	c.Asmr.APIBaseURL = strings.TrimRight(strings.TrimSpace(c.Asmr.APIBaseURL), "/")
	if c.Asmr.APIBaseURL != "" && !strings.HasPrefix(c.Asmr.APIBaseURL, "http://") && !strings.HasPrefix(c.Asmr.APIBaseURL, "https://") {
		return errors.New("asmr.api_base_url must start with http:// or https://")
	}
	c.Asmr.Username = strings.TrimSpace(c.Asmr.Username)
	c.Asmr.Password = strings.TrimSpace(c.Asmr.Password)
	if c.Asmr.PageSize < 1 || c.Asmr.PageSize > 200 {
		c.Asmr.PageSize = def.Asmr.PageSize
	}
	if c.Asmr.RequestTimeoutSeconds <= 0 {
		c.Asmr.RequestTimeoutSeconds = def.Asmr.RequestTimeoutSeconds
	}
	c.Asmr.Endpoints.Login = normalizeEndpoint(c.Asmr.Endpoints.Login)
	c.Asmr.Endpoints.Playlists = normalizeEndpoint(c.Asmr.Endpoints.Playlists)
	c.Asmr.Endpoints.PlaylistWorks = normalizeEndpoint(c.Asmr.Endpoints.PlaylistWorks)
	c.Asmr.Endpoints.WorkInfo = normalizeEndpoint(c.Asmr.Endpoints.WorkInfo)
	c.Asmr.Endpoints.Tracks = normalizeEndpoint(c.Asmr.Endpoints.Tracks)
	c.Asmr.Endpoints.Search = normalizeEndpoint(c.Asmr.Endpoints.Search)

	// Download settings
	c.Download.PathTemplate = strings.TrimSpace(c.Download.PathTemplate)
	if c.Download.PathTemplate == "" {
		c.Download.PathTemplate = def.Download.PathTemplate
	}
	if !strings.Contains(c.Download.PathTemplate, "{code}") {
		return errors.New("download.path_template must contain {code}")
	}
	c.Download.UnknownYearFolder = strings.TrimSpace(c.Download.UnknownYearFolder)
	if c.Download.UnknownYearFolder == "" {
		c.Download.UnknownYearFolder = def.Download.UnknownYearFolder
	}
	c.Download.ArchivePath = strings.TrimSpace(c.Download.ArchivePath)
	if c.Download.ArchivePath == "" {
		c.Download.ArchivePath = def.Download.ArchivePath
	}
	if c.Download.FileTimeoutSeconds <= 0 {
		c.Download.FileTimeoutSeconds = def.Download.FileTimeoutSeconds
	}
	if c.Download.ChunkSizeBytes < 8192 {
		c.Download.ChunkSizeBytes = def.Download.ChunkSizeBytes
	}
	if c.Download.Targets == nil {
		c.Download.Targets = []DownloadTarget{}
	}
	for i := range c.Download.Targets {
		t := &c.Download.Targets[i]
		t.Name = strings.TrimSpace(t.Name)
		if t.Name == "" {
			t.Name = fmt.Sprintf("Target %d", i+1)
		}
		t.RootPath = strings.TrimSpace(t.RootPath)
		if t.RootPath == "" {
			return fmt.Errorf("target %q: root_path cannot be empty", t.Name)
		}
		t.PlaylistURLs = cleanStringSlice(t.PlaylistURLs)
		t.Tags = cleanStringSlice(t.Tags)
		if len(t.PlaylistURLs) == 0 && len(t.Tags) == 0 {
			return fmt.Errorf("target %q: at least one playlist URL or tag is required", t.Name)
		}
	}

	// Scheduler settings
	switch c.Scheduler.Mode {
	case "interval", "daily", "cron":
	default:
		c.Scheduler.Mode = def.Scheduler.Mode
	}
	if c.Scheduler.IntervalMinutes < 5 {
		c.Scheduler.IntervalMinutes = def.Scheduler.IntervalMinutes
	}
	if strings.TrimSpace(c.Scheduler.DailyTime) == "" {
		c.Scheduler.DailyTime = def.Scheduler.DailyTime
	}
	if strings.TrimSpace(c.Scheduler.CronExpression) == "" {
		c.Scheduler.CronExpression = def.Scheduler.CronExpression
	}

	return nil
}

func normalizeEndpoint(val string) string {
	trimmed := strings.TrimSpace(val)
	if trimmed == "" {
		return ""
	}
	if !strings.HasPrefix(trimmed, "/") {
		return "/" + trimmed
	}
	return trimmed
}

func cleanStringSlice(items []string) []string {
	out := make([]string, 0, len(items))
	for _, s := range items {
		if trimmed := strings.TrimSpace(s); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

// Manager provides thread-safe access to AppConfig backed by base.json.
type Manager struct {
	mu       sync.RWMutex
	filePath string
	cfg      AppConfig
}

// NewManager loads base.json from dataDir, creating it with defaults if missing.
func NewManager(dataDir string) (*Manager, error) {
	filePath := GetBaseConfigPath(dataDir)
	m := &Manager{
		filePath: filePath,
		cfg:      DefaultConfig(),
	}

	if err := os.MkdirAll(filepath.Dir(filePath), 0o755); err != nil {
		return nil, fmt.Errorf("create config dir: %w", err)
	}

	raw, err := os.ReadFile(filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if saveErr := m.saveLocked(); saveErr != nil {
				return nil, saveErr
			}
			return m, nil
		}
		return nil, fmt.Errorf("read config file: %w", err)
	}

	cfg := DefaultConfig()
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("parse config file %s: %w", filePath, err)
	}
	if err := cfg.NormalizeAndValidate(); err != nil {
		return nil, fmt.Errorf("validate config file %s: %w", filePath, err)
	}
	m.cfg = cfg
	return m, nil
}

// FilePath returns the absolute path of base.json.
func (m *Manager) FilePath() string {
	return m.filePath
}

// GetConfig returns a deep copy of the current configuration.
func (m *Manager) GetConfig() AppConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return cloneConfig(m.cfg)
}

// UpdateConfig validates and persists a new configuration atomically.
func (m *Manager) UpdateConfig(next AppConfig) (AppConfig, error) {
	if err := next.NormalizeAndValidate(); err != nil {
		return AppConfig{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cfg = cloneConfig(next)
	if err := m.saveLocked(); err != nil {
		return AppConfig{}, err
	}
	return cloneConfig(m.cfg), nil
}

func (m *Manager) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(m.filePath), 0o755); err != nil {
		return fmt.Errorf("ensure config dir: %w", err)
	}
	data, err := json.MarshalIndent(m.cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	data = append(data, '\n')
	tmpPath := m.filePath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o644); err != nil {
		return fmt.Errorf("write temp config: %w", err)
	}
	if err := os.Rename(tmpPath, m.filePath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("replace config file: %w", err)
	}
	return nil
}

func cloneConfig(src AppConfig) AppConfig {
	dst := src
	if src.Asmr.TracksVersion != nil {
		v := *src.Asmr.TracksVersion
		dst.Asmr.TracksVersion = &v
	}
	dst.Download.Targets = make([]DownloadTarget, len(src.Download.Targets))
	for i, t := range src.Download.Targets {
		nt := t
		nt.PlaylistURLs = append([]string{}, t.PlaylistURLs...)
		nt.Tags = append([]string{}, t.Tags...)
		dst.Download.Targets[i] = nt
	}
	return dst
}
