package audit

import "errors"

var (
	// ErrNotFound is returned when a namespace or record is not found.
	ErrNotFound = errors.New("audit: not found")

	// ErrAlreadyExists is returned when trying to create a namespace that already exists.
	ErrAlreadyExists = errors.New("audit: namespace already exists")

	// ErrInvalidEventID is returned when the event ID is invalid.
	ErrInvalidEventID = errors.New("audit: invalid event id")

	// ErrInvalidContent is returned when the content format is invalid.
	ErrInvalidContent = errors.New("audit: invalid content format")

	// ErrQueryFailed is returned when a query fails.
	ErrQueryFailed = errors.New("audit: query failed")

	// ErrSearchFailed is returned when a search fails.
	ErrSearchFailed = errors.New("audit: search failed")
)
