package vos

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"sort"
	"strings"
)

// ShellEnv provides environment variables for Shell.
// Includes standard variables like PATH and CWD.
type ShellEnv struct {
	data map[string]string
}

// NewShellEnv creates a new ShellEnv with default PATH and CWD.
func NewShellEnv() *ShellEnv {
	return &ShellEnv{data: map[string]string{"PATH": "/bin", "PWD": "/"}}
}

// Get returns the value of an environment variable.
func (e *ShellEnv) Get(key string) string {
	return e.data[key]
}

// Set sets an environment variable.
func (e *ShellEnv) Set(key, value string) {
	e.data[key] = value
}

// All returns a copy of all environment variables.
func (e *ShellEnv) All() map[string]string {
	cp := make(map[string]string, len(e.data))
	for k, v := range e.data {
		cp[k] = v
	}
	return cp
}

// Shell provides a command-line interface to VOS operations.
// It parses command strings and dispatches them: shell builtins (cd, pwd, echo)
// run in-process; all other commands are resolved via PATH and executed
// through VOS. Call builtins.RegisterBuiltins(v, "/bin") to mount ls, read,
// write, stat, search, mount, etc. at /bin (see package vos/builtins).
//
// Shell builtins (affect shell state only):
//
//	cd [path]   — change working directory
//	pwd         — print working directory
//	echo [args] — print arguments (supports $VAR and ${VAR} expansion)
//	env         — print all environment variables
//
// Environment variables: $VAR and ${VAR} are expanded before parsing.
// Undefined variables expand to empty string.
//
// Other commands (e.g. ls, read, cat, write, stat, search, grep, mount)
// are looked up in Shell.Env.Get("PATH") (default "/bin") and executed via VOS.Exec.
// Commands receive CWD via context (Env(ctx, "PWD")) and handle -h/--help themselves.
//
// Any other first token is resolved via PATH (Shell.Env.Get("PATH")) and executed.
// If the resolved path is a directory, it is listed (ls). Pipes are supported.
//
// Pipes:
//
//	read /tmp/data.txt | /bin/tool process
type Shell struct {
	vos *VirtualOS
	Env *ShellEnv
}

// NewShell creates a Shell bound to a VOS instance, starting at "/".
// Default PATH is "/bin". Call builtins.RegisterBuiltins(v, "/bin") before
// using standard commands like ls, read, write, etc.
func NewShell(v *VirtualOS) *Shell {
	return &Shell{vos: v, Env: NewShellEnv()}
}

// Cwd returns the current working directory (for tests and introspection).
func (s *Shell) Cwd() string {
	return s.Env.Get("PWD")
}

// setCwd sets the current working directory.
func (s *Shell) setCwd(path string) {
	s.Env.Set("PWD", path)
}

// resolveCommand resolves a bare command name to a VOS path.
// If cmd starts with "/" or "./", it is treated as a direct path.
func (s *Shell) resolveCommand(ctx context.Context, cmd string) (string, error) {
	if strings.HasPrefix(cmd, "/") || strings.HasPrefix(cmd, "./") {
		return s.absPath(cmd), nil
	}
	pathStr := s.Env.Get("PATH")
	if pathStr == "" {
		pathStr = "/bin"
	}
	// Split PATH by ":" (standard Unix path separator)
	dirs := strings.Split(pathStr, ":")
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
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

// Execute parses and runs a command line, supporting:
//   - Pipes: cmd1 | cmd2
//   - Logical AND: cmd1 && cmd2 (run cmd2 only if cmd1 succeeds)
//   - Logical OR: cmd1 || cmd2 (run cmd2 only if cmd1 fails)
//   - Command group: { cmd1; cmd2 } (run commands in sequence, share redirection)
//   - Output redirection: cmd > file, cmd >> file
// Also supports $VAR and ${VAR} environment variable expansion.
// Environment variables are expanded dynamically for each command execution.
func (s *Shell) Execute(ctx context.Context, cmdLine string) *ExecResult {
	cmdLine = strings.TrimSpace(cmdLine)
	if cmdLine == "" {
		return &ExecResult{}
	}

	// Handle command groups { cmd1; cmd2 }
	if strings.HasPrefix(cmdLine, "{") && strings.Contains(cmdLine, "}") {
		return s.executeCommandGroup(ctx, cmdLine)
	}

	// Handle && and || operators (they have lower precedence than |)
	logicalSegs := splitLogicalOps(cmdLine)
	if len(logicalSegs) > 1 {
		return s.executeLogicalOps(ctx, logicalSegs)
	}

	pipeSegs := splitPipe(cmdLine)

	// Single command: direct execution (preserve existing behavior).
	if len(pipeSegs) == 1 {
		seg := strings.TrimSpace(pipeSegs[0])
		if seg == "" {
			return &ExecResult{}
		}
		// Parse redirection from the single segment.
		redir, cmdPart := parseRedirection(seg)
		return s.executeSingle(ctx, strings.TrimSpace(cmdPart), nil, redir)
	}

	// Multi-segment pipe: stream intermediate segments, buffer only the final segment.
	var pipeInput io.Reader
	var closers []io.Closer
	defer func() {
		for _, c := range closers {
			c.Close()
		}
	}()

	for i, seg := range pipeSegs {
		seg = strings.TrimSpace(seg)
		if seg == "" {
			continue
		}

		// Parse redirection from each segment.
		redir, cmdPart := parseRedirection(seg)
		cmdPart = strings.TrimSpace(cmdPart)

		isLast := i == len(pipeSegs)-1
		if isLast {
			// Final segment: collect as ExecResult with redirection.
			return s.executeSingle(ctx, cmdPart, pipeInput, redir)
		}

		// Intermediate segment: stream output to next segment.
		rc, errResult := s.executeSingleStream(ctx, cmdPart, pipeInput)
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
	// Expand environment variables for each command execution
	cmdLine = s.expandEnvVars(cmdLine)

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
		return io.NopCloser(strings.NewReader(s.Env.Get("PWD") + "\n")), nil
	case "echo":
		result := s.cmdEcho(cmdArgs)
		return io.NopCloser(strings.NewReader(result.Output)), nil
	case "env":
		result := s.cmdEnv()
		return io.NopCloser(strings.NewReader(result.Output)), nil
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
		ctx = WithEnv(ctx, map[string]string{"PWD": s.Env.Get("PWD"), "PATH": s.Env.Get("PATH")})
		rc, execErr := s.vos.Exec(ctx, lsPath, []string{path}, nil)
		if execErr != nil {
			return nil, &ExecResult{Output: fmt.Sprintf("ls: %v\n", execErr), Code: 1}
		}
		return rc, nil
	}

	ctx = WithEnv(ctx, map[string]string{"PWD": s.Env.Get("PWD"), "PATH": s.Env.Get("PATH")})
	rc, execErr := s.vos.Exec(ctx, path, cmdArgs, stdin)
	if execErr != nil {
		return nil, &ExecResult{Output: fmt.Sprintf("%s: %v\n", cmd, execErr), Code: 1}
	}
	return rc, nil
}

// executeSingle runs a single command (no pipes).
// If redir is not nil, command output is written to the specified file.
func (s *Shell) executeSingle(ctx context.Context, cmdLine string, stdin io.Reader, redir *redirection) *ExecResult {
	// Expand environment variables for each command execution
	cmdLine = s.expandEnvVars(cmdLine)

	args := tokenize(cmdLine)
	if len(args) == 0 {
		return &ExecResult{}
	}
	cmd := args[0]
	// Filter out redirection tokens from args (>, >>, and redirect target).
	cmdArgs := filterRedirectionArgs(args[1:])

	switch cmd {
	case "cd":
		return s.cmdCd(cmdArgs)
	case "pwd":
		return &ExecResult{Output: s.Env.Get("PWD") + "\n"}
	case "echo":
		return s.cmdEcho(cmdArgs)
	case "env":
		return s.cmdEnv()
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
		ctx = WithEnv(ctx, map[string]string{"PWD": s.Env.Get("PWD"), "PATH": s.Env.Get("PATH")})
		rc, execErr := s.vos.Exec(ctx, lsPath, []string{path}, nil)
		if execErr != nil {
			return &ExecResult{Output: fmt.Sprintf("ls: %v\n", execErr), Code: 1}
		}
		defer rc.Close()
		var buf bytes.Buffer
		io.Copy(&buf, rc)
		output := buf.String()
		if redir != nil {
			return s.writeOutput(ctx, redir, output)
		}
		return &ExecResult{Output: output}
	}

	ctx = WithEnv(ctx, map[string]string{"PWD": s.Env.Get("PWD"), "PATH": s.Env.Get("PATH")})
	rc, execErr := s.vos.Exec(ctx, path, cmdArgs, stdin)
	if execErr != nil {
		return &ExecResult{Output: fmt.Sprintf("%s: %v\n", cmd, execErr), Code: 1}
	}
	defer rc.Close()
	var buf bytes.Buffer
	io.Copy(&buf, rc)
	output := buf.String()
	if redir != nil {
		return s.writeOutput(ctx, redir, output)
	}
	return &ExecResult{Output: output}
}

// writeOutput writes command output to a file according to redirection spec.
func (s *Shell) writeOutput(ctx context.Context, redir *redirection, output string) *ExecResult {
	targetPath := s.absPath(redir.path)

	var r io.Reader
	if redir.append {
		// Read existing content and append
		if rc, err := s.vos.Open(ctx, targetPath); err == nil {
			defer rc.Close()
			existing, _ := io.ReadAll(rc)
			r = strings.NewReader(string(existing) + output)
		} else {
			// File doesn't exist, create new
			r = strings.NewReader(output)
		}
	} else {
		r = strings.NewReader(output)
	}

	if err := s.vos.Write(ctx, targetPath, r); err != nil {
		return &ExecResult{Output: fmt.Sprintf("%s: %v\n", targetPath, err), Code: 1}
	}
	return &ExecResult{}
}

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

// expandEnvVars replaces $VAR and ${VAR} with their values from ShellEnv.
func (s *Shell) expandEnvVars(cmdLine string) string {
	var result strings.Builder
	for i := 0; i < len(cmdLine); i++ {
		if cmdLine[i] == '$' && i+1 < len(cmdLine) {
			// Check for ${VAR} syntax
			if i+1 < len(cmdLine) && cmdLine[i+1] == '{' {
				// Find closing }
				end := strings.Index(cmdLine[i+2:], "}")
				if end == -1 {
					// No closing }, treat as literal
					result.WriteByte(cmdLine[i])
					i++
					continue
				}
				varName := cmdLine[i+2 : i+2+end]
				if val := s.Env.Get(varName); val != "" {
					result.WriteString(val)
				}
				i += 2 + end // skip ${VAR}
				continue
			}
			// Check for $VAR syntax (alphanumeric or underscore)
			start := i + 1
			for start < len(cmdLine) && (isAlnumOrUnderscore(cmdLine[start])) {
				start++
			}
			if start == i+1 {
				// No valid variable name after $, keep $ as literal
				result.WriteByte(cmdLine[i])
				i++
				continue
			}
			varName := cmdLine[i+1 : start]
			if val := s.Env.Get(varName); val != "" {
				result.WriteString(val)
			}
			i = start - 1 // continue from the position after variable name
			continue
		}
		result.WriteByte(cmdLine[i])
	}
	return result.String()
}

func isAlnumOrUnderscore(ch byte) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '_'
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
	if s.Env.Get("PWD") == "/" {
		return CleanPath("/" + p)
	}
	return CleanPath(s.Env.Get("PWD") + "/" + p)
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

// logicalOp represents a logical operator between commands.
type logicalOp int

const (
	opNone logicalOp = iota
	opAnd // &&
	opOr  // ||
)

// logicalSegment holds a command and its logical operator to the next command.
type logicalSegment struct {
	cmd string
	op  logicalOp
}

// splitLogicalOps splits a command line by unquoted && and || operators.
// Returns nil if no logical operators are found.
func splitLogicalOps(s string) []logicalSegment {
	var segments []logicalSegment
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
		case ch == '&' && !inSingle && !inDouble:
			// Check for &&
			if i+1 < len(s) && s[i+1] == '&' {
				if current.Len() > 0 {
					segments = append(segments, logicalSegment{cmd: current.String(), op: opAnd})
					current.Reset()
				}
				i++ // skip second &
				continue
			}
			current.WriteByte(ch)
		case ch == '|' && !inSingle && !inDouble:
			// Check for || (but not | which is handled by splitPipe)
			if i+1 < len(s) && s[i+1] == '|' {
				if current.Len() > 0 {
					segments = append(segments, logicalSegment{cmd: current.String(), op: opOr})
					current.Reset()
				}
				i++ // skip second |
				continue
			}
			current.WriteByte(ch)
		default:
			current.WriteByte(ch)
		}
	}
	if current.Len() > 0 {
		segments = append(segments, logicalSegment{cmd: current.String(), op: opNone})
	}

	// If no operators found, return nil
	if len(segments) == 0 {
		return nil
	}
	return segments
}

// executeLogicalOps handles && and || operators.
func (s *Shell) executeLogicalOps(ctx context.Context, segments []logicalSegment) *ExecResult {
	var output strings.Builder
	var lastCode int

	for i, seg := range segments {
		seg.cmd = strings.TrimSpace(seg.cmd)
		if seg.cmd == "" {
			continue
		}

		// Parse redirection from the command (only apply to last command if present)
		var redir *redirection
		cmdPart := seg.cmd
		if i == len(segments)-1 {
			redir, cmdPart = parseRedirection(seg.cmd)
			cmdPart = strings.TrimSpace(cmdPart)
		}

		// Execute the command
		result := s.executeSingle(ctx, cmdPart, nil, redir)

		// Accumulate output
		output.WriteString(result.Output)
		lastCode = result.Code

		switch seg.op {
		case opAnd:
			// && : only run next command if this one succeeded (Code == 0)
			if result.Code != 0 {
				return &ExecResult{Output: output.String(), Code: result.Code}
			}
		case opOr:
			// || : only run next command if this one failed (Code != 0)
			if result.Code == 0 {
				// Command succeeded, skip remaining commands
				return &ExecResult{Output: output.String(), Code: 0}
			}
		case opNone:
			// Last command, return its result
			return &ExecResult{Output: output.String(), Code: result.Code}
		}
	}

	return &ExecResult{Output: output.String(), Code: lastCode}
}

// executeCommandGroup handles { cmd1; cmd2 } command groups.
// The entire group can be redirected as a unit.
func (s *Shell) executeCommandGroup(ctx context.Context, cmdLine string) *ExecResult {
	// Find the matching closing brace
	start := strings.Index(cmdLine, "{")
	end := strings.LastIndex(cmdLine, "}")
	if start == -1 || end == -1 || end <= start {
		return &ExecResult{Output: "invalid command group\n", Code: 1}
	}

	// Extract content inside braces
	inner := cmdLine[start+1 : end]
	// Extract redirection after }
	redir, afterBrace := parseRedirection(cmdLine[end+1:])
	afterBrace = strings.TrimSpace(afterBrace)

	// Split by semicolon (respecting quotes)
	commands := splitBySemicolon(inner)

	var output strings.Builder
	var lastCode int

	for _, cmd := range commands {
		cmd = strings.TrimSpace(cmd)
		if cmd == "" {
			continue
		}
		result := s.Execute(ctx, cmd)
		output.WriteString(result.Output)
		lastCode = result.Code
	}

	// Handle redirection after }
	if redir != nil && redir.path != "" {
		return s.writeOutput(ctx, redir, output.String())
	}

	return &ExecResult{Output: output.String(), Code: lastCode}
}

// splitBySemicolon splits a string by unquoted semicolons.
func splitBySemicolon(s string) []string {
	var commands []string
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
		case ch == ';' && !inSingle && !inDouble:
			if current.Len() > 0 {
				commands = append(commands, current.String())
				current.Reset()
			}
		default:
			current.WriteByte(ch)
		}
	}
	if current.Len() > 0 {
		commands = append(commands, current.String())
	}
	return commands
}

// redirection holds output redirection info.
type redirection struct {
	path    string
	append  bool
}

// filterRedirectionArgs removes redirection tokens (>, >>) and their targets from args.
func filterRedirectionArgs(args []string) []string {
	var result []string
	for i := 0; i < len(args); i++ {
		if args[i] == ">" || args[i] == ">>" {
			// Skip the redirection operator and its target (next arg).
			i++ // skip target
			continue
		}
		result = append(result, args[i])
	}
	return result
}

// parseRedirection parses output redirection (>, >>) from command line.
// Returns (redirection info, remaining command line).
func parseRedirection(s string) (*redirection, string) {
	var redir redirection
	var inSingle, inDouble bool

	for i := 0; i < len(s); i++ {
		ch := s[i]
		switch {
		case ch == '\'' && !inDouble:
			inSingle = !inSingle
		case ch == '"' && !inSingle:
			inDouble = !inDouble
		case ch == '>' && !inSingle && !inDouble:
			// Check for >> (append) or > (overwrite)
			if i+1 < len(s) && s[i+1] == '>' {
				redir.append = true
				i++ // skip second >
			}
			// Get the file path after > or >>
			i++
			// Skip whitespace
			for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
				i++
			}
			if i >= len(s) {
				return nil, s[:i]
			}
			// Extract file path (until whitespace or end)
			start := i
			for i < len(s) && s[i] != ' ' && s[i] != '\t' {
				i++
			}
			redir.path = s[start:i]
			// Return command part and redirect info
			cmdPart := strings.TrimSpace(s[:start])
			return &redir, cmdPart
		}
	}
	return nil, s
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
