package audit

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// CreateNamespace creates a new namespace with the given rotation config.
func (a *Audit) CreateNamespace(ctx context.Context, name string, config RotationConfig) error {
	// Check if namespace already exists
	var existingName string
	err := a.db.QueryRowContext(ctx, "SELECT name FROM audit_namespaces WHERE name = ?", name).Scan(&existingName)
	if err == nil {
		return fmt.Errorf("%w: %s", ErrAlreadyExists, name)
	} else if err != sql.ErrNoRows {
		return fmt.Errorf("check namespace: %w", err)
	}

	// Get table name
	tableName := a.getNamespaceTableName(name)

	// Create namespace table first (outside transaction)
	if err := a.createNamespaceTable(tableName); err != nil {
		return err
	}

	// Now insert into master table in a transaction
	a.mu.Lock()
	defer a.mu.Unlock()

	// Start transaction
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback()

	// Insert into master table
	now := time.Now().Unix()
	_, err = tx.ExecContext(ctx, `
		INSERT INTO audit_namespaces (name, table_name, created_at, retention_days)
		VALUES (?, ?, ?, ?)
	`, name, tableName, now, config.RetentionDays)
	if err != nil {
		return fmt.Errorf("insert namespace: %w", err)
	}

	return tx.Commit()
}

// ListNamespaces returns all registered namespaces.
func (a *Audit) ListNamespaces(ctx context.Context) ([]Namespace, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()

	rows, err := a.db.QueryContext(ctx, `
		SELECT name, table_name, created_at, retention_days
		FROM audit_namespaces
		ORDER BY name
	`)
	if err != nil {
		return nil, fmt.Errorf("query namespaces: %w", err)
	}
	defer rows.Close()

	var namespaces []Namespace
	for rows.Next() {
		var ns Namespace
		var createdAt int64
		if err := rows.Scan(&ns.Name, &ns.TableName, &createdAt, &ns.RetentionDays); err != nil {
			return nil, fmt.Errorf("scan namespace: %w", err)
		}
		ns.CreatedAt = time.Unix(createdAt, 0)
		namespaces = append(namespaces, ns)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate namespaces: %w", err)
	}

	return namespaces, nil
}

// DropNamespace deletes a namespace and its table.
func (a *Audit) DropNamespace(ctx context.Context, name string) error {
	// Get table name first
	var tableName string
	err := a.db.QueryRowContext(ctx, "SELECT table_name FROM audit_namespaces WHERE name = ?", name).Scan(&tableName)
	if err == sql.ErrNoRows {
		return fmt.Errorf("%w: %s", ErrNotFound, name)
	} else if err != nil {
		return fmt.Errorf("get namespace table: %w", err)
	}

	// Drop namespace table first (outside transaction)
	if err := a.dropNamespaceTable(tableName); err != nil {
		return err
	}

	// Now delete from master table in a transaction
	a.mu.Lock()
	defer a.mu.Unlock()

	// Start transaction
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback()

	// Delete from master table
	_, err = tx.ExecContext(ctx, "DELETE FROM audit_namespaces WHERE name = ?", name)
	if err != nil {
		return fmt.Errorf("delete namespace: %w", err)
	}

	return tx.Commit()
}
