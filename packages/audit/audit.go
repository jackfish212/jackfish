package audit

import (
	"database/sql"
	"fmt"
	"sync"

	_ "modernc.org/sqlite"
)

// Audit is the main audit log system (singleton).
type Audit struct {
	db   *sql.DB
	mu   sync.RWMutex
	path string
}

// NewAudit creates or opens an audit database.
func NewAudit(dbPath string) (*Audit, error) {
	// Open with WAL mode for better concurrency
	dsn := dbPath + "?_journal=WAL&_timeout=5000&_fk=true"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	// Set pragmas for better concurrency
	if _, err := db.Exec("PRAGMA synchronous=NORMAL"); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("set sync pragma: %w", err)
	}
	if _, err := db.Exec("PRAGMA busy_timeout=5000"); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("set busy_timeout pragma: %w", err)
	}

	a := &Audit{
		db:   db,
		path: dbPath,
	}

	// Initialize database schema
	if err := a.initSchema(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("init schema: %w", err)
	}

	return a, nil
}

// Close closes the database connection.
func (a *Audit) Close() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.db == nil {
		return nil // Already closed
	}

	err := a.db.Close()
	a.db = nil
	return err
}
