package audit

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// Search performs full-text search on audit content.
func (a *Audit) Search(ctx context.Context, namespace string, query string, opts SearchOpts) ([]SearchResult, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()

	// Get table name
	var tableName string
	err := a.db.QueryRowContext(ctx, "SELECT table_name FROM audit_namespaces WHERE name = ?", namespace).Scan(&tableName)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("%w: namespace %s", ErrNotFound, namespace)
	} else if err != nil {
		return nil, fmt.Errorf("get namespace table: %w", err)
	}

	ftsTable := tableName + "_fts"

	// Build FTS5 search query
	searchQuery := fmt.Sprintf(`
		SELECT r.id, r.event_id, r.date, r.time, r.content, r.created_at, s.rank
		FROM %s s
		JOIN %s r ON s.rowid = r.id
		WHERE %s MATCH ?
	`, ftsTable, tableName, ftsTable)

	// Add ordering
	switch opts.OrderBy {
	case "rank":
		searchQuery += " ORDER BY s.rank"
	case "date":
		searchQuery += " ORDER BY r.created_at DESC"
	default:
		searchQuery += " ORDER BY s.rank"
	}

	// Add limit and offset
	if opts.Limit > 0 {
		searchQuery += " LIMIT ?"
		if opts.Offset > 0 {
			searchQuery += " OFFSET ?"
		}
	}

	// Build arguments
	args := []interface{}{query}
	if opts.Limit > 0 {
		args = append(args, opts.Limit)
		if opts.Offset > 0 {
			args = append(args, opts.Offset)
		}
	}

	// Execute query
	rows, err := a.db.QueryContext(ctx, searchQuery, args...)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrSearchFailed, err)
	}
	defer rows.Close()

	var results []SearchResult
	for rows.Next() {
		var r SearchResult
		var contentStr string
		var createdAt int64

		if err := rows.Scan(&r.Record.ID, &r.Record.EventID, &r.Record.Date, &r.Record.Time, &contentStr, &createdAt, &r.Rank); err != nil {
			return nil, fmt.Errorf("scan result: %w", err)
		}

		r.Record.Content = parseContentSimple(contentStr)
		r.Record.CreatedAt = time.Unix(createdAt, 0)
		r.Snippet = generateSnippet(contentStr, query)
		results = append(results, r)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate results: %w", err)
	}

	return results, nil
}

// generateSnippet creates a snippet around the matched term.
func generateSnippet(content, query string) string {
	// Simple snippet: find query term and return surrounding context
	queryLower := strings.ToLower(query)
	contentLower := strings.ToLower(content)

	idx := strings.Index(contentLower, queryLower)
	if idx == -1 {
		// No match found, return first 100 chars
		if len(content) > 100 {
			return content[:97] + "..."
		}
		return content
	}

	// Get 50 chars before and after
	start := idx - 50
	if start < 0 {
		start = 0
	}
	end := idx + len(query) + 50
	if end > len(content) {
		end = len(content)
	}

	snippet := content[start:end]
	if start > 0 {
		snippet = "..." + snippet
	}
	if end < len(content) {
		snippet = snippet + "..."
	}

	return snippet
}
