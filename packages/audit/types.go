package audit

import (
	"time"
)

// EventID is a UUID that groups related audit records together.
type EventID string

// RotationConfig defines the retention policy for a namespace.
type RotationConfig struct {
	RetentionDays int // Days to keep records (e.g., 90)
}

// Record represents a single audit log entry.
type Record struct {
	ID        int64             // Auto-increment ID
	EventID   EventID           // Grouping ID
	Date      string            // YYYY-MM-DD
	Time      string            // HH:MM:SS
	Content   map[string]string // Parsed key-value pairs
	CreatedAt time.Time         // Full timestamp
}

// Namespace represents an audit namespace.
type Namespace struct {
	Name          string    // Namespace name
	TableName     string    // Underlying table name
	CreatedAt     time.Time // Creation time
	RetentionDays int       // Retention period in days
}

// QueryOpts specifies filters for querying audit records.
type QueryOpts struct {
	EventID   *EventID // Filter by event_id
	StartDate *string   // Filter by date range (YYYY-MM-DD)
	EndDate   *string
	StartTime *string   // Filter by time range (HH:MM:SS)
	EndTime   *string
	Limit     int // Max results (0 = unlimited)
	Offset    int // Pagination offset
}

// SearchOpts specifies options for full-text search.
type SearchOpts struct {
	Limit   int    // Max results
	Offset  int    // Pagination offset
	OrderBy string // "rank" (relevance) or "date"
}

// SearchResult represents a search hit.
type SearchResult struct {
	Record  Record
	Snippet string  // Text snippet around match
	Rank    float64 // FTS5 relevance score
}
