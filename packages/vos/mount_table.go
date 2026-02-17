package vos

import (
	"fmt"
	"path"
	"sort"
	"strings"
	"sync"
)

// mountRecord binds a path to a Provider implementation.
type mountRecord struct {
	path     string
	provider Provider
}

// MountInfo holds detailed information about a mount point.
type MountInfo struct {
	Path        string    // VOS mount path
	Provider    Provider  // the provider instance
	Permissions string    // permission string (e.g., "rw", "ro", "rwx")
}

// MountTable manages all mount points and resolves arbitrary paths to the
// correct Provider plus the remaining inner path.
//
// Path resolution results are cached in a resolve cache to avoid repeated
// linear scans of mount records. The cache is invalidated on mount/unmount.
type MountTable struct {
	mu      sync.RWMutex
	records []mountRecord
	rcache  resolveCache
}

// resolveCache caches path → (provider, innerPath) resolution results.
// Unlike Linux's dentry cache (which maps directory names to inodes),
// this caches mount-resolution results: which provider handles a path
// and what the relative path within that provider is.
type resolveCache struct {
	mu    sync.RWMutex
	items map[string]resolveEntry
}

type resolveEntry struct {
	provider Provider
	inner    string
}

func (c *resolveCache) get(path string) (Provider, string, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.items == nil {
		return nil, "", false
	}
	e, ok := c.items[path]
	if !ok {
		return nil, "", false
	}
	return e.provider, e.inner, true
}

func (c *resolveCache) put(path string, p Provider, inner string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.items == nil {
		c.items = make(map[string]resolveEntry)
	}
	c.items[path] = resolveEntry{provider: p, inner: inner}
}

func (c *resolveCache) invalidate() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.items = nil
}

// NewMountTable creates an empty mount table.
func NewMountTable() *MountTable {
	return &MountTable{}
}

// Mount registers a Provider at the given path.
func (t *MountTable) Mount(mountPath string, p Provider) error {
	mountPath = CleanPath(mountPath)

	t.mu.Lock()
	defer t.mu.Unlock()

	// Check if the path itself is already mounted.
	for _, r := range t.records {
		if r.path == mountPath {
			return fmt.Errorf("%w: %s", ErrAlreadyMounted, mountPath)
		}
	}

	// Check if the new mount path is an ancestor of any existing mount.
	// For example, if /foo/bar is mounted, cannot mount at /foo (would覆盖已挂载的子路径).
	// This is similar to Linux where you cannot mount over an existing mount point.
	for _, r := range t.records {
		if strings.HasPrefix(r.path, mountPath+"/") {
			return fmt.Errorf("%w: %s is ancestor of existing mount %s", ErrMountUnderMount, mountPath, r.path)
		}
	}

	t.records = append(t.records, mountRecord{path: mountPath, provider: p})

	// Sort by path length descending so longest-prefix match wins.
	sort.Slice(t.records, func(i, j int) bool {
		return len(t.records[i].path) > len(t.records[j].path)
	})

	// Invalidate resolve cache — mount layout changed.
	t.rcache.invalidate()

	return nil
}

// Unmount removes the mount at the given path.
func (t *MountTable) Unmount(mountPath string) error {
	mountPath = CleanPath(mountPath)

	t.mu.Lock()
	defer t.mu.Unlock()

	for i, r := range t.records {
		if r.path == mountPath {
			t.records = append(t.records[:i], t.records[i+1:]...)
			// Invalidate resolve cache — mount layout changed.
			t.rcache.invalidate()
			return nil
		}
	}
	return fmt.Errorf("%w: mount %s", ErrNotFound, mountPath)
}

// Resolve finds the provider and inner path for a given full path.
//
// Example:
//
//	table has "/tools/github" → mcpToolProvider
//	Resolve("/tools/github/create-issue")
//	  → provider=mcpToolProvider, innerPath="create-issue", nil
func (t *MountTable) Resolve(fullPath string) (Provider, string, error) {
	fullPath = CleanPath(fullPath)

	// Fast path: check resolve cache first.
	if p, inner, ok := t.rcache.get(fullPath); ok {
		return p, inner, nil
	}

	t.mu.RLock()
	defer t.mu.RUnlock()

	for _, r := range t.records {
		if fullPath == r.path {
			t.rcache.put(fullPath, r.provider, "")
			return r.provider, "", nil
		}
		// Special case: root "/" matches everything
		if r.path == "/" {
			inner := fullPath[1:] // Remove leading "/"
			t.rcache.put(fullPath, r.provider, inner)
			return r.provider, inner, nil
		}
		if strings.HasPrefix(fullPath, r.path+"/") {
			inner := fullPath[len(r.path)+1:]
			t.rcache.put(fullPath, r.provider, inner)
			return r.provider, inner, nil
		}
	}
	return nil, "", fmt.Errorf("%w: no mount for %s", ErrNotFound, fullPath)
}

// ChildMounts returns virtual directory entries for mount points directly
// under dirPath. This enables navigating paths like "/tools" even when no
// mount is registered at "/tools" itself — as long as there are mounts
// under "/tools/…".
//
// Example:
//
//	mounts: /tools/github, /tools/email, /mnt/notes
//	ChildMounts("/")      → [mnt, tools]
//	ChildMounts("/tools") → [email, github]
func (t *MountTable) ChildMounts(dirPath string) []Entry {
	dirPath = CleanPath(dirPath)

	// Normalise so we can use HasPrefix uniformly.
	prefix := dirPath + "/"
	if dirPath == "/" {
		prefix = "/"
	}

	t.mu.RLock()
	defer t.mu.RUnlock()

	seen := make(map[string]bool)
	var entries []Entry

	for _, r := range t.records {
		var rest string
		if dirPath == "/" {
			rest = strings.TrimPrefix(r.path, "/")
		} else if strings.HasPrefix(r.path, prefix) {
			rest = r.path[len(prefix):]
		} else {
			continue
		}

		if rest == "" {
			continue
		}

		// Take the first path component.
		name := rest
		if idx := strings.IndexByte(rest, '/'); idx >= 0 {
			name = rest[:idx]
		}

		if seen[name] {
			continue
		}
		seen[name] = true

		entryPath := path.Join(dirPath, name)
		entries = append(entries, Entry{
			Name:  name,
			Path:  entryPath,
			IsDir: true,
			Perm:  PermRX,
		})
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name < entries[j].Name
	})

	return entries
}

// All returns every registered mount path (sorted by path length descending).
func (t *MountTable) All() []string {
	t.mu.RLock()
	defer t.mu.RUnlock()

	paths := make([]string, len(t.records))
	for i, r := range t.records {
		paths[i] = r.path
	}
	return paths
}

// AllInfo returns detailed information about all mount points.
func (t *MountTable) AllInfo() []MountInfo {
	t.mu.RLock()
	defer t.mu.RUnlock()

	infos := make([]MountInfo, len(t.records))
	for i, r := range t.records {
		infos[i] = MountInfo{
			Path:     r.path,
			Provider: r.provider,
		}
		// Determine permissions
		switch {
		case implementsWritable(r.provider) && implementsExecutable(r.provider):
			infos[i].Permissions = "rwx"
		case implementsReadable(r.provider) && implementsWritable(r.provider):
			infos[i].Permissions = "rw-"
		case implementsReadable(r.provider) && implementsExecutable(r.provider):
			infos[i].Permissions = "r-x"
		case implementsReadable(r.provider):
			infos[i].Permissions = "r--"
		default:
			infos[i].Permissions = "---"
		}
	}
	return infos
}

func implementsReadable(p Provider) bool {
	_, ok := p.(Readable)
	return ok
}

func implementsWritable(p Provider) bool {
	_, ok := p.(Writable)
	return ok
}

func implementsExecutable(p Provider) bool {
	_, ok := p.(Executable)
	return ok
}

func implementsMutable(p Provider) bool {
	_, ok := p.(Mutable)
	return ok
}
