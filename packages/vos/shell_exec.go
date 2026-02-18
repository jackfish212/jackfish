package vos

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
)

// execEnv builds the environment map for command execution.
// It includes standard shell variables plus any JF_* variables set by the application.
func (s *Shell) execEnv() map[string]string {
	env := map[string]string{
		"PWD":  s.Env.Get("PWD"),
		"PATH": s.Env.Get("PATH"),
		"USER": s.Env.Get("USER"),
		"HOME": s.Env.Get("HOME"),
	}
	// Include JF_* variables for channel context
	if jfChannel := s.Env.Get("JF_CHANNEL"); jfChannel != "" {
		env["JF_CHANNEL"] = jfChannel
	}
	if jfTo := s.Env.Get("JF_TO"); jfTo != "" {
		env["JF_TO"] = jfTo
	}
	return env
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
		ctx = WithEnv(ctx, s.execEnv())
		rc, execErr := s.vos.Exec(ctx, lsPath, []string{path}, nil)
		if execErr != nil {
			return nil, &ExecResult{Output: fmt.Sprintf("ls: %v\n", execErr), Code: 1}
		}
		return rc, nil
	}

	ctx = WithEnv(ctx, s.execEnv())
	rc, execErr := s.vos.Exec(ctx, path, cmdArgs, stdin)
	if execErr != nil {
		return nil, &ExecResult{Output: fmt.Sprintf("%s: %v\n", cmd, execErr), Code: 1}
	}
	return rc, nil
}

// executeSingle runs a single command (no pipes).
// If redir is not nil, command output is written to the specified file.
// Note: Since VOS Exec only returns stdout (no separate stderr), stderr redirections
// (2>, 2>>, 2>&1) are treated the same as stdout redirections.
func (s *Shell) executeSingle(ctx context.Context, cmdLine string, stdin io.Reader, redir *redirection) *ExecResult {
	slog.Debug("executeSingle called", "cmdLine", cmdLine, "hasRedir", redir != nil)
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
	// Filter out redirection tokens from args (>, >>, 2>, 2>>, &>, &>>, 2>&1 and their targets).
	cmdArgs := filterRedirectionArgs(args[1:])

	switch cmd {
	case "cd":
		return s.cmdCd(cmdArgs)
	case "pwd":
		return &ExecResult{Output: s.Env.Get("PWD") + "\n"}
	case "echo":
		result := s.cmdEcho(cmdArgs)
		if redir != nil {
			// Write output to file (for stderr redirections, treat same as stdout)
			return s.writeOutput(ctx, redir, result.Output)
		}
		return result
	case "env":
		return s.cmdEnv()
	case "history":
		return s.cmdHistory(cmdArgs)
	}

	path, err := s.resolveCommand(ctx, cmd)
	if err != nil {
		errMsg := err.Error() + "\n"
		if redir != nil {
			// Write error message to file (for stderr redirections, treat same as stdout)
			return s.writeOutput(ctx, redir, errMsg)
		}
		return &ExecResult{Output: errMsg, Code: 1}
	}

	// If resolved path is a directory, list it (ls <path>).
	if entry, statErr := s.vos.Stat(ctx, path); statErr == nil && entry.IsDir {
		lsPath, lsErr := s.resolveCommand(ctx, "ls")
		if lsErr != nil {
			return &ExecResult{Output: lsErr.Error() + "\n", Code: 1}
		}
		ctx = WithEnv(ctx, s.execEnv())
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

	ctx = WithEnv(ctx, s.execEnv())
	rc, execErr := s.vos.Exec(ctx, path, cmdArgs, stdin)
	if execErr != nil {
		errMsg := fmt.Sprintf("%s: %v\n", cmd, execErr)
		if redir != nil {
			// Write error message to file (for stderr redirections, treat same as stdout)
			return s.writeOutput(ctx, redir, errMsg)
		}
		return &ExecResult{Output: errMsg, Code: 1}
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
	slog.Debug("writeOutput", "path", targetPath, "output", output)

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
			// Handle 2>&1 after parsing other redirections
			if redir != nil {
				cmdPart, redir.stderrToStdout = parseStderrToStdout(cmdPart)
			}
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
	_ = afterBrace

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
