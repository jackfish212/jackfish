package mounts

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackfish212/jackfish/vos/types"
)

// Compile-time interface checks.
var (
	_ types.Provider = (*MemFS)(nil)
	_ types.Readable = (*MemFS)(nil)
	_ types.Writable = (*MemFS)(nil)
)

// MemFS is an in-memory filesystem. It implements Provider + Readable + Writable.
// Useful for /tmp, /proc (runtime state), testing, or any ephemeral data.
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
			entries = append(entries, *f.toEntry(prefix+name))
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

func (fs *MemFS) Open(_ context.Context, path string) (io.ReadCloser, error) {
	fs.mu.RLock()
	defer fs.mu.RUnlock()

	f, ok := fs.files[normPath(path)]
	if !ok {
		return nil, fmt.Errorf("%w: %s", types.ErrNotFound, path)
	}
	if !f.perm.CanRead() {
		return nil, fmt.Errorf("%w: %s", types.ErrNotReadable, path)
	}

	return io.NopCloser(bytes.NewReader(f.content)), nil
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

// MountInfo implements types.MountInfoProvider.
func (fs *MemFS) MountInfo() (string, string) {
	return "memfs", "in-memory"
}
