package audit

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Log writes an audit record to the specified namespace.
// Records with the same event_id are grouped together.
func (a *Audit) Log(ctx context.Context, namespace string, eventID EventID, content map[string]string) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if eventID == "" {
		return fmt.Errorf("%w: event_id cannot be empty", ErrInvalidEventID)
	}

	if len(content) == 0 {
		return fmt.Errorf("%w: content cannot be empty", ErrInvalidContent)
	}

	// Get table name
	var tableName string
	err := a.db.QueryRowContext(ctx, "SELECT table_name FROM audit_namespaces WHERE name = ?", namespace).Scan(&tableName)
	if err == sql.ErrNoRows {
		return fmt.Errorf("%w: namespace %s", ErrNotFound, namespace)
	} else if err != nil {
		return fmt.Errorf("get namespace table: %w", err)
	}

	// Format content as key=value string
	contentStr := formatContent(content)

	// Get current date/time
	now := time.Now()
	date := now.Format("2006-01-02")
	tm := now.Format("15:04:05")
	createdAt := now.Unix()

	// Insert record
	_, err = a.db.ExecContext(ctx, fmt.Sprintf(`
		INSERT INTO %s (event_id, date, time, content, created_at)
		VALUES (?, ?, ?, ?, ?)
	`, tableName), eventID, date, tm, contentStr, createdAt)
	if err != nil {
		return fmt.Errorf("insert record: %w", err)
	}

	return nil
}

// formatContent converts map to "key=value" string.
func formatContent(content map[string]string) string {
	// Sort keys for consistent output
	keys := make([]string, 0, len(content))
	for k := range content {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var parts []string
	for _, k := range keys {
		v := strings.ReplaceAll(content[k], `\`, `\\`)
		v = strings.ReplaceAll(v, `=`, `\=`)
		v = strings.ReplaceAll(v, ` `, `\ `)
		parts = append(parts, k+"="+v)
	}
	return strings.Join(parts, " ")
}

// parseContentSimple parses simple "key=value" string (no spaces in values).
func parseContentSimple(content string) map[string]string {
	result := make(map[string]string)
	parts := strings.Split(content, " ")
	for _, part := range parts {
		kv := strings.SplitN(part, "=", 2)
		if len(kv) == 2 {
			result[kv[0]] = kv[1]
		}
	}
	return result
}
