package types

import "errors"

// ---------------------------------------------------------------------------
// Errors
// ---------------------------------------------------------------------------

var (
	ErrNotFound        = errors.New("vos: not found")
	ErrNotExecutable  = errors.New("vos: not executable")
	ErrNotReadable    = errors.New("vos: permission denied: not readable")
	ErrNotWritable    = errors.New("vos: permission denied: not writable")
	ErrIsDir          = errors.New("vos: is a directory")
	ErrNotDir         = errors.New("vos: not a directory")
	ErrAlreadyMounted  = errors.New("vos: path already mounted")
	ErrMountUnderMount = errors.New("vos: mount under existing mount point")
	ErrNotSupported   = errors.New("vos: operation not supported")
	ErrParentNotExist  = errors.New("vos: parent directory does not exist")
)
