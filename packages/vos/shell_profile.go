package vos

import (
	"context"
	"io"
	"log/slog"
	"strings"
)

// -----------------------------------------------------------------------
// Profile environment loading
// -----------------------------------------------------------------------

// loadProfileEnv loads environment variables from:
//   - /etc/profile and /etc/profile.d/*.sh
//   - /run/profile and /run/profile.d/*.sh
//
// It silently skips if these files do not exist.
func (s *Shell) loadProfileEnv() {
	ctx := context.Background()

	// Load from /etc/profile and /etc/profile.d/
	s.loadProfileDir(ctx, "/etc")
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
		slog.Debug("shell: failed to open profile file", "path", path, "error", err)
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
			slog.Debug("shell: loaded profile variable", "varName", varName, "varValue", varValue)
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
