// Package types defines the core interfaces and types for VOS (Virtual Operating System).
// This package is intentionally kept minimal with no external dependencies.
package types

import (
	"context"
	"io"
)

// ---------------------------------------------------------------------------
// Provider — the base interface for anything mountable
// ---------------------------------------------------------------------------

// Provider is the minimal interface that every mountable data source or tool
// provider implements. It supports navigation (Stat + List).
//
// Additional capabilities are expressed as optional interfaces that a Provider
// may also implement:
//   - Readable   — Open files for reading
//   - Writable   — Write / create files
//   - Executable  — Execute tools / commands
//   - Searchable  — Full-text or semantic search
//
// VOS detects these capabilities at runtime via type assertion, so providers
// only implement what they actually support.
type Provider interface {
	// Stat returns metadata for a single entry.
	Stat(ctx context.Context, path string) (*Entry, error)

	// List returns entries under a directory path.
	List(ctx context.Context, path string, opts ListOpts) ([]Entry, error)
}

// ---------------------------------------------------------------------------
// Optional capabilities
// ---------------------------------------------------------------------------

// Readable is implemented by providers that support reading file content.
//
//   - Regular file  → file content
//   - Executable    → help / usage text
type Readable interface {
	Open(ctx context.Context, path string) (File, error)
}

// Writable is implemented by providers that support creating or updating files.
type Writable interface {
	Write(ctx context.Context, path string, r io.Reader) error
}

// Executable is implemented by providers that can execute tools or commands.
// args are CLI-style arguments; stdin carries piped input.
type Executable interface {
	Exec(ctx context.Context, path string, args []string, stdin io.Reader) (io.ReadCloser, error)
}

// Searchable is implemented by providers that support search queries.
type Searchable interface {
	Search(ctx context.Context, query string, opts SearchOpts) ([]SearchResult, error)
}

// Mutable is implemented by providers that support namespace management
// operations (create directory, remove entry, rename/move entry).
// This is analogous to Linux VFS inode_operations (mkdir, unlink, rename).
type Mutable interface {
	// Mkdir creates a directory at the given path with the specified permissions.
	Mkdir(ctx context.Context, path string, perm Perm) error
	// Remove removes a file or directory (and all its contents if directory).
	Remove(ctx context.Context, path string) error
	// Rename moves/renames an entry from oldPath to newPath.
	Rename(ctx context.Context, oldPath, newPath string) error
}

// MountInfoProvider is implemented by providers that can describe themselves.
type MountInfoProvider interface {
	// MountInfo returns the provider's type name and extra info for the mount command.
	MountInfo() (name, extra string)
}
