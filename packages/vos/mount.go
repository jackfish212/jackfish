// Package vos implements a Virtual Operating System that provides a unified
// filesystem interface where everything — files, tools, services — is accessed
// through mount points.
//
// The key abstraction is Provider: a minimal interface (Stat + List) that every
// data source implements. Additional capabilities (Readable, Writable,
// Executable, Searchable) are detected at runtime via type assertions, so each
// provider only implements what it actually supports — no stub methods.
package vos

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"
)

// ---------------------------------------------------------------------------
// Permissions
// ---------------------------------------------------------------------------

// Perm represents simplified Unix-style permission bits (r/w/x).
type Perm uint8

const (
	PermRead  Perm = 1 << iota // r — can read / open
	PermWrite                  // w — can write
	PermExec                   // x — can execute
)

// Common permission combinations.
const (
	PermNone Perm = 0
	PermRO        = PermRead
	PermRW        = PermRead | PermWrite
	PermRX        = PermRead | PermExec
	PermRWX       = PermRead | PermWrite | PermExec
)

func (p Perm) CanRead() bool  { return p&PermRead != 0 }
func (p Perm) CanWrite() bool { return p&PermWrite != 0 }
func (p Perm) CanExec() bool  { return p&PermExec != 0 }

func (p Perm) String() string {
	s := [3]byte{'-', '-', '-'}
	if p.CanRead() {
		s[0] = 'r'
	}
	if p.CanWrite() {
		s[1] = 'w'
	}
	if p.CanExec() {
		s[2] = 'x'
	}
	return string(s[:])
}

// ---------------------------------------------------------------------------
// Entry
// ---------------------------------------------------------------------------

// Entry represents a file, directory, or executable in the virtual filesystem.
type Entry struct {
	Name     string            // base name
	Path     string            // full path within VOS
	IsDir    bool              // true if directory
	Perm     Perm              // permission bits
	Size     int64             // size in bytes (0 for dirs / executables)
	MimeType string            // MIME type hint
	Modified time.Time         // last modification time
	Meta     map[string]string // extensible metadata (e.g. "kind"="tool"|"prompt")
}

// String returns a formatted ls-style line for this entry.
//
//	drwx       notes/
//	-r-x [tool]  create-issue
func (e Entry) String() string {
	dirFlag := "-"
	name := e.Name
	if e.IsDir {
		dirFlag = "d"
		name += "/"
	}
	kind := ""
	if k, ok := e.Meta["kind"]; ok {
		kind = fmt.Sprintf(" [%s]", k)
	}
	return fmt.Sprintf("%s%s%s  %s", dirFlag, e.Perm, kind, name)
}

// ---------------------------------------------------------------------------
// Options & Results
// ---------------------------------------------------------------------------

// ListOpts controls listing behaviour.
type ListOpts struct {
	Recursive bool
}

// SearchOpts controls search behaviour.
type SearchOpts struct {
	Scope      string // path prefix to limit search
	MaxResults int
}

// SearchResult represents a single search hit.
type SearchResult struct {
	Entry   Entry
	Snippet string  // context around the match
	Score   float64 // relevance score (higher = better)
}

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
	Open(ctx context.Context, path string) (io.ReadCloser, error)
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

// MountInfoProvider is implemented by providers that can describe themselves.
type MountInfoProvider interface {
	// MountInfo returns the provider's type name and extra info for the mount command.
	MountInfo() (name, extra string)
}

// ---------------------------------------------------------------------------
// Errors
// ---------------------------------------------------------------------------

var (
	ErrNotFound      = errors.New("vos: not found")
	ErrNotExecutable = errors.New("vos: not executable")
	ErrNotReadable   = errors.New("vos: permission denied: not readable")
	ErrNotWritable   = errors.New("vos: permission denied: not writable")
	ErrIsDir         = errors.New("vos: is a directory")
	ErrNotDir        = errors.New("vos: not a directory")
	ErrAlreadyMounted = errors.New("vos: path already mounted")
	ErrNotSupported  = errors.New("vos: operation not supported")
)
