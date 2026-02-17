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

// NewShellEnv creates a new ShellEnv with default PATH, PWD, USER, and HOME.
func NewShellEnv() *ShellEnv {
	return &ShellEnv{data: map[string]string{
		"PATH": "/bin",
		"PWD":  "/",
		"USER": "root",
		"HOME": "/",
	}}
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
//	cd [path]    — change working directory
//	pwd          — print working directory
//	echo [args]  — print arguments (supports $VAR and ${VAR} expansion)
//	env          — print all environment variables
//	history      — show command history (supports -c, -d N, -n)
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
	vos         *VirtualOS
	Env         *ShellEnv
	history     []string
	savedOffset int // tracks how many history entries have been saved to file
}

// NewShell creates a Shell bound to a VOS instance, starting at "/".
// Default PATH is "/bin". Call builtins.RegisterBuiltins(v, "/bin") before
// using standard commands like ls, read, write, etc.
// The user parameter is used to set USER and HOME environment variables.
// It also loads environment variables from /etc/profile and /etc/profile.d/*.sh
// if they exist in VOS.
func NewShell(v *VirtualOS, user string) *Shell {
	env := NewShellEnv()
	env.Set("USER", user)
	// root user has HOME at /root, others at /home/{user}
	if user == "root" {
		env.Set("HOME", "/root")
	} else {
		env.Set("HOME", "/home/"+user)
	}
	sh := &Shell{vos: v, Env: env, history: []string{}}
	// Load /etc/profile and /etc/profile.d/*.sh
	sh.loadProfileEnv()
	// Load history from ~/.bash_history
	sh.loadHistory()
	return sh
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

	// Add to history (skip empty lines and pure whitespace)
	s.addToHistory(cmdLine)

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
	// Expand tilde for each argument
	for i := range args {
		args[i] = s.expandTilde(args[i])
	}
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
	case "history":
		result := s.cmdHistory(cmdArgs)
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
		ctx = WithEnv(ctx, map[string]string{
			"PWD":  s.Env.Get("PWD"),
			"PATH": s.Env.Get("PATH"),
			"USER": s.Env.Get("USER"),
			"HOME": s.Env.Get("HOME"),
		})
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
	// Expand tilde for each argument (tokenize splits ~ as separate token)
	for i := range args {
		args[i] = s.expandTilde(args[i])
	}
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
	case "history":
		return s.cmdHistory(cmdArgs)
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
		ctx = WithEnv(ctx, map[string]string{
			"PWD":  s.Env.Get("PWD"),
			"PATH": s.Env.Get("PATH"),
			"USER": s.Env.Get("USER"),
			"HOME": s.Env.Get("HOME"),
		})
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

// expandTilde expands ~ to the user's home directory.
// It must be called after expandEnvVars since ~ can be part of a larger path.
func (s *Shell) expandTilde(path string) string {
	// Only expand ~ at the beginning of a path (not inside URLs or other patterns)
	if len(path) == 0 || path[0] != '~' {
		return path
	}

	// ~ or ~/path -> expand to HOME
	if len(path) == 1 || path[1] == '/' {
		home := s.Env.Get("HOME")
		if home == "" {
			return path
		}
		if len(path) == 1 {
			return home
		}
		// ~/path -> HOME/path
		return home + path[1:]
	}

	return path
}

// expandPath expands both environment variables and tilde in a path.
// This should be used for arguments that need full path expansion.
func (s *Shell) expandPath(path string) string {
	// First expand environment variables
	path = s.expandEnvVars(path)
	// Then expand tilde
	return s.expandTilde(path)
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

// -----------------------------------------------------------------------
// History support
// -----------------------------------------------------------------------

// getHistoryFilePath returns the path to the history file in VOS (~/.bash_history).
func (s *Shell) getHistoryFilePath() string {
	home := s.Env.Get("HOME")
	if home == "" {
		home = "/"
	}
	return home + "/.bash_history"
}

// loadHistory loads command history from the history file in VOS.
// It limits history to the last MaxHistorySize entries.
const MaxHistorySize = 1000

func (s *Shell) loadHistory() {
	ctx := context.Background()
	histFile := s.getHistoryFilePath()

	rc, err := s.vos.Open(ctx, histFile)
	if err != nil {
		// File doesn't exist or can't be read, start with empty history
		return
	}
	defer rc.Close()

	data, err := io.ReadAll(rc)
	if err != nil {
		return
	}

	lines := strings.Split(string(data), "\n")
	// Only keep the last MaxHistorySize entries
	start := 0
	if len(lines) > MaxHistorySize {
		start = len(lines) - MaxHistorySize
	}
	for i := start; i < len(lines); i++ {
		line := strings.TrimRight(lines[i], "\r")
		if line != "" {
			s.history = append(s.history, line)
		}
	}
	// Mark all loaded entries as saved
	s.savedOffset = len(s.history)
}

// saveHistory appends only new history entries to the history file in VOS.
// It tracks savedOffset to avoid duplicates.
func (s *Shell) saveHistory() {
	if len(s.history) <= s.savedOffset {
		return
	}
	ctx := context.Background()
	histFile := s.getHistoryFilePath()
	newCommands := s.history[s.savedOffset:]
	content := strings.Join(newCommands, "\n") + "\n"

	// Read existing content first
	existing := ""
	rc, err := s.vos.Open(ctx, histFile)
	if err == nil {
		data, _ := io.ReadAll(rc)
		rc.Close()
		existing = string(data)
	}

	// Write combined content
	if err := s.vos.Write(ctx, histFile, strings.NewReader(existing+content)); err != nil {
		// Silently fail - history saving is not critical
		return
	}
	s.savedOffset = len(s.history)
}

// addToHistory adds a command to the history list and saves it.
func (s *Shell) addToHistory(cmd string) {
	// Skip empty commands
	if strings.TrimSpace(cmd) == "" {
		return
	}
	// Skip duplicate of the last command
	if len(s.history) > 0 && s.history[len(s.history)-1] == cmd {
		return
	}
	s.history = append(s.history, cmd)
	// Save to file
	s.saveHistory()
}

// History returns a copy of the command history.
func (s *Shell) History() []string {
	cp := make([]string, len(s.history))
	copy(cp, s.history)
	return cp
}

// ClearHistory clears the command history.
func (s *Shell) ClearHistory() {
	s.history = nil
}

// HistorySize returns the number of commands in history.
func (s *Shell) HistorySize() int {
	return len(s.history)
}

// -----------------------------------------------------------------------
// Profile environment loading
// -----------------------------------------------------------------------

// loadProfileEnv loads environment variables from:
//   - /etc/profile and /etc/profile.d/*.sh
//   - /run/profile and /run/profile.d/*.sh
// It silently skips if these files do not exist.
func (s *Shell) loadProfileEnv() {
	ctx := context.Background()

	// Load from /etc/profile and /etc/profile.d/
	s.loadProfileDir(ctx, "/etc")
	// Load from /run/profile and /run/profile.d/
	s.loadProfileDir(ctx, "/run")
}

// loadProfileDir loads profile files from a base directory (e.g., /etc, /run).
func (s *Shell) loadProfileDir(ctx context.Context, base string) {
	// Try to load {base}/profile
	s.loadProfileFile(ctx, base+"/profile")

	// Try to load all .sh files from {base}/profile.d/
	entries, err := s.vos.List(ctx, base+"/profile.d", ListOpts{})
	if err != nil {
		// Directory doesn't exist, skip
		return
	}
	for _, entry := range entries {
		if entry.IsDir {
			continue
		}
		if strings.HasSuffix(entry.Name, ".sh") {
			s.loadProfileFile(ctx, base+"/profile.d/"+entry.Name)
		}
	}
}

// loadProfileFile parses a shell profile file and sets environment variables.
// It supports the "export VAR=value" and "VAR=value" formats.
func (s *Shell) loadProfileFile(ctx context.Context, path string) {
	rc, err := s.vos.Open(ctx, path)
	if err != nil {
		// File doesn't exist or can't be read, skip
		return
	}
	defer rc.Close()

	data, err := io.ReadAll(rc)
	if err != nil {
		return
	}

	// Parse each line for export VAR=value or VAR=value
	lines := strings.Split(string(data), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		// Skip empty lines and comments
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// Parse export VAR=value or VAR=value
		varName, varValue := parseExportLine(line)
		if varName != "" {
			s.Env.Set(varName, varValue)
		}
	}
}

// parseExportLine parses a line like "export VAR=value" or "VAR=value".
// Returns (varName, varValue) or ("", "") if not a valid export line.
func parseExportLine(line string) (string, string) {
	// Remove "export " prefix if present
	if strings.HasPrefix(line, "export ") {
		line = strings.TrimPrefix(line, "export ")
	}

	// Find the first '='
	eqIdx := strings.Index(line, "=")
	if eqIdx <= 0 {
		return "", ""
	}

	varName := line[:eqIdx]
	varValue := line[eqIdx+1:]

	// Trim quotes from value
	varValue = strings.Trim(varValue, "\"'")

	return varName, varValue
}
