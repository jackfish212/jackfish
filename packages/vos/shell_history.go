package vos

import (
	"context"
	"io"
	"strings"
)

// -----------------------------------------------------------------------
// History support
// -----------------------------------------------------------------------

// MaxHistorySize is the maximum number of history entries to keep.
const MaxHistorySize = 1000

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
