package types

import "errors"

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
