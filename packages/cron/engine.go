package cron

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"
)

// Executor is the function signature for executing a cron job.
// The engine calls this when a job is due.
type Executor func(ctx context.Context, job Job) error

// OnSourceChange is the callback function type for source change notifications.
// When a source is modified, the callback receives the source name and its new content.
// If content is empty, the source was removed.
type OnSourceChange func(source, content string)

// LogEntry records a single job execution.
type LogEntry struct {
	Time     time.Time
	Job      Job
	Duration time.Duration
	Err      error
}

// String returns a formatted log line: [time] source status duration
func (e LogEntry) String() string {
	status := "OK"
	if e.Err != nil {
		status = fmt.Sprintf("FAIL: %v", e.Err)
	}
	return fmt.Sprintf("[%s] %-30s %s (%s)",
		e.Time.Format("2006-01-02T15:04:05"),
		e.Job.Source+":"+fmt.Sprint(e.Job.Line),
		status,
		e.Duration.Truncate(time.Millisecond),
	)
}

// Engine is the cron scheduler. It manages job registration and timed execution.
type Engine struct {
	mu       sync.RWMutex
	sources  map[string][]Job // source path -> jobs
	executor Executor
	logs     []LogEntry
	maxLogs  int
	onChange OnSourceChange // callback when source changes

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// NewEngine creates a new cron engine with the given executor function.
// The executor is called whenever a job is due.
func NewEngine(executor Executor) *Engine {
	return &Engine{
		sources:  make(map[string][]Job),
		executor: executor,
		maxLogs:  500,
	}
}

// SetOnChange sets the callback function to be called when a source changes.
// The callback receives the source name and its new content (empty if removed).
func (e *Engine) SetOnChange(cb OnSourceChange) {
	e.onChange = cb
}

// LoadSource parses crontab-format content and registers all jobs from the given source.
// If the source already has jobs, they are replaced entirely.
func (e *Engine) LoadSource(source, content string) error {
	content = strings.TrimSpace(content)
	if content == "" {
		e.RemoveSource(source)
		return nil
	}

	jobs, err := ParseCrontab(source, content)
	if err != nil {
		return err
	}

	e.mu.Lock()
	if len(jobs) == 0 {
		delete(e.sources, source)
		slog.Debug("cron source cleared", "source", source)
	} else {
		e.sources[source] = jobs
		slog.Info("cron source loaded", "source", source, "jobs", len(jobs))
	}
	// Get the content while holding the lock
	newContent := e.sourceContentLocked(source)
	onChange := e.onChange
	e.mu.Unlock()

	// Call callback outside the lock to avoid deadlocks
	if onChange != nil {
		onChange(source, newContent)
	}
	return nil
}

// RemoveSource removes all jobs from the given source.
func (e *Engine) RemoveSource(source string) {
	e.mu.Lock()
	delete(e.sources, source)
	onChange := e.onChange
	e.mu.Unlock()

	slog.Info("cron source removed", "source", source)

	// Call callback outside the lock to avoid deadlocks
	if onChange != nil {
		onChange(source, "")
	}
}

// AllJobs returns a copy of all registered jobs.
func (e *Engine) AllJobs() []Job {
	e.mu.RLock()
	defer e.mu.RUnlock()

	var all []Job
	for _, jobs := range e.sources {
		all = append(all, jobs...)
	}
	return all
}

// JobsBySource returns jobs from the given source.
func (e *Engine) JobsBySource(source string) []Job {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return append([]Job(nil), e.sources[source]...)
}

// SourceContent reconstructs the crontab text from jobs of the given source.
func (e *Engine) SourceContent(source string) string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.sourceContentLocked(source)
}

// sourceContentLocked reconstructs the crontab text while holding the lock.
// Must be called with e.mu held.
func (e *Engine) sourceContentLocked(source string) string {
	jobs := e.sources[source]
	if len(jobs) == 0 {
		return ""
	}
	var lines []string
	for _, j := range jobs {
		lines = append(lines, FormatJobWithMetadata(j))
	}
	return strings.Join(lines, "\n") + "\n"
}

// Sources returns all registered source names in sorted order.
func (e *Engine) Sources() []string {
	e.mu.RLock()
	defer e.mu.RUnlock()

	names := make([]string, 0, len(e.sources))
	for name := range e.sources {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// SourcesByPrefix returns source names that start with the given prefix.
func (e *Engine) SourcesByPrefix(prefix string) []string {
	e.mu.RLock()
	defer e.mu.RUnlock()

	var names []string
	for name := range e.sources {
		if strings.HasPrefix(name, prefix) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

// RunJob executes a single job immediately (manual trigger).
func (e *Engine) RunJob(ctx context.Context, job Job) error {
	return e.executeJob(ctx, job)
}

// RecentLogs returns the most recent n log entries.
func (e *Engine) RecentLogs(n int) []LogEntry {
	e.mu.RLock()
	defer e.mu.RUnlock()

	if n <= 0 || len(e.logs) == 0 {
		return nil
	}
	if n > len(e.logs) {
		n = len(e.logs)
	}
	start := len(e.logs) - n
	result := make([]LogEntry, n)
	copy(result, e.logs[start:])
	return result
}

// Start begins the cron scheduling loop in a background goroutine.
func (e *Engine) Start(ctx context.Context) {
	e.ctx, e.cancel = context.WithCancel(ctx)
	e.wg.Add(1)
	go e.run()
	slog.Info("cron engine started")
}

// Stop stops the cron scheduling loop and waits for completion.
func (e *Engine) Stop() {
	if e.cancel != nil {
		e.cancel()
		e.wg.Wait()
		slog.Info("cron engine stopped")
	}
}

// run is the main scheduling goroutine.
func (e *Engine) run() {
	defer e.wg.Done()

	// Execute @reboot jobs first
	e.executeRebootJobs()

	// Align to the start of the next minute for clean scheduling
	now := time.Now()
	next := now.Truncate(time.Minute).Add(time.Minute)
	alignTimer := time.NewTimer(time.Until(next))
	select {
	case <-alignTimer.C:
	case <-e.ctx.Done():
		alignTimer.Stop()
		return
	}

	// Tick every minute
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()

	e.tick(time.Now())

	for {
		select {
		case t := <-ticker.C:
			e.tick(t)
		case <-e.ctx.Done():
			return
		}
	}
}

// tick checks all jobs and executes those matching the current time.
func (e *Engine) tick(t time.Time) {
	e.mu.RLock()
	var due []Job
	for _, jobs := range e.sources {
		for _, j := range jobs {
			if j.Schedule.Match(t) {
				due = append(due, j)
			}
		}
	}
	e.mu.RUnlock()

	if len(due) > 0 {
		slog.Debug("cron tick", "time", t.Format("15:04"), "due_jobs", len(due))
	}

	for _, job := range due {
		j := job // capture for goroutine
		go e.executeJob(e.ctx, j)
	}
}

// executeRebootJobs runs all @reboot jobs once at startup.
func (e *Engine) executeRebootJobs() {
	e.mu.RLock()
	var rebootJobs []Job
	for _, jobs := range e.sources {
		for _, j := range jobs {
			if j.Schedule.Reboot {
				rebootJobs = append(rebootJobs, j)
			}
		}
	}
	e.mu.RUnlock()

	for _, job := range rebootJobs {
		slog.Info("cron executing @reboot job", "job", job.ID, "command", job.Command)
		j := job
		go e.executeJob(e.ctx, j)
	}
}

// executeJob runs a single job and records the result in the log.
func (e *Engine) executeJob(ctx context.Context, job Job) error {
	start := time.Now()
	err := e.executor(ctx, job)
	duration := time.Since(start)

	entry := LogEntry{
		Time:     start,
		Job:      job,
		Duration: duration,
		Err:      err,
	}

	if err != nil {
		slog.Warn("cron job failed", "job", job.ID, "command", job.Command, "error", err, "duration", duration)
	} else {
		slog.Info("cron job completed", "job", job.ID, "command", job.Command, "duration", duration)
	}

	e.mu.Lock()
	e.logs = append(e.logs, entry)
	if len(e.logs) > e.maxLogs {
		e.logs = e.logs[len(e.logs)-e.maxLogs:]
	}
	e.mu.Unlock()

	return err
}
