package logger

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	logFilePrefix = "app-"
	logFileSuffix = ".log"
	dateLayout    = "2006-01-02"
)

// Logger wraps slog.Logger with daily file rotation and retention cleanup.
type Logger struct {
	mu            sync.Mutex
	logsDir       string
	retentionDays int
	levelVar      *slog.LevelVar
	currentDate   string
	currentFile   *os.File
	writer        *dailyWriter
	slog          *slog.Logger
	stopCh        chan struct{}
	closeOnce     sync.Once
}

// dailyWriter rotates the underlying log file whenever the calendar date changes.
type dailyWriter struct {
	parent *Logger
}

func (w *dailyWriter) Write(p []byte) (int, error) {
	w.parent.mu.Lock()
	defer w.parent.mu.Unlock()

	today := time.Now().Format(dateLayout)
	if w.parent.currentFile == nil || w.parent.currentDate != today {
		if err := w.parent.rotateLocked(today); err != nil {
			// Fall back to stderr if file rotation fails.
			_, _ = os.Stderr.Write(p)
			return len(p), nil
		}
	}
	_, _ = os.Stdout.Write(p)
	return w.parent.currentFile.Write(p)
}

// New initializes the daily rotating logger, runs an immediate cleanup,
// and starts a background 24h cleanup ticker.
func New(logsDir, level string, retentionDays int) (*Logger, error) {
	if err := os.MkdirAll(logsDir, 0o755); err != nil {
		return nil, fmt.Errorf("create logs dir: %w", err)
	}
	if retentionDays < 1 {
		retentionDays = 7
	}

	lv := new(slog.LevelVar)
	lv.Set(parseLevel(level))

	l := &Logger{
		logsDir:       logsDir,
		retentionDays: retentionDays,
		levelVar:      lv,
		stopCh:        make(chan struct{}),
	}
	l.writer = &dailyWriter{parent: l}

	if err := l.rotateLocked(time.Now().Format(dateLayout)); err != nil {
		return nil, err
	}

	handler := slog.NewTextHandler(io.Writer(l.writer), &slog.HandlerOptions{
		Level: lv,
	})
	l.slog = slog.New(handler)
	slog.SetDefault(l.slog)

	// Immediate cleanup on startup
	l.CleanupExpired()

	// Periodic cleanup every 24 hours
	go l.cleanupLoop()

	return l, nil
}

// Slog returns the underlying *slog.Logger.
func (l *Logger) Slog() *slog.Logger {
	return l.slog
}

// UpdateSettings updates log level and retention days dynamically.
func (l *Logger) UpdateSettings(level string, retentionDays int) {
	l.mu.Lock()
	l.levelVar.Set(parseLevel(level))
	if retentionDays >= 1 {
		l.retentionDays = retentionDays
	}
	l.mu.Unlock()
	l.CleanupExpired()
}

// CleanupExpired deletes log files older than retentionDays.
func (l *Logger) CleanupExpired() {
	l.mu.Lock()
	days := l.retentionDays
	dir := l.logsDir
	l.mu.Unlock()

	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	cutoff := time.Now().AddDate(0, 0, -days)
	cutoffDate := time.Date(cutoff.Year(), cutoff.Month(), cutoff.Day(), 0, 0, 0, 0, cutoff.Location())

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasPrefix(name, logFilePrefix) || !strings.HasSuffix(name, logFileSuffix) {
			continue
		}
		datePart := strings.TrimSuffix(strings.TrimPrefix(name, logFilePrefix), logFileSuffix)
		fileDate, err := time.ParseInLocation(dateLayout, datePart, time.Local)
		if err != nil {
			continue
		}
		if fileDate.Before(cutoffDate) {
			fullPath := filepath.Join(dir, name)
			if rmErr := os.Remove(fullPath); rmErr == nil {
				l.slog.Info("removed expired log file", "file", name)
			}
		}
	}
}

// Close stops background cleanup and closes the open log file.
func (l *Logger) Close() {
	l.closeOnce.Do(func() {
		close(l.stopCh)
		l.mu.Lock()
		defer l.mu.Unlock()
		if l.currentFile != nil {
			_ = l.currentFile.Close()
			l.currentFile = nil
		}
	})
}

func (l *Logger) cleanupLoop() {
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			l.CleanupExpired()
		case <-l.stopCh:
			return
		}
	}
}

func (l *Logger) rotateLocked(dateStr string) error {
	if l.currentFile != nil {
		_ = l.currentFile.Close()
		l.currentFile = nil
	}
	path := filepath.Join(l.logsDir, logFilePrefix+dateStr+logFileSuffix)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("open log file %s: %w", path, err)
	}
	l.currentFile = f
	l.currentDate = dateStr
	return nil
}

func parseLevel(level string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// LogContext is a small helper to log with context.
func (l *Logger) LogContext(ctx context.Context, level slog.Level, msg string, attrs ...any) {
	l.slog.Log(ctx, level, msg, attrs...)
}
