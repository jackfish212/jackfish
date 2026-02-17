package vos

import "strings"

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
	path             string
	append           bool
	isStderr         bool // 2> or 2>>
	isCombined       bool // &> or &>>
	stderrToStdout   bool // 2>&1
}

// filterRedirectionArgs removes redirection tokens and their targets from args.
func filterRedirectionArgs(args []string) []string {
	var result []string
	for i := 0; i < len(args); i++ {
		// Skip all redirection operators and their targets
		if args[i] == ">" || args[i] == ">>" || args[i] == "2>" || args[i] == "2>>" || args[i] == "&>" || args[i] == "&>>" {
			i++ // skip target
			continue
		}
		// Skip 2>&1 (no target)
		if args[i] == "2>&1" {
			continue
		}
		result = append(result, args[i])
	}
	return result
}

// parseRedirection parses output redirection (>, >>, 2>, 2>>, &>, &>>) from command line.
// Returns (redirection info, remaining command line).
// Note: 2>&1 is handled separately via parseStderrToStdout.
func parseRedirection(s string) (*redirection, string) {
	var redir redirection
	var inSingle, inDouble bool
	var operatorPos int // position of the redirection operator

	for i := 0; i < len(s); i++ {
		ch := s[i]
		switch {
		case ch == '\'' && !inDouble:
			inSingle = !inSingle
		case ch == '"' && !inSingle:
			inDouble = !inDouble
		case ch == '>' && !inSingle && !inDouble:
			operatorPos = i
			// Check for &>> (combined append)
			if i+1 < len(s) && s[i+1] == '&' {
				if i+2 < len(s) && s[i+2] == '>' {
					redir.append = true
					redir.isCombined = true
					i += 2 // skip &>
					goto parsePath
				}
			}
			// Check for &> (combined overwrite)
			if i+1 < len(s) && s[i+1] == '&' {
				redir.isCombined = true
				i++ // skip &
				goto parsePath
			}
			// Check for >> (append)
			if i+1 < len(s) && s[i+1] == '>' {
				redir.append = true
				i++ // skip second >
				goto parsePath
			}
			// Regular > (overwrite)
			goto parsePath
		case ch == '2' && !inSingle && !inDouble:
			// Check for 2>> (stderr append)
			if i+1 < len(s) && s[i+1] == '>' {
				operatorPos = i
				if i+2 < len(s) && s[i+2] == '>' {
					redir.append = true
					redir.isStderr = true
					i += 2 // skip >>
					goto parsePath
				}
				// 2> (stderr overwrite)
				redir.isStderr = true
				i++ // skip >
				goto parsePath
			}
			// Not 2> or 2>>, continue
		}
		continue

	parsePath:
		// Get the file path after the operator
		i++
		// Skip whitespace
		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		if i >= len(s) {
			return nil, s[:operatorPos]
		}
		// Extract file path (until whitespace or end)
		start := i
		for i < len(s) && s[i] != ' ' && s[i] != '\t' {
			i++
		}
		redir.path = s[start:i]
		// Return command part and redirect info (use operatorPos, not start)
		cmdPart := strings.TrimSpace(s[:operatorPos])
		return &redir, cmdPart
	}
	return nil, s
}

// parseStderrToStdout checks if the command ends with 2>&1 and sets the flag.
// Returns (modified command line, has stderr to stdout).
func parseStderrToStdout(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if strings.HasSuffix(s, "2>&1") {
		cmdPart := strings.TrimSpace(s[:len(s)-4])
		return cmdPart, true
	}
	return s, false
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
