package vos

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
)

// VirtualOS is the top-level orchestrator. It owns the mount table and
// provides unified operations that transparently handle virtual directories,
// mount merging, permission checking, and capability detection.
type VirtualOS struct {
	mounts *MountTable
}

// New creates a new VirtualOS instance.
// Built-in commands are automatically registered at /bin if the builtins package
// has been imported (which triggers its init() to register the callback).
// Builtin filesystem (like /run) is also auto-registered if a registrar has been set.
func New() *VirtualOS {
	v := &VirtualOS{
		mounts: NewMountTable(),
	}
	// Auto-register builtins - safe even if already mounted
	_, _ = v.AutoRegisterBuiltins("/bin")
	// Auto-register builtin filesystem (/run)
	_, _ = v.AutoRegisterBuiltinFS()
	return v
}

// Mount registers a Provider at the given path.
func (v *VirtualOS) Mount(path string, p Provider) error {
	return v.mounts.Mount(path, p)
}

// Unmount removes the mount at the given path.
func (v *VirtualOS) Unmount(path string) error {
	return v.mounts.Unmount(path)
}

// MountTable returns the underlying mount table for inspection.
func (v *VirtualOS) MountTable() *MountTable {
	return v.mounts
}

// ---------------------------------------------------------------------------
// Unified operations
// ---------------------------------------------------------------------------

// Stat returns entry metadata. It first tries the mount at `path`, then
// checks whether `path` is a virtual directory (i.e. child mounts exist).
func (v *VirtualOS) Stat(ctx context.Context, path string) (*Entry, error) {
	path = CleanPath(path)

	// 1. Try resolving to a provider.
	if p, inner, err := v.mounts.Resolve(path); err == nil {
		if entry, statErr := p.Stat(ctx, inner); statErr == nil {
			entry.Path = path
			return entry, nil
		}
	}

	// 2. Check for virtual directory (has child mounts).
	if children := v.mounts.ChildMounts(path); len(children) > 0 {
		return &Entry{
			Name:  baseName(path),
			Path:  path,
			IsDir: true,
			Perm:  PermRX,
		}, nil
	}

	return nil, fmt.Errorf("%w: %s", ErrNotFound, path)
}

// List returns entries at a path, merging the provider's own entries with
// virtual directory entries generated from child mount points.
func (v *VirtualOS) List(ctx context.Context, path string, opts ListOpts) ([]Entry, error) {
	path = CleanPath(path)

	var entries []Entry
	seen := make(map[string]bool)
	resolved := false

	// 1. If the path resolves to a provider, get its entries.
	if p, inner, err := v.mounts.Resolve(path); err == nil {
		resolved = true
		if provEntries, listErr := p.List(ctx, inner, opts); listErr == nil {
			for _, e := range provEntries {
				// Rewrite relative paths to absolute VOS paths.
				if !strings.HasPrefix(e.Path, "/") {
					e.Path = CleanPath(path + "/" + e.Name)
				}
				entries = append(entries, e)
				seen[e.Name] = true
			}
		}
	}

	// 2. Merge virtual directories from child mounts.
	for _, child := range v.mounts.ChildMounts(path) {
		if !seen[child.Name] {
			entries = append(entries, child)
			seen[child.Name] = true
		}
	}

	// Only return error if path couldn't be resolved at all (no provider, no child mounts).
	// An empty directory should return an empty list, not an error.
	if !resolved && len(entries) == 0 {
		return nil, fmt.Errorf("%w: %s", ErrNotFound, path)
	}

	return entries, nil
}

// Open reads content from a path. The resolved provider must implement
// the Readable interface.
func (v *VirtualOS) Open(ctx context.Context, path string) (io.ReadCloser, error) {
	path = CleanPath(path)

	p, inner, err := v.mounts.Resolve(path)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrNotFound, path)
	}

	r, ok := p.(Readable)
	if !ok {
		return nil, fmt.Errorf("%w: %s (provider is not readable)", ErrNotReadable, path)
	}

	// Permission check.
	if entry, statErr := p.Stat(ctx, inner); statErr == nil {
		if !entry.Perm.CanRead() {
			return nil, fmt.Errorf("%w: %s", ErrNotReadable, path)
		}
	}

	return r.Open(ctx, inner)
}

// Write writes content to a path. The resolved provider must implement
// the Writable interface.
func (v *VirtualOS) Write(ctx context.Context, path string, reader io.Reader) error {
	path = CleanPath(path)

	p, inner, err := v.mounts.Resolve(path)
	if err != nil {
		return fmt.Errorf("%w: %s", ErrNotFound, path)
	}

	w, ok := p.(Writable)
	if !ok {
		return fmt.Errorf("%w: %s (provider is not writable)", ErrNotWritable, path)
	}

	// Permission check — for existing entries only.
	if entry, statErr := p.Stat(ctx, inner); statErr == nil {
		if !entry.Perm.CanWrite() {
			return fmt.Errorf("%w: %s", ErrNotWritable, path)
		}
	}

	return w.Write(ctx, inner, reader)
}

// Exec executes an entry at the given path. The resolved provider must
// implement the Executable interface.
func (v *VirtualOS) Exec(ctx context.Context, path string, args []string, stdin io.Reader) (io.ReadCloser, error) {
	path = CleanPath(path)

	p, inner, err := v.mounts.Resolve(path)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrNotFound, path)
	}

	x, ok := p.(Executable)
	if !ok {
		return nil, fmt.Errorf("%w: %s (provider is not executable)", ErrNotExecutable, path)
	}

	// Permission check.
	entry, statErr := p.Stat(ctx, inner)
	if statErr != nil {
		return nil, statErr
	}
	if !entry.Perm.CanExec() {
		return nil, fmt.Errorf("%w: %s (%s)", ErrNotExecutable, path, entry.Perm)
	}

	return x.Exec(ctx, inner, args, stdin)
}

// Search performs a cross-mount search. It queries every provider that
// implements Searchable, concurrently, and merges results by score.
func (v *VirtualOS) Search(ctx context.Context, query string, opts SearchOpts) ([]SearchResult, error) {
	mountPaths := v.mounts.All()

	type result struct {
		results []SearchResult
		err     error
	}

	ch := make(chan result, len(mountPaths))

	for _, mp := range mountPaths {
		go func(mountPath string) {
			// Scope filtering: skip mounts outside the requested scope.
			if opts.Scope != "" && !strings.HasPrefix(mountPath, CleanPath(opts.Scope)) {
				ch <- result{}
				return
			}

			p, _, resolveErr := v.mounts.Resolve(mountPath)
			if resolveErr != nil {
				ch <- result{err: resolveErr}
				return
			}

			s, ok := p.(Searchable)
			if !ok {
				ch <- result{} // provider doesn't support search — skip
				return
			}

			rs, searchErr := s.Search(ctx, query, opts)
			// Rewrite paths to absolute VOS paths.
			for i := range rs {
				if !strings.HasPrefix(rs[i].Entry.Path, "/") {
					if rs[i].Entry.Path == "" {
						rs[i].Entry.Path = mountPath
					} else {
						rs[i].Entry.Path = mountPath + "/" + rs[i].Entry.Path
					}
				}
			}
			ch <- result{results: rs, err: searchErr}
		}(mp)
	}

	var all []SearchResult
	var errs []error
	for range mountPaths {
		r := <-ch
		if r.err != nil {
			errs = append(errs, r.err)
			continue
		}
		all = append(all, r.results...)
	}

	// Sort by score descending.
	sort.Slice(all, func(i, j int) bool {
		return all[i].Score > all[j].Score
	})

	if opts.MaxResults > 0 && len(all) > opts.MaxResults {
		all = all[:opts.MaxResults]
	}

	return all, errors.Join(errs...)
}

// Shell creates a new Shell bound to this VOS, starting at "/".
// The user parameter is used to set USER and HOME environment variables.
func (v *VirtualOS) Shell(user string) *Shell {
	return NewShell(v, user)
}

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

func baseName(p string) string {
	p = CleanPath(p)
	if p == "/" {
		return "/"
	}
	idx := strings.LastIndexByte(p, '/')
	if idx < 0 {
		return p
	}
	return p[idx+1:]
}
