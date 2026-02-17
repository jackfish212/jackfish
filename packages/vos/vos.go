package vos

import (
	"context"
	"errors"
	"fmt"
	"io"
	stdpath "path"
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
func New() *VirtualOS {
	v := &VirtualOS{
		mounts: NewMountTable(),
	}

	return v
}

// Mount registers a Provider at the given path.
//
// Validation rules:
// 1. Root "/" is always valid for mounting
// 2. If the path is already a mount point (provider root), cannot mount
// 3. If parent directory is a mounted provider, the path must exist as a directory within it
func (v *VirtualOS) Mount(path string, p Provider) error {
	path = CleanPath(path)

	// Rule 1: Root "/" is always valid for mounting.
	if path == "/" {
		return v.mounts.Mount(path, p)
	}

	// Rule 2: Check if path is already a mount point (provider root).
	// If it resolves exactly to a provider with empty inner path, it's a mount point.
	if _, inner, err := v.mounts.Resolve(path); err == nil && inner == "" {
		return fmt.Errorf("%w: %s is already a mount point", ErrAlreadyMounted, path)
	}

	// Rule 3: Check parent directory.
	// Parent must be either:
	// - A mounted provider (check if path exists as directory within it)
	// - A virtual directory (has child mounts)
	// - Root "/" with no mounts (allow any path)
	parent := stdpath.Dir(path)
	parent = CleanPath(parent)

	// Try to resolve parent to a provider.
	pp, parentInner, parentErr := v.mounts.Resolve(parent)
	if parentErr != nil {
		// Parent doesn't resolve to a provider.
		// Check if it's a virtual directory (has child mounts).
		if children := v.mounts.ChildMounts(parent); len(children) == 0 {
			// No mounted provider and no child mounts - check if this is root with no mounts.
			// If parent is "/" and has no mounts, allow any path (backward compatibility).
			if parent == "/" && len(v.mounts.All()) == 0 {
				return v.mounts.Mount(path, p)
			}
			return fmt.Errorf("%w: %s", ErrParentNotExist, parent)
		}
		// Parent is a virtual directory - path must not be a mount point (already checked above)
		return v.mounts.Mount(path, p)
	}

	// Parent resolved to a provider - check if path exists as a directory within it.
	// Get the inner path relative to parent provider.
	// If path = "/a/b" and parent = "/a", then innerPath within parent provider is "b".
	innerPath := path
	if len(parent) > 1 {
		innerPath = path[len(parent)+1:]
	}

	// Special case: if parent is exact mount point (parentInner == ""), check the path.
	// If parentInner is not empty, parent is a sub-path of a mount, allow without check.
	if parentInner == "" {
		// Try to stat the path within the parent provider.
		// The parent provider must implement Stat to verify directory existence.
		if stater, ok := pp.(interface {
			Stat(context.Context, string) (*Entry, error)
		}); ok {
			entry, statErr := stater.Stat(context.Background(), innerPath)
			if statErr != nil {
				return fmt.Errorf("%w: %s is not a directory in parent provider", ErrParentNotExist, path)
			}
			if !entry.IsDir {
				return fmt.Errorf("%w: %s is not a directory", ErrParentNotExist, path)
			}
		}
	}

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

// OpenFile opens a file with the given flags (analogous to open(2) with O_RDONLY,
// O_WRONLY, O_CREATE, etc.). This is the unified entry point for file access.
//
// Examples:
//
//	f, _ := v.OpenFile(ctx, "/tmp/data.txt", vos.O_RDONLY)          // read-only
//	f, _ := v.OpenFile(ctx, "/tmp/new.txt", vos.O_WRONLY|vos.O_CREATE) // create+write
//	f, _ := v.OpenFile(ctx, "/tmp/log.txt", vos.O_WRONLY|vos.O_APPEND) // append
func (v *VirtualOS) OpenFile(ctx context.Context, path string, flag OpenFlag) (File, error) {
	path = CleanPath(path)

	p, inner, err := v.mounts.Resolve(path)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrNotFound, path)
	}

	// For read-only access, delegate to Readable.Open.
	if flag.IsReadable() && !flag.IsWritable() {
		r, ok := p.(Readable)
		if !ok {
			return nil, fmt.Errorf("%w: %s (provider is not readable)", ErrNotReadable, path)
		}
		if entry, statErr := p.Stat(ctx, inner); statErr == nil {
			if !entry.Perm.CanRead() {
				return nil, fmt.Errorf("%w: %s", ErrNotReadable, path)
			}
		}
		return r.Open(ctx, inner)
	}

	// For write access, check Writable capability.
	if flag.IsWritable() {
		w, ok := p.(Writable)
		if !ok {
			return nil, fmt.Errorf("%w: %s (provider is not writable)", ErrNotWritable, path)
		}

		// Permission check for existing files.
		if entry, statErr := p.Stat(ctx, inner); statErr == nil {
			if !entry.Perm.CanWrite() {
				return nil, fmt.Errorf("%w: %s", ErrNotWritable, path)
			}
		} else if !flag.Has(O_CREATE) {
			return nil, fmt.Errorf("%w: %s", ErrNotFound, path)
		}

		// Return a writable File backed by the provider's Write method.
		return newWritableFile(path, inner, w, flag), nil
	}

	return nil, fmt.Errorf("%w: invalid open flags for %s", ErrNotSupported, path)
}

// Open opens a file and returns a File object (analogous to open(2) + struct file).
// The resolved provider must implement the Readable interface.
// The returned File always supports Read+Close; callers can check for io.Seeker
// via type assertion for seek support.
func (v *VirtualOS) Open(ctx context.Context, path string) (File, error) {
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

// Mkdir creates a directory at the given path. The resolved provider must
// implement the Mutable interface.
func (v *VirtualOS) Mkdir(ctx context.Context, path string, perm Perm) error {
	path = CleanPath(path)

	p, inner, err := v.mounts.Resolve(path)
	if err != nil {
		return fmt.Errorf("%w: %s", ErrNotFound, path)
	}

	m, ok := p.(Mutable)
	if !ok {
		return fmt.Errorf("%w: %s (provider is not mutable)", ErrNotSupported, path)
	}

	return m.Mkdir(ctx, inner, perm)
}

// Remove removes a file or directory at the given path. The resolved provider
// must implement the Mutable interface.
func (v *VirtualOS) Remove(ctx context.Context, path string) error {
	path = CleanPath(path)

	p, inner, err := v.mounts.Resolve(path)
	if err != nil {
		return fmt.Errorf("%w: %s", ErrNotFound, path)
	}

	m, ok := p.(Mutable)
	if !ok {
		return fmt.Errorf("%w: %s (provider is not mutable)", ErrNotSupported, path)
	}

	// Permission check.
	if entry, statErr := p.Stat(ctx, inner); statErr == nil {
		if !entry.Perm.CanWrite() {
			return fmt.Errorf("%w: %s", ErrNotWritable, path)
		}
	}

	return m.Remove(ctx, inner)
}

// Rename moves/renames an entry. Both oldPath and newPath must resolve to the
// same provider (cross-mount rename is not supported). The provider must
// implement the Mutable interface.
func (v *VirtualOS) Rename(ctx context.Context, oldPath, newPath string) error {
	oldPath = CleanPath(oldPath)
	newPath = CleanPath(newPath)

	pOld, innerOld, err := v.mounts.Resolve(oldPath)
	if err != nil {
		return fmt.Errorf("%w: %s", ErrNotFound, oldPath)
	}

	pNew, innerNew, err := v.mounts.Resolve(newPath)
	if err != nil {
		return fmt.Errorf("%w: %s", ErrNotFound, newPath)
	}

	// Cross-mount rename is not supported (same as Linux).
	if pOld != pNew {
		return fmt.Errorf("%w: cross-mount rename not supported (%s → %s)", ErrNotSupported, oldPath, newPath)
	}

	m, ok := pOld.(Mutable)
	if !ok {
		return fmt.Errorf("%w: %s (provider is not mutable)", ErrNotSupported, oldPath)
	}

	return m.Rename(ctx, innerOld, innerNew)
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

