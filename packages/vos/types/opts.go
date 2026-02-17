package types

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
// OpenFlag — file open mode (analogous to Linux's O_RDONLY, O_WRONLY, etc.)
// ---------------------------------------------------------------------------

// OpenFlag controls how a file is opened. Flags can be combined with bitwise OR.
type OpenFlag int

const (
	O_RDONLY OpenFlag = 0         // open for reading only (default)
	O_WRONLY OpenFlag = 1 << iota // open for writing only
	O_RDWR                        // open for reading and writing
	O_CREATE                      // create file if it does not exist
	O_TRUNC                       // truncate file to zero length
	O_APPEND                      // append to end of file
)

// Has reports whether f contains all flags in flag.
func (f OpenFlag) Has(flag OpenFlag) bool { return f&flag == flag }

// IsReadable reports whether the flag allows reading.
func (f OpenFlag) IsReadable() bool { return f == O_RDONLY || f.Has(O_RDWR) }

// IsWritable reports whether the flag allows writing.
func (f OpenFlag) IsWritable() bool { return f.Has(O_WRONLY) || f.Has(O_RDWR) }
