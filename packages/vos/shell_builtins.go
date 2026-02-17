package vos

import (
	"fmt"
	"sort"
	"strings"
)

// -----------------------------------------------------------------------
// Shell builtins (affect shell state only)
// -----------------------------------------------------------------------

func (s *Shell) cmdCd(args []string) *ExecResult {
	if len(args) == 0 {
		s.Env.Set("PWD", "/")
		return &ExecResult{}
	}
	s.Env.Set("PWD", s.absPath(args[0]))
	return &ExecResult{}
}

// cmdEcho prints its arguments separated by spaces, with a trailing newline.
func (s *Shell) cmdEcho(args []string) *ExecResult {
	return &ExecResult{Output: strings.Join(args, " ") + "\n"}
}

// cmdEnv prints all environment variables in KEY=VALUE format, sorted by key.
func (s *Shell) cmdEnv() *ExecResult {
	all := s.Env.All()
	keys := make([]string, 0, len(all))
	for k := range all {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var buf strings.Builder
	for _, k := range keys {
		buf.WriteString(k)
		buf.WriteByte('=')
		buf.WriteString(all[k])
		buf.WriteByte('\n')
	}
	return &ExecResult{Output: buf.String()}
}

// cmdHistory displays or manipulates the command history.
//   - history         : show all history with line numbers
//   - history -c      : clear the history
//   - history -d N    : delete history entry at offset N
//   - history -a      : append history to file (no-op, always saved)
//   - history -n      : reload history from file
func (s *Shell) cmdHistory(args []string) *ExecResult {
	if len(args) == 0 {
		// Show history with line numbers (1-indexed)
		var buf strings.Builder
		for i, cmd := range s.history {
			fmt.Fprintf(&buf, "%d %s\n", i+1, cmd)
		}
		return &ExecResult{Output: buf.String()}
	}

	// Handle options
	switch args[0] {
	case "-c":
		// Clear history
		s.history = nil
		return &ExecResult{}
	case "-d":
		// Delete entry at offset
		if len(args) < 2 {
			return &ExecResult{Output: "history: -d requires an offset argument\n", Code: 1}
		}
		var offset int
		if _, err := fmt.Sscanf(args[1], "%d", &offset); err != nil {
			return &ExecResult{Output: "history: invalid offset\n", Code: 1}
		}
		// Convert to 0-indexed
		idx := offset - 1
		if idx < 0 || idx >= len(s.history) {
			return &ExecResult{Output: "history: offset out of range\n", Code: 1}
		}
		s.history = append(s.history[:idx], s.history[idx+1:]...)
		return &ExecResult{}
	case "-a":
		// Append current session to history file (already done automatically)
		return &ExecResult{}
	case "-n":
		// Reload history from file
		s.history = nil
		s.loadHistory()
		return &ExecResult{}
	default:
		return &ExecResult{Output: "history: unknown option: " + args[0] + "\n", Code: 1}
	}
}
