package vos

import (
	"context"
	"fmt"
	"io"
	"strings"
)

// hereDocInfo holds parsed here-document information.
type hereDocInfo struct {
	delimiter string
	content   string
	quoted    bool // if true, content is not variable-expanded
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
		env.Set("HOME", "/home/" + user)
	}
	// Set initial working directory to home directory
	env.Set("PWD", env.Get("HOME"))
	// Append ~/.bin to PATH
	home := env.Get("HOME")
	env.Set("PATH", env.Get("PATH")+":"+home+"/.bin")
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
		var candidate string
		if dir == "/" {
			candidate = "/" + cmd
		} else {
			candidate = dir + "/" + cmd
		}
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

// parseHereDoc extracts here-document content from command line.
// Returns (hereDoc info, command with redirection, full original line for content extraction).
func parseHereDoc(cmdLine string) (*hereDocInfo, string, string) {
	// Save original input
	originalCmdLine := cmdLine

	// Split by newline to find the first line (which contains the command and delimiter)
	lines := strings.SplitN(cmdLine, "\n", 2)
	firstLine := lines[0]

	// Find << in the first line (respecting quotes)
	var inSingle, inDouble bool
	hereDocIdx := -1

	for i := 0; i < len(firstLine); i++ {
		ch := firstLine[i]
		switch {
		case ch == '\'' && !inDouble:
			inSingle = !inSingle
		case ch == '"' && !inSingle:
			inDouble = !inDouble
		case ch == '<' && !inSingle && !inDouble:
			if i+1 < len(firstLine) && firstLine[i+1] == '<' {
				hereDocIdx = i
				break
			}
		}
	}

	if hereDocIdx == -1 {
		return nil, cmdLine, ""
	}

	// Extract command part before << (includes any redirection after the command)
	cmdPart := strings.TrimSpace(firstLine[:hereDocIdx])

	// Skip <<
	i := hereDocIdx + 2
	// Skip whitespace
	for i < len(firstLine) && (firstLine[i] == ' ' || firstLine[i] == '\t') {
		i++
	}
	if i >= len(firstLine) {
		return nil, cmdLine, ""
	}

	// Extract delimiter
	var delim string
	quoted := false
	if firstLine[i] == '\'' || firstLine[i] == '"' {
		quoteChar := firstLine[i]
		quoted = true
		start := i + 1
		for j := start; j < len(firstLine); j++ {
			if firstLine[j] == quoteChar {
				delim = firstLine[start:j]
				i = j + 1
				break
			}
		}
	} else {
		start := i
		for i < len(firstLine) && firstLine[i] != ' ' && firstLine[i] != '\t' {
			i++
		}
		delim = firstLine[start:i]
	}

	// Extract anything after the delimiter on the first line (e.g., output redirection)
	// Skip whitespace after delimiter
	for i < len(firstLine) && (firstLine[i] == ' ' || firstLine[i] == '\t') {
		i++
	}
	restOfFirstLine := ""
	if i < len(firstLine) {
		restOfFirstLine = strings.TrimSpace(firstLine[i:])
	}

	// Combine command part with rest of first line (includes redirection)
	cmdWithRedir := cmdPart
	if restOfFirstLine != "" {
		cmdWithRedir = cmdPart + " " + restOfFirstLine
	}

	return &hereDocInfo{
		delimiter: delim,
		quoted:    quoted,
	}, cmdWithRedir, originalCmdLine
}

// extractHereDocContent extracts the actual here-document content from the original input.
// It finds the delimiter on its own line and returns content before it.
func extractHereDocContent(fullLine string, delim string) (content string, remaining string, err string) {
	lines := strings.Split(fullLine, "\n")

	// Find the delimiter line (must be exactly the delimiter, optionally followed by whitespace)
	// Start from line 1 (skip the command line which contains << delimiter)
	for i := 1; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if trimmed == delim {
			// Found delimiter - content is lines before this (but after the first line)
			content = strings.Join(lines[1:i], "\n")
			if i+1 < len(lines) {
				remaining = strings.TrimSpace(strings.Join(lines[i+1:], "\n"))
			}
			return content, remaining, ""
		}
	}

	// Delimiter not found - this is an error
	return "", "", "here-document delimiter '" + delim + "' not found"
}

// Execute parses and runs a command line, supporting:
//   - Pipes: cmd1 | cmd2
//   - Logical AND: cmd1 && cmd2 (run cmd2 only if cmd1 succeeds)
//   - Logical OR: cmd1 || cmd2 (run cmd2 only if cmd1 fails)
//   - Command group: { cmd1; cmd2 } (run commands in sequence, share redirection)
//   - Output redirection: cmd > file, cmd >> file
//   - Here-document: cmd << EOF ... content ... EOF (content passed to stdin)
//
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

	// Parse here-document before splitting by pipe
	// Here-document must be in the final command segment
	var hereDoc *hereDocInfo
	var hereDocStdin io.Reader
	originalCmdLine := cmdLine

	// Check for here-document in the original command
	hereDoc, cmdLine, _ = parseHereDoc(cmdLine)
	if hereDoc != nil {
		// Extract here-document content from original input
		content, _, err := extractHereDocContent(originalCmdLine, hereDoc.delimiter)
		if err != "" {
			return &ExecResult{Output: err + "\n", Code: 1}
		}
		// Expand variables in content if not quoted
		if !hereDoc.quoted {
			content = s.expandEnvVars(content)
		}
		hereDoc.content = content
		// Add trailing newline to here-document content (standard bash behavior)
		if content != "" && !strings.HasSuffix(content, "\n") {
			content = content + "\n"
		}
		hereDocStdin = strings.NewReader(content)
		// cmdLine now already contains command with redirection from parseHereDoc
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
		cmdPart = strings.TrimSpace(cmdPart)
		// Handle 2>&1 after parsing other redirections
		if redir != nil {
			cmdPart, redir.stderrToStdout = parseStderrToStdout(cmdPart)
		}
		// Use here-doc stdin if present, otherwise use pipeInput (nil)
		stdin := hereDocStdin
		return s.executeSingle(ctx, cmdPart, stdin, redir)
	}

	// Multi-segment pipe: stream intermediate segments, buffer only the final segment.
	var pipeInput io.Reader = hereDocStdin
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

		// Handle 2>&1 after parsing other redirections
		if redir != nil {
			cmdPart, redir.stderrToStdout = parseStderrToStdout(cmdPart)
		}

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
