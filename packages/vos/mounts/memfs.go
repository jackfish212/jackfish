package mounts

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackfish212/jackfish/vos/types"
)

// Compile-time interface checks.
var (
	_ types.Provider   = (*MemFS)(nil)
	_ types.Readable   = (*MemFS)(nil)
	_ types.Writable   = (*MemFS)(nil)
	_ types.Executable = (*MemFS)(nil)
	_ types.Mutable    = (*MemFS)(nil)
)

// Func is the signature for functions that can be registered as binaries.
// The stdin is provided as a string (already read from io.Reader).
// Returns the output string and an error.
type Func func(ctx context.Context, args []string, stdin string) (string, error)

// ExecFunc is the streaming variant of Func, matching the VOS Executable interface.
// Use this when the function needs streaming stdin/stdout (e.g., read, write).
type ExecFunc func(ctx context.Context, args []string, stdin io.Reader) (io.ReadCloser, error)

// FuncMeta contains metadata about a registered function.
type FuncMeta struct {
	Description string // Short description of what the function does
	Usage       string // Usage string (e.g., "command [--flag] <arg>")
}

// MemFS is an in-memory filesystem. It implements Provider + Readable + Writable + Executable.
// Useful for /tmp, /proc (runtime state), testing, or any ephemeral data.
// It also supports registering Go functions as executable binaries.
type MemFS struct {
	mu    sync.RWMutex
	files map[string]*memFile
	perm  types.Perm // default perm for newly written files
}

type memFile struct {
	content  []byte
	isDir    bool
	perm     types.Perm
	modified time.Time
	meta     map[string]string
	// function-related fields
	fn     Func     // simple: string in, string out
	execFn ExecFunc // streaming: io.Reader in, io.ReadCloser out
}

// NewMemFS creates a new in-memory filesystem with the given default
// permission for writes.
func NewMemFS(perm types.Perm) *MemFS {
	return &MemFS{
		files: make(map[string]*memFile),
		perm:  perm,
	}
}

// AddFile adds (or replaces) a file programmatically.
func (fs *MemFS) AddFile(path string, content []byte, perm types.Perm) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	fs.files[normPath(path)] = &memFile{
		content:  content,
		perm:     perm,
		modified: time.Now(),
	}
	slog.Debug("memfs: added file", "path", path, "size", len(content), "perm", perm)
}

// AddDir adds a directory marker.
func (fs *MemFS) AddDir(path string) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	fs.files[normPath(path)] = &memFile{
		isDir:    true,
		perm:     types.PermRX,
		modified: time.Now(),
	}
	slog.Debug("memfs: added directory", "path", path)
}

// AddFunc registers a function as an executable binary at the given path.
// If a function with the same path already exists, it will be overridden.
func (fs *MemFS) AddFunc(path string, fn Func, meta FuncMeta) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	fs.files[normPath(path)] = &memFile{
		perm:     types.PermRX,
		modified: time.Now(),
		meta: map[string]string{
			"kind":        "func",
			"description": meta.Description,
		},
		fn: fn,
	}
	if meta.Usage != "" {
		fs.files[normPath(path)].meta["usage"] = meta.Usage
	}
}

// AddExecFunc registers a streaming function as an executable binary at the given path.
// Use this for commands that need streaming stdin/stdout (e.g., read, write).
func (fs *MemFS) AddExecFunc(path string, fn ExecFunc, meta FuncMeta) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	fs.files[normPath(path)] = &memFile{
		perm:     types.PermRX,
		modified: time.Now(),
		meta: map[string]string{
			"kind":        "func",
			"description": meta.Description,
		},
		execFn: fn,
	}
	slog.Debug("memfs: added exec function", "path", path, "description", meta.Description, "usage", meta.Usage)
	if meta.Usage != "" {
		fs.files[normPath(path)].meta["usage"] = meta.Usage
	}
}

// RemoveFunc removes a registered function at the given path.
// Returns true if the function was found and removed, false otherwise.
func (fs *MemFS) RemoveFunc(path string) bool {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	if _, ok := fs.files[normPath(path)]; ok {
		delete(fs.files, normPath(path))
		return true
	}
	return false
}

// ---------------------------------------------------------------------------
// Provider (Stat + List)
// ---------------------------------------------------------------------------

func (fs *MemFS) Stat(_ context.Context, path string) (*types.Entry, error) {
	fs.mu.RLock()
	defer fs.mu.RUnlock()

	path = normPath(path)

	// Direct match.
	if f, ok := fs.files[path]; ok {
		return f.toEntry(path), nil
	}

	// Check for implicit directory (has children with this prefix).
	prefix := path + "/"
	if path == "" {
		prefix = ""
	}
	for k := range fs.files {
		if strings.HasPrefix(k, prefix) {
			return &types.Entry{
				Name:  baseName(path),
				Path:  path,
				IsDir: true,
				Perm:  types.PermRX,
			}, nil
		}
	}

	return nil, fmt.Errorf("%w: %s", types.ErrNotFound, path)
}

func (fs *MemFS) List(_ context.Context, path string, _ types.ListOpts) ([]types.Entry, error) {
	fs.mu.RLock()
	defer fs.mu.RUnlock()

	path = normPath(path)
	prefix := path + "/"
	if path == "" {
		prefix = ""
	}

	seen := make(map[string]bool)
	var entries []types.Entry

	for k, f := range fs.files {
		if !strings.HasPrefix(k, prefix) {
			continue
		}
		rest := k[len(prefix):]
		if rest == "" {
			continue
		}

		// First path component.
		name := rest
		isImplicitDir := false
		if idx := strings.IndexByte(rest, '/'); idx >= 0 {
			name = rest[:idx]
			isImplicitDir = true
		}

		if seen[name] {
			continue
		}
		seen[name] = true

		if isImplicitDir {
			entries = append(entries, types.Entry{
				Name:  name,
				Path:  prefix + name,
				IsDir: true,
				Perm:  types.PermRX,
			})
		} else {
			entries = append(entries, *f.toEntry(prefix + name))
		}
	}

	// If path is not root and no entries were found, return error
	if path != "" && len(entries) == 0 {
		return nil, fmt.Errorf("%w: %s", types.ErrNotFound, path)
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name < entries[j].Name
	})

	return entries, nil
}

// ---------------------------------------------------------------------------
// Readable
// ---------------------------------------------------------------------------

func (fs *MemFS) Open(_ context.Context, path string) (types.File, error) {
	fs.mu.RLock()
	defer fs.mu.RUnlock()

	p := normPath(path)
	f, ok := fs.files[p]
	if !ok {
		return nil, fmt.Errorf("%w: %s", types.ErrNotFound, path)
	}

	entry := f.toEntry(p)

	// If it's a function, return an ExecutableFile so callers can discover
	// exec capability per-file (not just per-provider).
	if f.fn != nil || f.execFn != nil {
		help := fs.formatHelp(p, f)
		base := types.NewFile(p, entry, io.NopCloser(strings.NewReader(help)))

		// Capture fn/execFn for the closure.
		fn, execFn := f.fn, f.execFn
		return types.NewExecutableFile(base, func(ctx context.Context, args []string, stdin io.Reader) (io.ReadCloser, error) {
			if execFn != nil {
				return execFn(ctx, args, stdin)
			}
			var stdinStr string
			if stdin != nil {
				data, err := io.ReadAll(stdin)
				if err == nil {
					stdinStr = string(data)
				}
			}
			output, err := fn(ctx, args, stdinStr)
			if err != nil {
				return io.NopCloser(strings.NewReader(fmt.Sprintf("error: %v\n", err))), nil
			}
			return io.NopCloser(strings.NewReader(output)), nil
		}), nil
	}

	if !f.perm.CanRead() {
		return nil, fmt.Errorf("%w: %s", types.ErrNotReadable, path)
	}

	// bytes.Reader supports Seek, so expose it via NewSeekableFile.
	br := bytes.NewReader(f.content)
	rc := io.NopCloser(br)
	return types.NewSeekableFile(p, entry, rc, br), nil
}

// ---------------------------------------------------------------------------
// Writable
// ---------------------------------------------------------------------------

func (fs *MemFS) Write(_ context.Context, path string, r io.Reader) error {
	if !fs.perm.CanWrite() {
		return fmt.Errorf("%w: %s", types.ErrNotWritable, path)
	}

	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}

	fs.mu.Lock()
	defer fs.mu.Unlock()

	// Don't overwrite if it's a function
	if existing, ok := fs.files[normPath(path)]; ok && (existing.fn != nil || existing.execFn != nil) {
		return fmt.Errorf("%w: %s (use RemoveFunc first)", types.ErrNotWritable, path)
	}

	p := normPath(path)
	if existing, ok := fs.files[p]; ok {
		existing.content = data
		existing.modified = time.Now()
	} else {
		fs.files[p] = &memFile{
			content:  data,
			perm:     fs.perm,
			modified: time.Now(),
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Executable
// ---------------------------------------------------------------------------

func (fs *MemFS) Exec(ctx context.Context, path string, args []string, stdin io.Reader) (io.ReadCloser, error) {
	fs.mu.RLock()
	defer fs.mu.RUnlock()

	f, ok := fs.files[normPath(path)]
	if !ok {
		return nil, fmt.Errorf("%w: %s", types.ErrNotExecutable, path)
	}

	// Prefer streaming ExecFunc if registered
	if f.execFn != nil {
		return f.execFn(ctx, args, stdin)
	}

	// Fallback to simple Func (buffer stdin)
	if f.fn == nil {
		return nil, fmt.Errorf("%w: %s (not executable)", types.ErrNotExecutable, path)
	}

	var stdinStr string
	if stdin != nil {
		data, err := io.ReadAll(stdin)
		if err == nil {
			stdinStr = string(data)
		}
	}

	output, err := f.fn(ctx, args, stdinStr)
	if err != nil {
		return io.NopCloser(strings.NewReader(fmt.Sprintf("error: %v\n", err))), nil
	}

	return io.NopCloser(strings.NewReader(output)), nil
}

// ---------------------------------------------------------------------------
// Mutable (Mkdir + Remove + Rename)
// ---------------------------------------------------------------------------

func (fs *MemFS) Mkdir(_ context.Context, path string, perm types.Perm) error {
	fs.mu.Lock()
	defer fs.mu.Unlock()

	p := normPath(path)
	if p == "" {
		return fmt.Errorf("%w: cannot mkdir root", types.ErrNotSupported)
	}

	if _, ok := fs.files[p]; ok {
		return fmt.Errorf("%w: %s", types.ErrAlreadyMounted, p)
	}

	fs.files[p] = &memFile{
		isDir:    true,
		perm:     perm,
		modified: time.Now(),
	}
	return nil
}

func (fs *MemFS) Remove(_ context.Context, path string) error {
	fs.mu.Lock()
	defer fs.mu.Unlock()

	p := normPath(path)
	if p == "" {
		return fmt.Errorf("%w: cannot remove root", types.ErrNotSupported)
	}

	// Check direct entry.
	_, exists := fs.files[p]

	// Check children (implicit or explicit directory contents).
	prefix := p + "/"
	hasChildren := false
	for k := range fs.files {
		if strings.HasPrefix(k, prefix) {
			hasChildren = true
			break
		}
	}

	if !exists && !hasChildren {
		return fmt.Errorf("%w: %s", types.ErrNotFound, path)
	}

	// Remove the entry itself.
	delete(fs.files, p)

	// Remove all children (recursive delete).
	for k := range fs.files {
		if strings.HasPrefix(k, prefix) {
			delete(fs.files, k)
		}
	}

	return nil
}

func (fs *MemFS) Rename(_ context.Context, oldPath, newPath string) error {
	fs.mu.Lock()
	defer fs.mu.Unlock()

	old := normPath(oldPath)
	nw := normPath(newPath)
	if old == "" || nw == "" {
		return fmt.Errorf("%w: cannot rename root", types.ErrNotSupported)
	}

	// Check the entry exists.
	f, exists := fs.files[old]
	if !exists {
		return fmt.Errorf("%w: %s", types.ErrNotFound, oldPath)
	}

	// Move the entry itself.
	delete(fs.files, old)
	fs.files[nw] = f
	f.modified = time.Now()

	// Move all children (for directories).
	oldPrefix := old + "/"
	newPrefix := nw + "/"
	for k, v := range fs.files {
		if strings.HasPrefix(k, oldPrefix) {
			rest := k[len(oldPrefix):]
			delete(fs.files, k)
			fs.files[newPrefix+rest] = v
		}
	}

	return nil
}

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

func (f *memFile) toEntry(path string) *types.Entry {
	return &types.Entry{
		Name:     baseName(path),
		Path:     path,
		IsDir:    f.isDir,
		Perm:     f.perm,
		Size:     int64(len(f.content)),
		Modified: f.modified,
		Meta:     f.meta,
	}
}

func (fs *MemFS) formatHelp(name string, f *memFile) string {
	var buf strings.Builder

	desc := f.meta["description"]
	usage := f.meta["usage"]

	fmt.Fprintf(&buf, "%s — %s\n", name, desc)

	if usage != "" {
		fmt.Fprintf(&buf, "\nUsage: %s\n", usage)
	}

	return buf.String()
}

// MountInfo implements types.MountInfoProvider.
func (fs *MemFS) MountInfo() (string, string) {
	return "memfs", "in-memory"
}

// ErrFuncFailed is returned by a registered function to indicate failure.
// The error message will be included in the output.
type ErrFuncFailed string

func (e ErrFuncFailed) Error() string {
	return string(e)
}
