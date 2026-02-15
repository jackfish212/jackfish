package audit

import (
	"fmt"
)

// initSchema initializes the database schema.
func (a *Audit) initSchema() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	// Create master namespace table
	masterTable := `
	CREATE TABLE IF NOT EXISTS audit_namespaces (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT UNIQUE NOT NULL,
		table_name TEXT UNIQUE NOT NULL,
		created_at INTEGER NOT NULL,
		retention_days INTEGER NOT NULL
	);`

	if _, err := a.db.Exec(masterTable); err != nil {
		return fmt.Errorf("create master table: %w", err)
	}

	// Create index on namespace name
	if _, err := a.db.Exec(`
	CREATE INDEX IF NOT EXISTS idx_audit_namespaces_name
		ON audit_namespaces(name)
	`); err != nil {
		return fmt.Errorf("create name index: %w", err)
	}

	return nil
}

// createNamespaceTable creates an audit table for a namespace.
// Note: caller must hold a.mu.Lock()
func (a *Audit) createNamespaceTable(tableName string) error {
	// Do NOT lock here - caller already holds the lock

	// Create audit table
	auditTable := fmt.Sprintf(`
	CREATE TABLE IF NOT EXISTS %s (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		event_id TEXT NOT NULL,
		date TEXT NOT NULL,
		time TEXT NOT NULL,
		content TEXT NOT NULL,
		created_at INTEGER NOT NULL
	)`, tableName)

	if _, err := a.db.Exec(auditTable); err != nil {
		return fmt.Errorf("create audit table: %w", err)
	}

	// Create FTS5 table for full-text search
	ftsTable := fmt.Sprintf(`
	CREATE VIRTUAL TABLE IF NOT EXISTS %s_fts USING fts5(
		content,
		content=%s
	)`, tableName, tableName)

	if _, err := a.db.Exec(ftsTable); err != nil {
		return fmt.Errorf("create fts table: %w", err)
	}

	// Create triggers to keep FTS in sync
	triggerInsert := fmt.Sprintf(`
	CREATE TRIGGER IF NOT EXISTS %s_ai AFTER INSERT ON %s BEGIN
		INSERT INTO %s_fts(rowid, content) VALUES (new.id, new.content);
	END`, tableName, tableName, tableName)

	if _, err := a.db.Exec(triggerInsert); err != nil {
		return fmt.Errorf("create insert trigger: %w", err)
	}

	triggerDelete := fmt.Sprintf(`
	CREATE TRIGGER IF NOT EXISTS %s_ad AFTER DELETE ON %s BEGIN
		DELETE FROM %s_fts WHERE rowid = old.id;
	END`, tableName, tableName, tableName)

	if _, err := a.db.Exec(triggerDelete); err != nil {
		return fmt.Errorf("create delete trigger: %w", err)
	}

	// Create indexes
	indexEventID := fmt.Sprintf(`
	CREATE INDEX IF NOT EXISTS idx_%s_event_id ON %s(event_id)
	`, tableName, tableName)
	if _, err := a.db.Exec(indexEventID); err != nil {
		return fmt.Errorf("create event_id index: %w", err)
	}

	indexDate := fmt.Sprintf(`
	CREATE INDEX IF NOT EXISTS idx_%s_date ON %s(date)
	`, tableName, tableName)
	if _, err := a.db.Exec(indexDate); err != nil {
		return fmt.Errorf("create date index: %w", err)
	}

	indexDateTime := fmt.Sprintf(`
	CREATE INDEX IF NOT EXISTS idx_%s_date_time ON %s(date, time)
	`, tableName, tableName)
	if _, err := a.db.Exec(indexDateTime); err != nil {
		return fmt.Errorf("create date_time index: %w", err)
	}

	return nil
}

// dropNamespaceTable drops an audit table for a namespace.
// Note: caller must hold a.mu.Lock()
func (a *Audit) dropNamespaceTable(tableName string) error {
	// Do NOT lock here - caller already holds the lock

	// Drop FTS table first (due to triggers)
	ftsDrop := fmt.Sprintf("DROP TABLE IF EXISTS %s_fts", tableName)
	if _, err := a.db.Exec(ftsDrop); err != nil {
		return fmt.Errorf("drop fts table: %w", err)
	}

	// Drop audit table
	tableDrop := fmt.Sprintf("DROP TABLE IF EXISTS %s", tableName)
	if _, err := a.db.Exec(tableDrop); err != nil {
		return fmt.Errorf("drop audit table: %w", err)
	}

	return nil
}

// getNamespaceTableName returns the table name for a namespace.
func (a *Audit) getNamespaceTableName(namespace string) string {
	return "audit_" + namespace
}
