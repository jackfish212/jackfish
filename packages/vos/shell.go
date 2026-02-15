package vos

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"
)

// Shell provides a command-line interface to VOS operations.
// It parses command strings and dispatches them: shell builtins (cd, pwd)
// run in-process; all other commands are resolved via PATH and executed
// through VOS. Call builtins.RegisterBuiltins(v, "/bin") to mount ls, read,
// write, stat, search, mount, etc. at /bin (see package vos/builtins).
//
// Shell builtins (affect shell state only):
//
//	cd [path]   — change working directory
//	pwd         — print working directory
//
// Other commands (e.g. ls, read, cat, write, stat, search, grep, mount)
// are looked up in Shell.path (default ["/bin"]) and executed via VOS.Exec.
// Commands receive CWD via context (Env(ctx, "CWD")) and handle -h/--help themselves.
//
// Any other first token is resolved via PATH (Shell.path) and executed.
// If the resolved path is a directory, it is listed (ls). Pipes are supported.
//
// Pipes:
//
//	read /tmp/data.txt | /bin/tool process
type Shell struct {
	vos  *VirtualOS
	cwd  string
	path []string // command search path, e.g. ["/bin"]
}

// NewShell creates a Shell bound to a VOS instance, starting at "/".
// Default PATH is ["/bin"]. Call builtins.RegisterBuiltins(v, "/bin") before
// using standard commands like ls, read, write, etc.
func NewShell(v *VirtualOS) *Shell {
	return &Shell{vos: v, cwd: "/", path: []string{"/bin"}}
}

// SetPath sets the command search path (e.g. []string{"/bin", "/tools"}).
func (s *Shell) SetPath(path []string) {
	s.path = path
}

// Cwd returns the current working directory (for tests and introspection).
func (s *Shell) Cwd() string {
	return s.cwd
}

// resolveCommand resolves a bare command name to a VOS path.
// If cmd starts with "/" or "./", it is treated as a direct path.
func (s *Shell) resolveCommand(ctx context.Context, cmd string) (string, error) {
	if strings.HasPrefix(cmd, "/") || strings.HasPrefix(cmd, "./") {
		return s.absPath(cmd), nil
	}
	for _, dir := range s.path {
		candidate := dir + "/" + cmd
		if entry, err := s.vos.Stat(ctx, candidate); err == nil && entry.Perm.CanExec() {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("command not found: %s", cmd)
}

// ExecResult holds the output of a shell command.
type ExecResult struct {
	Output string
	Code   int
}

// Execute parses and runs a command line, supporting pipes (cmd1 | cmd2).
func (s *Shell) Execute(ctx context.Context, cmdLine string) *ExecResult {
	cmdLine = strings.TrimSpace(cmdLine)
	if cmdLine == "" {
		return &ExecResult{}
	}

	segments := splitPipe(cmdLine)

	// Single command: direct execution (preserve existing behavior).
	if len(segments) == 1 {
		seg := strings.TrimSpace(segments[0])
		if seg == "" {
			return &ExecResult{}
		}
		return s.executeSingle(ctx, seg, nil)
	}

	// Multi-segment pipe: stream intermediate segments, buffer only the final segment.
	var pipeInput io.Reader
	var closers []io.Closer
	defer func() {
		for _, c := range closers {
			c.Close()
		}
	}()

	for i, seg := range segments {
		seg = strings.TrimSpace(seg)
		if seg == "" {
			continue
		}

		isLast := i == len(segments)-1
		if isLast {
			// Final segment: collect as ExecResult.
			return s.executeSingle(ctx, seg, pipeInput)
		}

		// Intermediate segment: stream output to next segment.
		rc, errResult := s.executeSingleStream(ctx, seg, pipeInput)
		if errResult != nil {
			return errResult
		}
		closers = append(closers, rc)
		pipeInput = rc
	}

	return &ExecResult{}
}

// executeSingleStream runs a single command and returns streaming output.
// Success returns (io.ReadCloser, nil); failure returns (nil, *ExecResult).
func (s *Shell) executeSingleStream(ctx context.Context, cmdLine string, stdin io.Reader) (io.ReadCloser, *ExecResult) {
	args := tokenize(cmdLine)
	if len(args) == 0 {
		return nil, &ExecResult{}
	}
	cmd := args[0]
	cmdArgs := args[1:]

	switch cmd {
	case "cd":
		result := s.cmdCd(cmdArgs)
		return io.NopCloser(strings.NewReader(result.Output)), nil
	case "pwd":
		return io.NopCloser(strings.NewReader(s.cwd + "\n")), nil
	}

	path, err := s.resolveCommand(ctx, cmd)
	if err != nil {
		return nil, &ExecResult{Output: err.Error() + "\n", Code: 1}
	}

	// If resolved path is a directory, list it (ls <path>).
	if entry, statErr := s.vos.Stat(ctx, path); statErr == nil && entry.IsDir {
		lsPath, lsErr := s.resolveCommand(ctx, "ls")
		if lsErr != nil {
			return nil, &ExecResult{Output: lsErr.Error() + "\n", Code: 1}
		}
		ctx = WithEnv(ctx, map[string]string{"CWD": s.cwd})
		rc, execErr := s.vos.Exec(ctx, lsPath, []string{path}, nil)
		if execErr != nil {
			return nil, &ExecResult{Output: fmt.Sprintf("ls: %v\n", execErr), Code: 1}
		}
		return rc, nil
	}

	ctx = WithEnv(ctx, map[string]string{"CWD": s.cwd})
	rc, execErr := s.vos.Exec(ctx, path, cmdArgs, stdin)
	if execErr != nil {
		return nil, &ExecResult{Output: fmt.Sprintf("%s: %v\n", cmd, execErr), Code: 1}
	}
	return rc, nil
}

// executeSingle runs a single command (no pipes).
func (s *Shell) executeSingle(ctx context.Context, cmdLine string, stdin io.Reader) *ExecResult {
	args := tokenize(cmdLine)
	if len(args) == 0 {
		return &ExecResult{}
	}
	cmd := args[0]
	cmdArgs := args[1:]

	switch cmd {
	case "cd":
		return s.cmdCd(cmdArgs)
	case "pwd":
		return &ExecResult{Output: s.cwd + "\n"}
	}

	path, err := s.resolveCommand(ctx, cmd)
	if err != nil {
		return &ExecResult{Output: err.Error() + "\n", Code: 1}
	}

	// If resolved path is a directory, list it (ls <path>).
	if entry, statErr := s.vos.Stat(ctx, path); statErr == nil && entry.IsDir {
		lsPath, lsErr := s.resolveCommand(ctx, "ls")
		if lsErr != nil {
			return &ExecResult{Output: lsErr.Error() + "\n", Code: 1}
		}
		ctx = WithEnv(ctx, map[string]string{"CWD": s.cwd})
		rc, execErr := s.vos.Exec(ctx, lsPath, []string{path}, nil)
		if execErr != nil {
			return &ExecResult{Output: fmt.Sprintf("ls: %v\n", execErr), Code: 1}
		}
		defer rc.Close()
		var buf bytes.Buffer
		io.Copy(&buf, rc)
		return &ExecResult{Output: buf.String()}
	}

	ctx = WithEnv(ctx, map[string]string{"CWD": s.cwd})
	rc, execErr := s.vos.Exec(ctx, path, cmdArgs, stdin)
	if execErr != nil {
		return &ExecResult{Output: fmt.Sprintf("%s: %v\n", cmd, execErr), Code: 1}
	}
	defer rc.Close()
	var buf bytes.Buffer
	io.Copy(&buf, rc)
	return &ExecResult{Output: buf.String()}
}

// -----------------------------------------------------------------------
// Shell builtins (affect shell state only)
// -----------------------------------------------------------------------

func (s *Shell) cmdCd(args []string) *ExecResult {
	if len(args) == 0 {
		s.cwd = "/"
		return &ExecResult{}
	}
	s.cwd = s.absPath(args[0])
	return &ExecResult{}
}

// -----------------------------------------------------------------------
// helpers
// -----------------------------------------------------------------------

// absPath resolves a possibly-relative path against the current working
// directory.
func (s *Shell) absPath(p string) string {
	if strings.HasPrefix(p, "/") {
		return CleanPath(p)
	}
	// Strip "./" prefix.
	p = strings.TrimPrefix(p, "./")
	if s.cwd == "/" {
		return CleanPath("/" + p)
	}
	return CleanPath(s.cwd + "/" + p)
}

// splitPipe splits a command line by unquoted pipe characters.
func splitPipe(s string) []string {
	var segments []string
	var current strings.Builder
	inSingle := false
	inDouble := false

	for i := 0; i < len(s); i++ {
		ch := s[i]
		switch {
		case ch == '\'' && !inDouble:
			inSingle = !inSingle
			current.WriteByte(ch)
		case ch == '"' && !inSingle:
			inDouble = !inDouble
			current.WriteByte(ch)
		case ch == '|' && !inSingle && !inDouble:
			segments = append(segments, current.String())
			current.Reset()
		default:
			current.WriteByte(ch)
		}
	}
	if current.Len() > 0 {
		segments = append(segments, current.String())
	}
	return segments
}

// tokenize splits a command line into tokens, respecting single and double
// quotes.
func tokenize(s string) []string {
	var tokens []string
	var current strings.Builder
	inSingle := false
	inDouble := false

	for i := 0; i < len(s); i++ {
		ch := s[i]
		switch {
		case ch == '\'' && !inDouble:
			inSingle = !inSingle
		case ch == '"' && !inSingle:
			inDouble = !inDouble
		case (ch == ' ' || ch == '\t') && !inSingle && !inDouble:
			if current.Len() > 0 {
				tokens = append(tokens, current.String())
				current.Reset()
			}
		default:
			current.WriteByte(ch)
		}
	}
	if current.Len() > 0 {
		tokens = append(tokens, current.String())
	}
	return tokens
}
