package kikoeru

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/robfig/cron/v3"
	"kikoeru_download_tool/internal/config"
)

// SchedulerStatus is the JSON snapshot exposed to the frontend.
type SchedulerStatus struct {
	Enabled      bool   `json:"enabled"`
	Mode         string `json:"mode"`
	CronSpec     string `json:"cron_spec"`
	NextRunAt    string `json:"next_run_at"`
	LastRunAt    string `json:"last_run_at"`
	LastResult   string `json:"last_result"`
	LastSummary  string `json:"last_summary"`
	ConfigError  string `json:"config_error"`
}

// Scheduler manages automated/periodic download execution.
type Scheduler struct {
	mu          sync.Mutex
	cronRunner  *cron.Cron
	entryID     cron.EntryID
	cfg         config.SchedulerConfig
	onTrigger   func()
	lastRunAt   time.Time
	lastResult  string // "" | "ok" | "skipped" | "error" | "cancelled"
	lastSummary string
	configErr   string
}

var standardCronParser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor)

// NewScheduler constructs a Scheduler. Call ApplyConfig to start or update it.
func NewScheduler(onTrigger func()) *Scheduler {
	return &Scheduler{
		onTrigger: onTrigger,
	}
}

// BuildCronSpec converts SchedulerConfig into a 5-field cron/descriptor spec and validates it.
func BuildCronSpec(cfg config.SchedulerConfig) (string, cron.Schedule, error) {
	var spec string
	switch cfg.Mode {
	case "daily":
		parts := strings.Split(strings.TrimSpace(cfg.DailyTime), ":")
		if len(parts) != 2 {
			return "", nil, fmt.Errorf("daily time must use HH:MM format (e.g. 03:00)")
		}
		h, err1 := strconv.Atoi(parts[0])
		m, err2 := strconv.Atoi(parts[1])
		if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
			return "", nil, fmt.Errorf("invalid daily time: %s", cfg.DailyTime)
		}
		spec = fmt.Sprintf("%d %d * * *", m, h)
	case "cron":
		spec = strings.TrimSpace(cfg.CronExpression)
		if spec == "" {
			return "", nil, fmt.Errorf("cron expression cannot be empty")
		}
	default: // "interval"
		mins := cfg.IntervalMinutes
		if mins < 5 {
			mins = 5
		}
		spec = fmt.Sprintf("@every %dm", mins)
	}

	sched, err := standardCronParser.Parse(spec)
	if err != nil {
		return spec, nil, fmt.Errorf("failed to parse schedule expression (%s): %w", spec, err)
	}
	return spec, sched, nil
}

// ValidateCronSpec validates a SchedulerConfig and returns the next scheduled run time.
func ValidateCronSpec(cfg config.SchedulerConfig) (string, string, error) {
	spec, sched, err := BuildCronSpec(cfg)
	if err != nil {
		return spec, "", err
	}
	next := sched.Next(time.Now()).Format(time.RFC3339)
	return spec, next, nil
}

// ApplyConfig stops any existing schedule and applies the new configuration.
func (s *Scheduler) ApplyConfig(cfg config.SchedulerConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.cronRunner != nil {
		ctx := s.cronRunner.Stop()
		<-ctx.Done()
		s.cronRunner = nil
		s.entryID = 0
	}

	s.cfg = cfg
	s.configErr = ""

	if !cfg.Enabled {
		return nil
	}

	spec, _, err := BuildCronSpec(cfg)
	if err != nil {
		s.configErr = err.Error()
		return err
	}

	runner := cron.New(cron.WithParser(standardCronParser))
	id, err := runner.AddFunc(spec, func() {
		if s.onTrigger != nil {
			s.onTrigger()
		}
	})
	if err != nil {
		s.configErr = err.Error()
		return err
	}

	runner.Start()
	s.cronRunner = runner
	s.entryID = id
	return nil
}

// RecordRun updates the last run metadata after a scheduled trigger settles.
func (s *Scheduler) RecordRun(result, summary string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastRunAt = time.Now()
	s.lastResult = result
	s.lastSummary = summary
}

// Status returns a snapshot of the scheduler state.
func (s *Scheduler) Status() SchedulerStatus {
	s.mu.Lock()
	defer s.mu.Unlock()

	spec, _, _ := BuildCronSpec(s.cfg)
	st := SchedulerStatus{
		Enabled:     s.cfg.Enabled,
		Mode:        s.cfg.Mode,
		CronSpec:    spec,
		LastResult:  s.lastResult,
		LastSummary: s.lastSummary,
		ConfigError: s.configErr,
	}
	if !s.lastRunAt.IsZero() {
		st.LastRunAt = s.lastRunAt.Format(time.RFC3339)
	}
	if s.cronRunner != nil && s.entryID != 0 {
		entry := s.cronRunner.Entry(s.entryID)
		if !entry.Next.IsZero() {
			st.NextRunAt = entry.Next.Format(time.RFC3339)
		}
	}
	return st
}

// Stop shuts down the background cron runner.
func (s *Scheduler) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cronRunner != nil {
		ctx := s.cronRunner.Stop()
		<-ctx.Done()
		s.cronRunner = nil
		s.entryID = 0
	}
}
