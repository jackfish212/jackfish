package audit

import (
	"context"
	"fmt"
	"time"
)

// CheckRotation checks all namespaces and deletes old records based on retention_days.
func (a *Audit) CheckRotation(ctx context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	// Get all namespaces
	rows, err := a.db.QueryContext(ctx, `
		SELECT name, table_name, retention_days
		FROM audit_namespaces
	`)
	if err != nil {
		return fmt.Errorf("query namespaces: %w", err)
	}
	defer rows.Close()

	var toRotate []struct {
		name          string
		tableName     string
		retentionDays int
	}

	for rows.Next() {
		var ns struct {
			name          string
			tableName     string
			retentionDays int
		}
		if err := rows.Scan(&ns.name, &ns.tableName, &ns.retentionDays); err != nil {
			return fmt.Errorf("scan namespace: %w", err)
		}
		toRotate = append(toRotate, ns)
	}

	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate namespaces: %w", err)
	}

	// Delete old records for each namespace
	cutoffDate := time.Now().AddDate(0, 0, -1) // Placeholder, will calculate per namespace
	for _, ns := range toRotate {
		cutoffDate = time.Now().AddDate(0, 0, -ns.retentionDays)
		cutoffDateStr := cutoffDate.Format("2006-01-02")

		// Delete old records using date index
		deleteQuery := fmt.Sprintf("DELETE FROM %s WHERE date < ?", ns.tableName)
		result, err := a.db.ExecContext(ctx, deleteQuery, cutoffDateStr)
		if err != nil {
			return fmt.Errorf("delete old records from %s: %w", ns.name, err)
		}

		rowsAffected, _ := result.RowsAffected()
		if rowsAffected > 0 {
			// Log or track deletion (optional)
		}
	}

	return nil
}
