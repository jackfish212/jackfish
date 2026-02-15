package audit

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
)

// TestNewAudit 验证用户创建审计日志系统的场景。
// 用户故事：用户需要一个持久化的审计日志系统，用于记录系统事件。
func TestNewAudit(t *testing.T) {
	t.Run("创建新的审计数据库", func(t *testing.T) {
		// 用户故事：用户希望创建一个新的审计日志数据库文件
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "test.db")

		a, err := NewAudit(dbPath)
		if err != nil {
			t.Fatalf("NewAudit failed: %v", err)
		}
		defer a.Close()

		if a == nil {
			t.Fatal("Expected non-nil Audit")
		}
		if _, err := os.Stat(a.path); os.IsNotExist(err) {
			t.Fatalf("Database file does not exist: %s", a.path)
		}
	})

	t.Run("打开已存在的审计数据库", func(t *testing.T) {
		// 用户故事：用户希望打开之前创建的审计数据库
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "test.db")

		// Create initial database
		a1, err := NewAudit(dbPath)
		if err != nil {
			t.Fatalf("NewAudit failed: %v", err)
		}
		if err := a1.Close(); err != nil {
			t.Fatalf("Close failed: %v", err)
		}

		// Reopen
		a2, err := NewAudit(dbPath)
		if err != nil {
			t.Fatalf("NewAudit (reopen) failed: %v", err)
		}
		defer a2.Close()

		if a2 == nil {
			t.Fatal("Expected non-nil Audit")
		}
	})
}

// TestAudit_Close 验证用户关闭审计数据库的场景。
// 用户故事：用户在使用完审计系统后，希望正确关闭数据库连接。
func TestAudit_Close(t *testing.T) {
	t.Run("正常关闭数据库", func(t *testing.T) {
		// 用户故事：用户希望正常关闭审计数据库，释放资源。
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "test.db")

		a, err := NewAudit(dbPath)
		if err != nil {
			t.Fatalf("NewAudit failed: %v", err)
		}
		if err := a.Close(); err != nil {
			t.Fatalf("Close failed: %v", err)
		}

		// Verify database file exists
		if _, err := os.Stat(dbPath); os.IsNotExist(err) {
			t.Fatalf("Database file does not exist after close: %s", dbPath)
		}
	})

	t.Run("重复关闭不应该报错", func(t *testing.T) {
		// 用户故事：用户不小心多次调用 Close，不应该导致错误。
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "test.db")

		a, err := NewAudit(dbPath)
		if err != nil {
			t.Fatalf("NewAudit failed: %v", err)
		}
		if err := a.Close(); err != nil {
			t.Fatalf("Close failed: %v", err)
		}
		// Second close should not error
		if err := a.Close(); err != nil {
			t.Fatalf("Second Close failed: %v", err)
		}
	})
}

// TestAudit_Persistence 验证数据持久化的场景。
// 用户故事：用户希望关闭数据库后，数据仍然保存在文件中。
func TestAudit_Persistence(t *testing.T) {
	t.Run("命名空间持久化", func(t *testing.T) {
		// 用户故事：用户创建命名空间后关闭数据库，重新打开时命名空间仍然存在。
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "test.db")

		// First session: create namespace
		ctx := context.Background()
		a1, err := NewAudit(dbPath)
		if err != nil {
			t.Fatalf("NewAudit failed: %v", err)
		}

		err = a1.CreateNamespace(ctx, "system", RotationConfig{RetentionDays: 90})
		if err != nil {
			a1.Close()
			t.Fatalf("CreateNamespace failed: %v", err)
		}
		if err := a1.Close(); err != nil {
			t.Fatalf("Close failed: %v", err)
		}

		// Second session: verify namespace exists
		a2, err := NewAudit(dbPath)
		if err != nil {
			t.Fatalf("NewAudit (reopen) failed: %v", err)
		}
		defer a2.Close()

		namespaces, err := a2.ListNamespaces(ctx)
		if err != nil {
			t.Fatalf("ListNamespaces failed: %v", err)
		}
		if len(namespaces) != 1 {
			t.Fatalf("Expected 1 namespace, got %d", len(namespaces))
		}
		if namespaces[0].Name != "system" {
			t.Fatalf("Expected namespace name 'system', got %s", namespaces[0].Name)
		}
	})

	t.Run("审计记录持久化", func(t *testing.T) {
		// 用户故事：用户记录审计日志后关闭数据库，重新打开时记录仍然存在。
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "test.db")

		// First session: create namespace and log record
		ctx := context.Background()
		a1, err := NewAudit(dbPath)
		if err != nil {
			t.Fatalf("NewAudit failed: %v", err)
		}

		err = a1.CreateNamespace(ctx, "system", RotationConfig{RetentionDays: 90})
		if err != nil {
			a1.Close()
			t.Fatalf("CreateNamespace failed: %v", err)
		}

		eventID := EventID(uuid.New().String())
		err = a1.Log(ctx, "system", eventID, map[string]string{
			"action": "login",
			"user":   "john",
		})
		if err != nil {
			a1.Close()
			t.Fatalf("Log failed: %v", err)
		}

		if err := a1.Close(); err != nil {
			t.Fatalf("Close failed: %v", err)
		}

		// Second session: verify record exists
		a2, err := NewAudit(dbPath)
		if err != nil {
			t.Fatalf("NewAudit (reopen) failed: %v", err)
		}
		defer a2.Close()

		records, err := a2.Query(ctx, "system", QueryOpts{Limit: 10})
		if err != nil {
			t.Fatalf("Query failed: %v", err)
		}
		if len(records) != 1 {
			t.Fatalf("Expected 1 record, got %d", len(records))
		}
		if records[0].EventID != eventID {
			t.Fatalf("Expected eventID %s, got %s", eventID, records[0].EventID)
		}
		if records[0].Content["action"] != "login" {
			t.Fatalf("Expected action 'login', got %s", records[0].Content["action"])
		}
	})
}

// TestAudit_BasicLog 验证基本的日志记录功能。
// 用户故事：用户希望记录不同类型的审计事件。
func TestAudit_BasicLog(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")

	ctx := context.Background()
	a, err := NewAudit(dbPath)
	if err != nil {
		t.Fatalf("NewAudit failed: %v", err)
	}
	defer a.Close()

	// Create namespace
	err = a.CreateNamespace(ctx, "app", RotationConfig{RetentionDays: 30})
	if err != nil {
		t.Fatalf("CreateNamespace failed: %v", err)
	}

	// Log multiple events
	events := []struct {
		eventID  EventID
		namespace string
		content   map[string]string
	}{
		{EventID(uuid.New().String()), "app", map[string]string{"action": "login", "user": "alice", "ip": "192.168.1.1"}},
		{EventID(uuid.New().String()), "app", map[string]string{"action": "logout", "user": "alice"}},
		{EventID(uuid.New().String()), "app", map[string]string{"action": "create", "resource": "document", "user": "bob"}},
	}

	for _, e := range events {
		err := a.Log(ctx, e.namespace, e.eventID, e.content)
		if err != nil {
			t.Fatalf("Log failed: %v", err)
		}
	}

	// Query and verify
	records, err := a.Query(ctx, "app", QueryOpts{Limit: 10})
	if err != nil {
		t.Fatalf("Query failed: %v", err)
	}
	if len(records) != len(events) {
		t.Fatalf("Expected %d records, got %d", len(events), len(records))
	}
}

// TestAudit_Query 验证查询审计记录的场景。
// 用户故事：用户希望查看某个时间范围内的事件记录。
func TestAudit_Query(t *testing.T) {
	t.Run("按事件ID查询", func(t *testing.T) {
		// 用户故事：用户希望查询特定事件ID的所有记录。
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "test.db")

		ctx := context.Background()
		a, err := NewAudit(dbPath)
		if err != nil {
			t.Fatalf("NewAudit failed: %v", err)
		}
		defer a.Close()

		err = a.CreateNamespace(ctx, "app", RotationConfig{RetentionDays: 30})
		if err != nil {
			t.Fatalf("CreateNamespace failed: %v", err)
		}

		// Log records with same event ID
		eventID := EventID(uuid.New().String())
		a.Log(ctx, "app", eventID, map[string]string{"step": "1", "action": "start"})
		a.Log(ctx, "app", eventID, map[string]string{"step": "2", "action": "process"})
		a.Log(ctx, "app", eventID, map[string]string{"step": "3", "action": "complete"})

		// Query by event ID
		records, err := a.Query(ctx, "app", QueryOpts{EventID: &eventID})
		if err != nil {
			t.Fatalf("Query failed: %v", err)
		}
		if len(records) != 3 {
			t.Fatalf("Expected 3 records, got %d", len(records))
		}
	})

	t.Run("分页查询", func(t *testing.T) {
		// 用户故事：用户希望分页查看大量记录。
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "test.db")

		ctx := context.Background()
		a, err := NewAudit(dbPath)
		if err != nil {
			t.Fatalf("NewAudit failed: %v", err)
		}
		defer a.Close()

		err = a.CreateNamespace(ctx, "app", RotationConfig{RetentionDays: 30})
		if err != nil {
			t.Fatalf("CreateNamespace failed: %v", err)
		}

		// Log 25 records
		for i := 0; i < 25; i++ {
			eventID := EventID(uuid.New().String())
			err = a.Log(ctx, "app", eventID, map[string]string{"index": string(rune('0' + i))})
			if err != nil {
				t.Fatalf("Log failed: %v", err)
			}
		}

		// Query first page
		records1, err := a.Query(ctx, "app", QueryOpts{Limit: 10})
		if err != nil {
			t.Fatalf("Query failed: %v", err)
		}
		if len(records1) != 10 {
			t.Fatalf("Expected 10 records, got %d", len(records1))
		}

		// Query second page
		records2, err := a.Query(ctx, "app", QueryOpts{Limit: 10, Offset: 10})
		if err != nil {
			t.Fatalf("Query failed: %v", err)
		}
		if len(records2) != 10 {
			t.Fatalf("Expected 10 records, got %d", len(records2))
		}

		// Verify no overlap
		if records1[0].ID == records2[0].ID {
			t.Fatal("Records should not overlap")
		}
	})
}

// TestAudit_Search 验证全文搜索审计日志的场景。
// 用户故事：用户希望根据关键词搜索事件内容。
func TestAudit_Search(t *testing.T) {
	t.Run("关键词搜索", func(t *testing.T) {
		// 用户故事：用户希望搜索包含特定关键词的记录。
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "test.db")

		ctx := context.Background()
		a, err := NewAudit(dbPath)
		if err != nil {
			t.Fatalf("NewAudit failed: %v", err)
		}
		defer a.Close()

		err = a.CreateNamespace(ctx, "app", RotationConfig{RetentionDays: 30})
		if err != nil {
			t.Fatalf("CreateNamespace failed: %v", err)
		}

		// Log various records
		a.Log(ctx, "app", EventID(uuid.New().String()), map[string]string{"action": "login", "user": "alice"})
		a.Log(ctx, "app", EventID(uuid.New().String()), map[string]string{"action": "logout", "user": "bob"})
		a.Log(ctx, "app", EventID(uuid.New().String()), map[string]string{"action": "create", "resource": "document"})

		// Search for "login"
		results, err := a.Search(ctx, "app", "login", SearchOpts{Limit: 10})
		if err != nil {
			t.Fatalf("Search failed: %v", err)
		}
		if len(results) == 0 {
			t.Fatal("Expected search results for 'login'")
		}
		// Verify content contains the keyword
		found := false
		for _, r := range results {
			if r.Record.Content["action"] == "login" {
				found = true
				break
			}
		}
		if !found {
			t.Fatal("Search should find 'login' action")
		}
	})

	t.Run("相关性排序", func(t *testing.T) {
		// 用户故事：用户希望搜索结果按相关性排序。
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "test.db")

		ctx := context.Background()
		a, err := NewAudit(dbPath)
		if err != nil {
			t.Fatalf("NewAudit failed: %v", err)
		}
		defer a.Close()

		err = a.CreateNamespace(ctx, "app", RotationConfig{RetentionDays: 30})
		if err != nil {
			t.Fatalf("CreateNamespace failed: %v", err)
		}

		// Log records with "error" keyword
		a.Log(ctx, "app", EventID(uuid.New().String()), map[string]string{"action": "error", "message": "critical error occurred"})
		a.Log(ctx, "app", EventID(uuid.New().String()), map[string]string{"action": "warning", "message": "minor error issue"})
		a.Log(ctx, "app", EventID(uuid.New().String()), map[string]string{"action": "error", "message": "another error"})

		// Search for "error" with relevance sorting
		results, err := a.Search(ctx, "app", "error", SearchOpts{Limit: 10, OrderBy: "rank"})
		if err != nil {
			t.Fatalf("Search failed: %v", err)
		}
		if len(results) == 0 {
			t.Fatal("Expected search results for 'error'")
		}
		// First result should be most relevant (contains "error" in action field)
		if results[0].Record.Content["action"] != "error" {
			t.Fatalf("Expected first result to have action='error', got %s", results[0].Record.Content["action"])
		}
	})
}

// TestAudit_GetEvent 验证获取事件所有记录的场景。
// 用户故事：用户希望查看某个事件的所有相关记录。
func TestAudit_GetEvent(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")

	ctx := context.Background()
	a, err := NewAudit(dbPath)
	if err != nil {
		t.Fatalf("NewAudit failed: %v", err)
	}
	defer a.Close()

	err = a.CreateNamespace(ctx, "app", RotationConfig{RetentionDays: 30})
	if err != nil {
		t.Fatalf("CreateNamespace failed: %v", err)
	}

	// Log multiple records for same event
	eventID := EventID(uuid.New().String())
	a.Log(ctx, "app", eventID, map[string]string{"step": "1", "status": "start"})
	a.Log(ctx, "app", eventID, map[string]string{"step": "2", "status": "processing"})
	a.Log(ctx, "app", eventID, map[string]string{"step": "3", "status": "complete"})

	// Get all records for the event
	records, err := a.GetEvent(ctx, "app", eventID)
	if err != nil {
		t.Fatalf("GetEvent failed: %v", err)
	}
	if len(records) != 3 {
		t.Fatalf("Expected 3 records, got %d", len(records))
	}

	// Verify all have same event ID
	for _, r := range records {
		if r.EventID != eventID {
			t.Fatalf("Expected eventID %s, got %s", eventID, r.EventID)
		}
	}
}
