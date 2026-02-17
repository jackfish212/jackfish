package cron

import "fmt"

// ExecError represents a non-zero exit code from a cron job execution.
type ExecError struct {
	Code   int
	Output string
}

func (e *ExecError) Error() string {
	return fmt.Sprintf("exit code %d: %s", e.Code, e.Output)
}
