package cron

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/jackfish212/jackfish/vos/types"
)

// Compile-time interface checks.
var (
	_ types.Provider = (*CronFS)(nil)
	_ types.Readable = (*CronFS)(nil)
	_ types.Writable = (*CronFS)(nil)
	_ types.Mutable  = (*CronFS)(nil)
)

// CronFS is a VOS Provider that exposes cron jobs as a filesystem.
// The Engine is the single source of truth; CronFS is just a view on top of it.
//
// When mounted at a path (e.g., /etc/cron.d), files map to Engine sources:
//   - Write "daily-report" → engine.LoadSource("cron.d/daily-report", content)
//   - Read "daily-report" → engine.SourceContent("cron.d/daily-report")
//   - Delete "daily-report" → engine.RemoveSource("cron.d/daily-report")
//   - List "" → all sources with prefix "cron.d/"
type CronFS struct {
	engine *Engine
	prefix string // source prefix for this mount (e.g., "cron.d", "spool")
}

// NewCronFS creates a new CronFS backed by the given engine.
// prefix is the source namespace for this mount point (e.g., "cron.d" for /etc/cron.d).
func NewCronFS(engine *Engine, prefix string) *CronFS {
	return &CronFS{
		engine: engine,
		prefix: prefix,
	}
}

// sourceName converts a mount-internal path to an engine source name.
func (c *CronFS) sourceName(path string) string {
	path = normPath(path)
	if path == "" {
		return c.prefix
	}
	return c.prefix + "/" + path
}

// ---------------------------------------------------------------------------
// Provider (Stat + List)
// ---------------------------------------------------------------------------

func (c *CronFS) Stat(_ context.Context, path string) (*types.Entry, error) {
	path = normPath(path)

	// Root = directory
	if path == "" {
		return &types.Entry{
			Name:  baseName(c.prefix),
			Path:  "",
			IsDir: true,
			Perm:  types.PermRW,
		}, nil
	}

	// Check if this path has jobs registered in the engine
	source := c.sourceName(path)
	jobs := c.engine.JobsBySource(source)
	if len(jobs) > 0 {
		return &types.Entry{
			Name:     baseName(path),
			Path:     path,
			IsDir:    false,
			Perm:     types.PermRW,
			Modified: time.Now(),
		}, nil
	}

	// Check if it's an implicit directory (has children with this prefix)
	childPrefix := source + "/"
	for _, src := range c.engine.Sources() {
		if strings.HasPrefix(src, childPrefix) {
			return &types.Entry{
				Name:  baseName(path),
				Path:  path,
				IsDir: true,
				Perm:  types.PermRW,
			}, nil
		}
	}

	return nil, fmt.Errorf("%w: %s", types.ErrNotFound, path)
}

func (c *CronFS) List(_ context.Context, path string, _ types.ListOpts) ([]types.Entry, error) {
	path = normPath(path)

	prefix := c.prefix + "/"
	if path != "" {
		prefix = c.sourceName(path) + "/"
	}

	seen := make(map[string]bool)
	var entries []types.Entry

	for _, src := range c.engine.Sources() {
		if !strings.HasPrefix(src, prefix) {
			continue
		}
		rest := src[len(prefix):]
		if rest == "" {
			continue
		}

		// First path component only (direct children)
		name := rest
		isDir := false
		if idx := strings.IndexByte(rest, '/'); idx >= 0 {
			name = rest[:idx]
			isDir = true
		}

		if seen[name] {
			continue
		}
		seen[name] = true

		entries = append(entries, types.Entry{
			Name:  name,
			Path:  path + "/" + name,
			IsDir: isDir,
			Perm:  types.PermRW,
		})
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name < entries[j].Name
	})

	return entries, nil
}

// ---------------------------------------------------------------------------
// Readable
// ---------------------------------------------------------------------------

func (c *CronFS) Open(_ context.Context, path string) (types.File, error) {
	path = normPath(path)
	if path == "" {
		return nil, fmt.Errorf("%w: cannot open directory", types.ErrIsDir)
	}

	source := c.sourceName(path)
	content := c.engine.SourceContent(source)
	if content == "" {
		return nil, fmt.Errorf("%w: %s", types.ErrNotFound, path)
	}

	entry := &types.Entry{
		Name: baseName(path),
		Path: path,
		Perm: types.PermRW,
		Size: int64(len(content)),
	}
	return types.NewFile(path, entry, io.NopCloser(strings.NewReader(content))), nil
}

// ---------------------------------------------------------------------------
// Writable
// ---------------------------------------------------------------------------

func (c *CronFS) Write(_ context.Context, path string, r io.Reader) error {
	path = normPath(path)
	if path == "" {
		return fmt.Errorf("%w: cannot write to directory", types.ErrNotWritable)
	}

	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}

	source := c.sourceName(path)
	content := strings.TrimSpace(string(data))

	if content == "" {
		c.engine.RemoveSource(source)
		slog.Info("cron file cleared", "source", source)
		return nil
	}

	if err := c.engine.LoadSource(source, content); err != nil {
		return fmt.Errorf("parse crontab %s: %w", source, err)
	}

	slog.Info("cron file written", "source", source)
	return nil
}

// ---------------------------------------------------------------------------
// Mutable (Remove + Mkdir + Rename)
// ---------------------------------------------------------------------------

func (c *CronFS) Remove(_ context.Context, path string) error {
	path = normPath(path)
	if path == "" {
		return fmt.Errorf("%w: cannot remove root", types.ErrNotSupported)
	}

	source := c.sourceName(path)

	// Check if source exists
	if jobs := c.engine.JobsBySource(source); len(jobs) == 0 {
		return fmt.Errorf("%w: %s", types.ErrNotFound, path)
	}

	c.engine.RemoveSource(source)
	slog.Info("cron file removed", "source", source)
	return nil
}

func (c *CronFS) Mkdir(_ context.Context, _ string, _ types.Perm) error {
	return nil
}

func (c *CronFS) Rename(_ context.Context, oldPath, newPath string) error {
	oldPath = normPath(oldPath)
	newPath = normPath(newPath)

	oldSource := c.sourceName(oldPath)
	newSource := c.sourceName(newPath)

	content := c.engine.SourceContent(oldSource)
	if content == "" {
		return fmt.Errorf("%w: %s", types.ErrNotFound, oldPath)
	}

	c.engine.RemoveSource(oldSource)
	return c.engine.LoadSource(newSource, content)
}

// ---------------------------------------------------------------------------
// MountInfo
// ---------------------------------------------------------------------------

func (c *CronFS) MountInfo() (string, string) {
	return "cronfs", c.prefix
}

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

func normPath(p string) string {
	p = strings.TrimPrefix(p, "/")
	p = strings.TrimSuffix(p, "/")
	return p
}

func baseName(p string) string {
	if p == "" || p == "/" {
		return "/"
	}
	idx := strings.LastIndexByte(p, '/')
	if idx < 0 {
		return p
	}
	return p[idx+1:]
}

// ---------------------------------------------------------------------------
// CronLogProvider - read-only provider for /var/log/cron
// ---------------------------------------------------------------------------

// CronLogProvider is a read-only VOS Provider that exposes cron execution logs.
type CronLogProvider struct {
	engine *Engine
}

// NewCronLogProvider creates a provider for the cron log file.
func NewCronLogProvider(engine *Engine) *CronLogProvider {
	return &CronLogProvider{engine: engine}
}

func (p *CronLogProvider) Stat(_ context.Context, path string) (*types.Entry, error) {
	path = normPath(path)
	if path != "" {
		return nil, fmt.Errorf("%w: %s", types.ErrNotFound, path)
	}
	return &types.Entry{
		Name:     "cron",
		Path:     "",
		IsDir:    false,
		Perm:     types.PermRO,
		Modified: time.Now(),
	}, nil
}

func (p *CronLogProvider) List(_ context.Context, _ string, _ types.ListOpts) ([]types.Entry, error) {
	return nil, nil
}

func (p *CronLogProvider) Open(_ context.Context, path string) (types.File, error) {
	path = normPath(path)
	if path != "" {
		return nil, fmt.Errorf("%w: %s", types.ErrNotFound, path)
	}

	logs := p.engine.RecentLogs(100)
	var buf bytes.Buffer
	for _, entry := range logs {
		buf.WriteString(entry.String())
		buf.WriteByte('\n')
	}

	content := buf.String()
	entry := &types.Entry{
		Name: "cron",
		Perm: types.PermRO,
		Size: int64(len(content)),
	}
	return types.NewFile("", entry, io.NopCloser(strings.NewReader(content))), nil
}

func (p *CronLogProvider) MountInfo() (string, string) {
	return "cronlog", "cron execution log"
}
