package llm

import "errors"

// Error definitions for the llm package.
var (
	// ErrInvalidProvider is returned when an invalid provider is specified.
	ErrInvalidProvider = errors.New("llm: invalid provider")

	// ErrInvalidConfig is returned when the provider configuration is invalid.
	ErrInvalidConfig = errors.New("llm: invalid configuration")

	// ErrInvalidRequest is returned when the request is invalid.
	ErrInvalidRequest = errors.New("llm: invalid request")

	// ErrAuthentication is returned when authentication fails.
	ErrAuthentication = errors.New("llm: authentication failed")

	// ErrRateLimited is returned when the rate limit is exceeded.
	ErrRateLimited = errors.New("llm: rate limited")

	// ErrContextTooLong is returned when the context exceeds the model's limit.
	ErrContextTooLong = errors.New("llm: context too long")

	// ErrNotSupported is returned when an operation is not supported.
	ErrNotSupported = errors.New("llm: operation not supported")

	// ErrStreamNotSupported is returned when streaming is not supported.
	ErrStreamNotSupported = errors.New("llm: streaming not supported")
)
