package vos

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"
)

// Shell provides a command-line interface to VOS operations.
// It parses human-readable command strings and dispatches them to VOS
// methods, supporting built-in commands, path-based execution, and pipes.
//
// Built-in commands:
//
//	ls [path]                   — list entries
//	read|cat <path>             — read file content
//	write <path> [content]      — write content (inline or from pipe)
//	stat <path>                 — show entry metadata
//	search|grep <query> [opts]  — cross-mount search
//	mount                       — list all mount points
//	cd [path]                   — change working directory
//	pwd                         — print working directory
//
// Any other first token is treated as a path to execute. If the resolved
// entry has the exec permission bit, it is run; otherwise an error is
// returned.
//
// Pipes:
//
//	read /tmp/data.txt | /bin/tool process
type Shell struct {
	vos *VirtualOS
	cwd string
}

// NewShell creates a Shell bound to a VOS instance, starting at "/".
func NewShell(v *VirtualOS) *Shell {
	return &Shell{vos: v, cwd: "/"}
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
	case "ls":
		result := s.cmdLs(ctx, cmdArgs)
		return io.NopCloser(strings.NewReader(result.Output)), nil
	case "read", "cat":
		rc, errResult := s.cmdReadStream(ctx, cmdArgs)
		if errResult != nil {
			return nil, errResult
		}
		return rc, nil
	case "write":
		result := s.cmdWrite(ctx, cmdArgs, stdin)
		return io.NopCloser(strings.NewReader(result.Output)), nil
	case "stat":
		result := s.cmdStat(ctx, cmdArgs)
		return io.NopCloser(strings.NewReader(result.Output)), nil
	case "search", "grep":
		result := s.cmdSearch(ctx, cmdArgs)
		return io.NopCloser(strings.NewReader(result.Output)), nil
	case "mount":
		result := s.cmdMount()
		return io.NopCloser(strings.NewReader(result.Output)), nil
	case "cd":
		result := s.cmdCd(cmdArgs)
		return io.NopCloser(strings.NewReader(result.Output)), nil
	case "pwd":
		result := &ExecResult{Output: s.cwd + "\n"}
		return io.NopCloser(strings.NewReader(result.Output)), nil
	default:
		// Treat as path to execute.
		rc, errResult := s.cmdExecStream(ctx, cmd, cmdArgs, stdin)
		if errResult != nil {
			return nil, errResult
		}
		return rc, nil
	}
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
	case "ls":
		return s.cmdLs(ctx, cmdArgs)
	case "read", "cat":
		return s.cmdRead(ctx, cmdArgs)
	case "write":
		return s.cmdWrite(ctx, cmdArgs, stdin)
	case "stat":
		return s.cmdStat(ctx, cmdArgs)
	case "search", "grep":
		return s.cmdSearch(ctx, cmdArgs)
	case "mount":
		return s.cmdMount()
	case "cd":
		return s.cmdCd(cmdArgs)
	case "pwd":
		return &ExecResult{Output: s.cwd + "\n"}
	default:
		// Treat as path to execute.
		return s.cmdExec(ctx, cmd, cmdArgs, stdin)
	}
}

// -----------------------------------------------------------------------
// Built-in commands
// -----------------------------------------------------------------------

func (s *Shell) cmdLs(ctx context.Context, args []string) *ExecResult {
	target := s.cwd
	if len(args) > 0 {
		target = s.absPath(args[0])
	}

	entries, err := s.vos.List(ctx, target, ListOpts{})
	if err != nil {
		return &ExecResult{Output: fmt.Sprintf("ls: %v\n", err), Code: 1}
	}

	var buf strings.Builder
	for _, e := range entries {
		buf.WriteString(e.String())
		buf.WriteByte('\n')
	}
	return &ExecResult{Output: buf.String()}
}

func (s *Shell) cmdRead(ctx context.Context, args []string) *ExecResult {
	if len(args) == 0 {
		return &ExecResult{Output: "read: missing path\n", Code: 1}
	}

	target := s.absPath(args[0])

	rc, err := s.vos.Open(ctx, target)
	if err != nil {
		return &ExecResult{Output: fmt.Sprintf("read: %v\n", err), Code: 1}
	}
	defer rc.Close()

	var buf bytes.Buffer
	io.Copy(&buf, rc)
	return &ExecResult{Output: buf.String()}
}

func (s *Shell) cmdWrite(ctx context.Context, args []string, stdin io.Reader) *ExecResult {
	if len(args) == 0 {
		return &ExecResult{Output: "write: missing path\n", Code: 1}
	}

	target := s.absPath(args[0])

	var r io.Reader
	if len(args) > 1 {
		// Inline content: write /path content here
		content := strings.Join(args[1:], " ")
		r = strings.NewReader(content)
	} else if stdin != nil {
		r = stdin
	} else {
		return &ExecResult{Output: "write: no content (provide inline or via pipe)\n", Code: 1}
	}

	if err := s.vos.Write(ctx, target, r); err != nil {
		return &ExecResult{Output: fmt.Sprintf("write: %v\n", err), Code: 1}
	}
	return &ExecResult{Output: fmt.Sprintf("wrote: %s\n", target)}
}

func (s *Shell) cmdStat(ctx context.Context, args []string) *ExecResult {
	if len(args) == 0 {
		return &ExecResult{Output: "stat: missing path\n", Code: 1}
	}

	target := s.absPath(args[0])

	entry, err := s.vos.Stat(ctx, target)
	if err != nil {
		return &ExecResult{Output: fmt.Sprintf("stat: %v\n", err), Code: 1}
	}

	var buf strings.Builder
	fmt.Fprintf(&buf, "  Name: %s\n", entry.Name)
	fmt.Fprintf(&buf, "  Path: %s\n", entry.Path)
	fmt.Fprintf(&buf, "  Dir:  %v\n", entry.IsDir)
	fmt.Fprintf(&buf, "  Perm: %s\n", entry.Perm)
	if entry.Size > 0 {
		fmt.Fprintf(&buf, "  Size: %d\n", entry.Size)
	}
	if entry.MimeType != "" {
		fmt.Fprintf(&buf, "  Type: %s\n", entry.MimeType)
	}
	if !entry.Modified.IsZero() {
		fmt.Fprintf(&buf, "  Mod:  %s\n", entry.Modified.Format("2006-01-02 15:04:05"))
	}
	for k, v := range entry.Meta {
		fmt.Fprintf(&buf, "  %s: %s\n", k, v)
	}
	return &ExecResult{Output: buf.String()}
}

func (s *Shell) cmdSearch(ctx context.Context, args []string) *ExecResult {
	if len(args) == 0 {
		return &ExecResult{Output: "search: missing query\n", Code: 1}
	}

	opts := SearchOpts{MaxResults: 20}
	query := args[0]

	// Parse optional flags.
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--scope":
			if i+1 < len(args) {
				i++
				opts.Scope = s.absPath(args[i])
			}
		case "--max":
			if i+1 < len(args) {
				i++
				fmt.Sscanf(args[i], "%d", &opts.MaxResults)
			}
		}
	}

	results, err := s.vos.Search(ctx, query, opts)
	if err != nil {
		return &ExecResult{Output: fmt.Sprintf("search: %v\n", err), Code: 1}
	}

	if len(results) == 0 {
		return &ExecResult{Output: "no results\n"}
	}

	var buf strings.Builder
	for _, r := range results {
		if r.Snippet != "" {
			fmt.Fprintf(&buf, "%s  %s\n", r.Entry.Path, r.Snippet)
		} else {
			fmt.Fprintf(&buf, "%s\n", r.Entry.Path)
		}
	}
	return &ExecResult{Output: buf.String()}
}

func (s *Shell) cmdMount() *ExecResult {
	paths := s.vos.MountTable().All()
	if len(paths) == 0 {
		return &ExecResult{Output: "(no mounts)\n"}
	}
	var buf strings.Builder
	for _, p := range paths {
		fmt.Fprintf(&buf, "  %s\n", p)
	}
	return &ExecResult{Output: buf.String()}
}

func (s *Shell) cmdCd(args []string) *ExecResult {
	if len(args) == 0 {
		s.cwd = "/"
		return &ExecResult{}
	}
	s.cwd = s.absPath(args[0])
	return &ExecResult{}
}

// cmdExec handles execution of arbitrary paths. If -h or --help is among
// the arguments, it reads the entry (returning help text) instead of
// executing it.
func (s *Shell) cmdExec(ctx context.Context, cmdPath string, args []string, stdin io.Reader) *ExecResult {
	target := s.absPath(cmdPath)

	// -h / --help → read the entry for help text.
	for _, a := range args {
		if a == "-h" || a == "--help" {
			rc, err := s.vos.Open(ctx, target)
			if err != nil {
				return &ExecResult{Output: fmt.Sprintf("%s: %v\n", cmdPath, err), Code: 1}
			}
			defer rc.Close()
			var buf bytes.Buffer
			io.Copy(&buf, rc)
			return &ExecResult{Output: buf.String()}
		}
	}

	// Check if path is a directory → fall back to ls.
	if entry, err := s.vos.Stat(ctx, target); err == nil && entry.IsDir {
		return s.cmdLs(ctx, []string{target})
	}

	rc, err := s.vos.Exec(ctx, target, args, stdin)
	if err != nil {
		return &ExecResult{Output: fmt.Sprintf("%s: %v\n", cmdPath, err), Code: 1}
	}
	defer rc.Close()

	var buf bytes.Buffer
	io.Copy(&buf, rc)
	return &ExecResult{Output: buf.String()}
}

// cmdExecStream handles execution of arbitrary paths without buffering.
// Returns the raw io.ReadCloser from vos.Exec() for streaming.
func (s *Shell) cmdExecStream(ctx context.Context, cmdPath string, args []string, stdin io.Reader) (io.ReadCloser, *ExecResult) {
	target := s.absPath(cmdPath)

	// -h / --help → read the entry for help text.
	for _, a := range args {
		if a == "-h" || a == "--help" {
			rc, err := s.vos.Open(ctx, target)
			if err != nil {
				return nil, &ExecResult{Output: fmt.Sprintf("%s: %v\n", cmdPath, err), Code: 1}
			}
			return rc, nil
		}
	}

	// Check if path is a directory → fall back to ls (buffered).
	if entry, err := s.vos.Stat(ctx, target); err == nil && entry.IsDir {
		result := s.cmdLs(ctx, []string{target})
		return io.NopCloser(strings.NewReader(result.Output)), nil
	}

	rc, err := s.vos.Exec(ctx, target, args, stdin)
	if err != nil {
		return nil, &ExecResult{Output: fmt.Sprintf("%s: %v\n", cmdPath, err), Code: 1}
	}
	return rc, nil
}

// cmdReadStream handles read/cat commands without buffering.
// Returns the raw io.ReadCloser from vos.Open() for streaming.
func (s *Shell) cmdReadStream(ctx context.Context, args []string) (io.ReadCloser, *ExecResult) {
	if len(args) == 0 {
		return nil, &ExecResult{Output: "read: missing path\n", Code: 1}
	}

	target := s.absPath(args[0])

	rc, err := s.vos.Open(ctx, target)
	if err != nil {
		return nil, &ExecResult{Output: fmt.Sprintf("read: %v\n", err), Code: 1}
	}
	return rc, nil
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
