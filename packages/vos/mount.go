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
	"github.com/jackfish212/jackfish/vos/types"
)

// Re-export types from the types subpackage for convenience.
type (
	Perm          = types.Perm
	Entry         = types.Entry
	ListOpts      = types.ListOpts
	SearchOpts    = types.SearchOpts
	SearchResult  = types.SearchResult
	Provider      = types.Provider
	Readable      = types.Readable
	Writable      = types.Writable
	Executable    = types.Executable
	Searchable    = types.Searchable
	MountInfoProvider = types.MountInfoProvider
)

// Re-export permission constants from the types subpackage for convenience.
const (
	PermNone  = types.PermNone
	PermRead  = types.PermRead
	PermWrite = types.PermWrite
	PermExec  = types.PermExec
	PermRO    = types.PermRO
	PermRW    = types.PermRW
	PermRX    = types.PermRX
	PermRWX   = types.PermRWX
)

// Re-export error variables from the types subpackage for convenience.
var (
	ErrNotFound       = types.ErrNotFound
	ErrNotExecutable  = types.ErrNotExecutable
	ErrNotReadable    = types.ErrNotReadable
	ErrNotWritable    = types.ErrNotWritable
	ErrIsDir          = types.ErrIsDir
	ErrNotDir         = types.ErrNotDir
	ErrAlreadyMounted = types.ErrAlreadyMounted
	ErrNotSupported   = types.ErrNotSupported
)
