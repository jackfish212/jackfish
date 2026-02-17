package mounts

import (
	"context"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/jackfish212/jackfish/vos/types"
)

// Compile-time interface checks.
var (
	_ types.Provider   = (*FuncFS)(nil)
	_ types.Readable   = (*FuncFS)(nil)
	_ types.Executable = (*FuncFS)(nil)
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

// funcEntry holds either a simple Func or a streaming ExecFunc (mutually exclusive).
type funcEntry struct {
	fn     Func     // simple: string in, string out
	execFn ExecFunc // streaming: io.Reader in, io.ReadCloser out
	meta   FuncMeta
}

// FuncFS is a Provider that allows registering Go functions as executable binaries.
// Functions are exposed as executable entries (r-x) with Meta["kind"]="func".
//
// Example:
//
//	fs := mounts.NewFuncFS()
//	fs.RegisterFunc("greet", func(ctx context.Context, args []string, stdin string) (string, error) {
//	    return "Hello, " + strings.Join(args, " ") + "!\n", nil
//	}, mounts.FuncMeta{Description: "Greet someone"})
//
//	v.Mount("/bin", fs)
//	sh.Execute(ctx, "/bin/greet World") // Output: Hello, World!
type FuncFS struct {
	mu   sync.RWMutex
	funcs map[string]*funcEntry
}

// NewFuncFS creates a new function filesystem.
func NewFuncFS() *FuncFS {
	return &FuncFS{
		funcs: make(map[string]*funcEntry),
	}
}

// RegisterFunc registers a function as an executable binary.
// If a function with the same name already exists, it will be overridden.
func (fs *FuncFS) RegisterFunc(name string, fn Func, meta FuncMeta) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	fs.funcs[name] = &funcEntry{fn: fn, meta: meta}
}

// RegisterExecFunc registers a streaming function as an executable binary.
// Use this for commands that need streaming stdin/stdout (e.g., read, write).
func (fs *FuncFS) RegisterExecFunc(name string, fn ExecFunc, meta FuncMeta) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	fs.funcs[name] = &funcEntry{execFn: fn, meta: meta}
}

// UnregisterFunc removes a registered function.
// Returns true if the function was found and removed, false otherwise.
func (fs *FuncFS) UnregisterFunc(name string) bool {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	if _, ok := fs.funcs[name]; ok {
		delete(fs.funcs, name)
		return true
	}
	return false
}

// ---------------------------------------------------------------------------
// Provider (Stat + List)
// ---------------------------------------------------------------------------

func (fs *FuncFS) Stat(_ context.Context, path string) (*types.Entry, error) {
	fs.mu.RLock()
	defer fs.mu.RUnlock()

	path = normPath(path)

	// Root of mount.
	if path == "" {
		return &types.Entry{Name: "/", Path: "", IsDir: true, Perm: types.PermRX}, nil
	}

	entry, ok := fs.funcs[path]
	if !ok {
		return nil, fmt.Errorf("%w: %s", types.ErrNotFound, path)
	}

	meta := map[string]string{
		"kind":        "func",
		"description": entry.meta.Description,
	}
	if entry.meta.Usage != "" {
		meta["usage"] = entry.meta.Usage
	}

	return &types.Entry{
		Name: path,
		Path: path,
		Perm: types.PermRX,
		Meta: meta,
	}, nil
}

func (fs *FuncFS) List(_ context.Context, path string, _ types.ListOpts) ([]types.Entry, error) {
	fs.mu.RLock()
	defer fs.mu.RUnlock()

	if normPath(path) != "" {
		return nil, fmt.Errorf("%w: %s", types.ErrNotDir, path)
	}

	var entries []types.Entry
	for name, entry := range fs.funcs {
		meta := map[string]string{
			"kind":        "func",
			"description": entry.meta.Description,
		}
		if entry.meta.Usage != "" {
			meta["usage"] = entry.meta.Usage
		}

		entries = append(entries, types.Entry{
			Name: name,
			Path: name,
			Perm: types.PermRX,
			Meta: meta,
		})
	}

	return entries, nil
}

// ---------------------------------------------------------------------------
// Readable (Open → help text)
// ---------------------------------------------------------------------------

func (fs *FuncFS) Open(_ context.Context, path string) (io.ReadCloser, error) {
	fs.mu.RLock()
	defer fs.mu.RUnlock()

	path = normPath(path)
	entry, ok := fs.funcs[path]
	if !ok {
		return nil, fmt.Errorf("%w: %s", types.ErrNotFound, path)
	}

	help := fs.formatHelp(path, entry)
	return io.NopCloser(strings.NewReader(help)), nil
}

func (fs *FuncFS) formatHelp(name string, entry *funcEntry) string {
	var buf strings.Builder

	fmt.Fprintf(&buf, "%s — %s\n", name, entry.meta.Description)

	if entry.meta.Usage != "" {
		fmt.Fprintf(&buf, "\nUsage: %s\n", entry.meta.Usage)
	}

	return buf.String()
}

// ---------------------------------------------------------------------------
// Executable (Exec → call function)
// ---------------------------------------------------------------------------

func (fs *FuncFS) Exec(ctx context.Context, path string, args []string, stdin io.Reader) (io.ReadCloser, error) {
	fs.mu.RLock()
	defer fs.mu.RUnlock()

	path = normPath(path)
	entry, ok := fs.funcs[path]
	if !ok {
		return nil, fmt.Errorf("%w: %s", types.ErrNotExecutable, path)
	}

	// Prefer streaming ExecFunc if registered
	if entry.execFn != nil {
		return entry.execFn(ctx, args, stdin)
	}

	// Fallback to simple Func (buffer stdin)
	var stdinStr string
	if stdin != nil {
		data, err := io.ReadAll(stdin)
		if err == nil {
			stdinStr = string(data)
		}
	}

	output, err := entry.fn(ctx, args, stdinStr)
	if err != nil {
		return io.NopCloser(strings.NewReader(fmt.Sprintf("error: %v\n", err))), nil
	}

	return io.NopCloser(strings.NewReader(output)), nil
}

// ---------------------------------------------------------------------------
// Errors
// ---------------------------------------------------------------------------

// ErrFuncFailed is returned by a registered function to indicate failure.
// The error message will be included in the output.
type ErrFuncFailed string

func (e ErrFuncFailed) Error() string {
	return string(e)
}

// MountInfo implements types.MountInfoProvider.
func (fs *FuncFS) MountInfo() (string, string) {
	return "funcfs", "functions"
}
