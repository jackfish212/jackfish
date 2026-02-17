package vos

import "strings"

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
