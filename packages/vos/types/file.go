package types

import (
	"context"
	"io"
)

// ---------------------------------------------------------------------------
// File — an open file instance (analogous to Linux's struct file)
// ---------------------------------------------------------------------------

// File represents an open file instance. It always supports Read and Close.
// Additional capabilities (Seek, Write) can be discovered via type assertion
// on io.Seeker or io.Writer, matching VOS's capability-detection pattern.
//
// This separates "file identity" (Entry/inode) from "open state" (File),
// following the Linux VFS design where multiple struct file objects can
// reference the same inode, each with independent read/write positions.
type File interface {
	io.ReadCloser
	// Stat returns the metadata of the open file (analogous to fstat(2)).
	Stat() (*Entry, error)
	// Name returns the file's path.
	Name() string
}

// simpleFile wraps an io.ReadCloser into a File with basic metadata.
type simpleFile struct {
	io.ReadCloser
	name  string
	entry *Entry
}

// NewFile creates a File from an io.ReadCloser and its metadata.
// If the underlying ReadCloser also implements io.Seeker or io.Writer,
// those capabilities are preserved and discoverable via type assertion.
func NewFile(name string, entry *Entry, rc io.ReadCloser) File {
	return &simpleFile{ReadCloser: rc, name: name, entry: entry}
}

func (f *simpleFile) Stat() (*Entry, error) { return f.entry, nil }
func (f *simpleFile) Name() string          { return f.name }

// seekableFile wraps an io.ReadCloser + io.Seeker into a File that
// also satisfies io.Seeker, so callers can discover seek capability.
type seekableFile struct {
	io.ReadCloser
	seeker io.Seeker
	name   string
	entry  *Entry
}

// NewSeekableFile creates a File that supports Seek.
// The rs parameter must implement both io.ReadCloser and io.Seeker
// (e.g. *os.File, *bytes.Reader wrapped appropriately).
func NewSeekableFile(name string, entry *Entry, rc io.ReadCloser, seeker io.Seeker) File {
	return &seekableFile{ReadCloser: rc, seeker: seeker, name: name, entry: entry}
}

func (f *seekableFile) Stat() (*Entry, error)                        { return f.entry, nil }
func (f *seekableFile) Name() string                                 { return f.name }
func (f *seekableFile) Seek(offset int64, whence int) (int64, error) { return f.seeker.Seek(offset, whence) }

// ExecutableFile is an optional interface that a File may implement to indicate
// it can be executed. This enables per-file operation dispatch: different files
// from the same provider can have different capabilities, analogous to Linux's
// per-inode file_operations.
//
// Usage:
//
//	f, _ := v.Open(ctx, "/bin/ls")
//	if xf, ok := f.(types.ExecutableFile); ok {
//	    result, _ := xf.Exec(ctx, args, stdin)
//	}
type ExecutableFile interface {
	File
	Exec(ctx context.Context, args []string, stdin io.Reader) (io.ReadCloser, error)
}

// executableFile wraps a File and adds Exec capability.
type executableFile struct {
	File
	execFn func(ctx context.Context, args []string, stdin io.Reader) (io.ReadCloser, error)
}

// NewExecutableFile creates a File that also supports Exec.
func NewExecutableFile(f File, exec func(ctx context.Context, args []string, stdin io.Reader) (io.ReadCloser, error)) ExecutableFile {
	return &executableFile{File: f, execFn: exec}
}

func (f *executableFile) Exec(ctx context.Context, args []string, stdin io.Reader) (io.ReadCloser, error) {
	return f.execFn(ctx, args, stdin)
}
