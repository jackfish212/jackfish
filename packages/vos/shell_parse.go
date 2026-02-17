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
	path   string
	append bool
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
