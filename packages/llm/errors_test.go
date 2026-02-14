package llm

import (
	"errors"
	"testing"
)

// TestErrorDefinitions verifies that all error definitions are properly set.
// 用户故事：开发者需要使用预定义的错误类型来处理不同的错误情况。
func TestErrorDefinitions(t *testing.T) {
	tests := []struct {
		name  string
		err   error
		want  string
	}{
		{"ErrInvalidProvider", ErrInvalidProvider, "llm: invalid provider"},
		{"ErrInvalidConfig", ErrInvalidConfig, "llm: invalid configuration"},
		{"ErrInvalidRequest", ErrInvalidRequest, "llm: invalid request"},
		{"ErrAuthentication", ErrAuthentication, "llm: authentication failed"},
		{"ErrRateLimited", ErrRateLimited, "llm: rate limited"},
		{"ErrContextTooLong", ErrContextTooLong, "llm: context too long"},
		{"ErrNotSupported", ErrNotSupported, "llm: operation not supported"},
		{"ErrStreamNotSupported", ErrStreamNotSupported, "llm: streaming not supported"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.err == nil {
				t.Error("error should not be nil")
			}
			if tt.err.Error() != tt.want {
				t.Errorf("error message = %q, want %q", tt.err.Error(), tt.want)
			}
			// Verify it's a standard error
			if !errors.Is(tt.err, tt.err) {
				t.Error("error should be comparable with errors.Is")
			}
		})
	}
}

// TestErrorIs verifies errors can be checked with errors.Is.
// 用户故事：用户希望使用标准库的 errors.Is 来检查错误类型。
func TestErrorIs(t *testing.T) {
	err := ErrInvalidConfig
	if !errors.Is(err, ErrInvalidConfig) {
		t.Error("errors.Is should match ErrInvalidConfig")
	}
	if errors.Is(err, ErrInvalidProvider) {
		t.Error("errors.Is should not match ErrInvalidProvider")
	}
}
