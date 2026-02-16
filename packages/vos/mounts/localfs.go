package mounts

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/jackfish212/jackfish/vos"
)

// Compile-time interface checks.
var (
	_ vos.Provider   = (*LocalFS)(nil)
	_ vos.Readable   = (*LocalFS)(nil)
	_ vos.Writable   = (*LocalFS)(nil)
	_ vos.Searchable = (*LocalFS)(nil)
)

// LocalFS mounts a host directory into VOS as a read-only or read-write
// filesystem. It implements Provider + Readable + Writable + Searchable.
//
// Example:
//
//	mounts.NewLocalFS("D:/documents", vos.PermRO)
type LocalFS struct {
	root string
	perm vos.Perm
}

// NewLocalFS creates a local filesystem mount rooted at the given host path.
func NewLocalFS(root string, perm vos.Perm) *LocalFS {
	return &LocalFS{root: filepath.Clean(root), perm: perm}
}

// hostPath maps a VOS-internal path to the real host path.
func (fs *LocalFS) hostPath(vosPath string) string {
	if vosPath == "" {
		return fs.root
	}
	return filepath.Join(fs.root, filepath.FromSlash(vosPath))
}

// ---------------------------------------------------------------------------
// Provider (Stat + List)
// ---------------------------------------------------------------------------

func (fs *LocalFS) Stat(_ context.Context, path string) (*vos.Entry, error) {
	hp := fs.hostPath(path)
	info, err := os.Stat(hp)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("%w: %s", vos.ErrNotFound, path)
		}
		return nil, err
	}
	return fs.infoToEntry(path, info), nil
}

func (fs *LocalFS) List(_ context.Context, path string, _ vos.ListOpts) ([]vos.Entry, error) {
	hp := fs.hostPath(path)
	dirEntries, err := os.ReadDir(hp)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("%w: %s", vos.ErrNotFound, path)
		}
		return nil, err
	}

	entries := make([]vos.Entry, 0, len(dirEntries))
	for _, de := range dirEntries {
		info, infoErr := de.Info()
		if infoErr != nil {
			continue
		}
		childPath := de.Name()
		if path != "" {
			childPath = path + "/" + de.Name()
		}
		entries = append(entries, *fs.infoToEntry(childPath, info))
	}
	return entries, nil
}

// ---------------------------------------------------------------------------
// Readable
// ---------------------------------------------------------------------------

func (fs *LocalFS) Open(_ context.Context, path string) (io.ReadCloser, error) {
	if !fs.perm.CanRead() {
		return nil, fmt.Errorf("%w: %s", vos.ErrNotReadable, path)
	}
	hp := fs.hostPath(path)
	return os.Open(hp)
}

// ---------------------------------------------------------------------------
// Writable
// ---------------------------------------------------------------------------

func (fs *LocalFS) Write(_ context.Context, path string, r io.Reader) error {
	if !fs.perm.CanWrite() {
		return fmt.Errorf("%w: %s", vos.ErrNotWritable, path)
	}
	hp := fs.hostPath(path)

	// Ensure parent directory exists.
	if err := os.MkdirAll(filepath.Dir(hp), 0o755); err != nil {
		return err
	}

	f, err := os.Create(hp)
	if err != nil {
		return err
	}
	defer f.Close()

	_, err = io.Copy(f, r)
	return err
}

// ---------------------------------------------------------------------------
// Searchable
// ---------------------------------------------------------------------------

func (fs *LocalFS) Search(_ context.Context, query string, opts vos.SearchOpts) ([]vos.SearchResult, error) {
	var results []vos.SearchResult
	root := fs.hostPath("")
	lowerQuery := strings.ToLower(query)

	filepath.WalkDir(root, func(hp string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}

		if strings.Contains(strings.ToLower(d.Name()), lowerQuery) {
			relPath, _ := filepath.Rel(root, hp)
			relPath = filepath.ToSlash(relPath)
			info, infoErr := d.Info()
			if infoErr != nil {
				return nil
			}
			results = append(results, vos.SearchResult{
				Entry: *fs.infoToEntry(relPath, info),
				Score: 1.0,
			})
		}

		if opts.MaxResults > 0 && len(results) >= opts.MaxResults {
			return filepath.SkipAll
		}
		return nil
	})

	return results, nil
}

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

func (fs *LocalFS) infoToEntry(vosPath string, info os.FileInfo) *vos.Entry {
	perm := fs.perm
	if info.IsDir() && perm.CanRead() {
		perm = perm | vos.PermExec // exec on dir = can traverse
	}
	return &vos.Entry{
		Name:     info.Name(),
		Path:     vosPath,
		IsDir:    info.IsDir(),
		Perm:     perm,
		Size:     info.Size(),
		Modified: info.ModTime(),
	}
}

// MountInfo implements vos.MountInfoProvider.
func (fs *LocalFS) MountInfo() (string, string) {
	return "localfs", fs.root
}
