package audit

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// Query retrieves audit records by filters.
func (a *Audit) Query(ctx context.Context, namespace string, opts QueryOpts) ([]Record, error) {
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

	// Build query
	query := fmt.Sprintf("SELECT id, event_id, date, time, content, created_at FROM %s", tableName)
	var where []string
	var args []interface{}

	if opts.EventID != nil {
		where = append(where, "event_id = ?")
		args = append(args, string(*opts.EventID))
	}

	if opts.StartDate != nil {
		where = append(where, "date >= ?")
		args = append(args, *opts.StartDate)
	}

	if opts.EndDate != nil {
		where = append(where, "date <= ?")
		args = append(args, *opts.EndDate)
	}

	if opts.StartTime != nil {
		where = append(where, "time >= ?")
		args = append(args, *opts.StartTime)
	}

	if opts.EndTime != nil {
		where = append(where, "time <= ?")
		args = append(args, *opts.EndTime)
	}

	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}

	query += " ORDER BY created_at DESC"

	if opts.Limit > 0 {
		query += " LIMIT ?"
		args = append(args, opts.Limit)

		if opts.Offset > 0 {
			query += " OFFSET ?"
			args = append(args, opts.Offset)
		}
	}

	// Execute query
	rows, err := a.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrQueryFailed, err)
	}
	defer rows.Close()

	var records []Record
	for rows.Next() {
		var r Record
		var contentStr string
		var createdAt int64

		if err := rows.Scan(&r.ID, &r.EventID, &r.Date, &r.Time, &contentStr, &createdAt); err != nil {
			return nil, fmt.Errorf("scan record: %w", err)
		}

		r.Content = parseContentSimple(contentStr)
		r.CreatedAt = time.Unix(createdAt, 0)
		records = append(records, r)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate records: %w", err)
	}

	return records, nil
}

// GetEvent retrieves all records for a specific event_id.
func (a *Audit) GetEvent(ctx context.Context, namespace string, eventID EventID) ([]Record, error) {
	opts := QueryOpts{
		EventID: &eventID,
		Limit:   1000, // Reasonable limit for event records
	}
	return a.Query(ctx, namespace, opts)
}
