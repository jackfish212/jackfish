package vos

import (
	"testing"
	"time"
)

// TestPerm 验证用户使用权限类型的场景。
// 用户故事：用户需要设置文件或目录的访问权限，控制读、写、执行三种操作。
func TestPerm(t *testing.T) {
	tests := []struct {
		name      string
		userStory string
		perm      Perm
		read      bool
		write     bool
		exec      bool
		str       string
	}{
		{
			name:      "无权限",
			userStory: "用户设置文件为无权限状态",
			perm:      PermNone, read: false, write: false, exec: false, str: "---",
		},
		{
			name:      "只读权限",
			userStory: "用户设置文件为只读",
			perm:      PermRO, read: true, write: false, exec: false, str: "r--",
		},
		{
			name:      "读写权限",
			userStory: "用户设置文件为读写",
			perm:      PermRW, read: true, write: true, exec: false, str: "rw-",
		},
		{
			name:      "读执行权限",
			userStory: "用户设置文件为可读可执行",
			perm:      PermRX, read: true, write: false, exec: true, str: "r-x",
		},
		{
			name:      "完全权限",
			userStory: "用户设置文件为完全访问",
			perm:      PermRWX, read: true, write: true, exec: true, str: "rwx",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.perm.CanRead() != tt.read {
				t.Errorf("CanRead() = %v, want %v", tt.perm.CanRead(), tt.read)
			}
			if tt.perm.CanWrite() != tt.write {
				t.Errorf("CanWrite() = %v, want %v", tt.perm.CanWrite(), tt.write)
			}
			if tt.perm.CanExec() != tt.exec {
				t.Errorf("CanExec() = %v, want %v", tt.perm.CanExec(), tt.exec)
			}
			if tt.perm.String() != tt.str {
				t.Errorf("String() = %q, want %q", tt.perm.String(), tt.str)
			}
		})
	}
}

// TestEntryString 验证用户查看文件条目字符串表示的场景。
// 用户故事：用户查看文件列表时，每个文件条目应该显示类型、权限、名称等信息。
func TestEntryString(t *testing.T) {
	tests := []struct {
		name      string
		userStory string
		entry     Entry
		expected  string
	}{
		{
			name:      "普通文件",
			userStory: "用户查看普通文件的条目",
			entry:     Entry{Name: "file.txt", Perm: PermRO},
			expected:  "-r--  file.txt",
		},
		{
			name:      "目录",
			userStory: "用户查看目录的条目",
			entry:     Entry{Name: "dir", IsDir: true, Perm: PermRX},
			expected:  "dr-x  dir/",
		},
		{
			name:      "带类型的可执行文件",
			userStory: "用户查看带元数据类型的可执行文件",
			entry:     Entry{Name: "tool", Perm: PermRX, Meta: map[string]string{"kind": "tool"}},
			expected:  "-r-x [tool]  tool",
		},
		{
			name:      "带类型的目录",
			userStory: "用户查看带元数据类型的目录",
			entry:     Entry{Name: "tools", IsDir: true, Perm: PermRX, Meta: map[string]string{"kind": "mcp"}},
			expected:  "dr-x [mcp]  tools/",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.entry.String()
			if result != tt.expected {
				t.Errorf("String() = %q, want %q", result, tt.expected)
			}
		})
	}
}

// TestEntryWithModifiedTime 验证用户查看包含完整元数据的文件条目的场景。
// 用户故事：用户查看文件条目时，可以看到文件名、路径、大小、修改时间、MIME类型和元数据等完整信息。
func TestEntryWithModifiedTime(t *testing.T) {
	now := time.Now()
	entry := Entry{
		Name:     "test.txt",
		Path:     "/test.txt",
		Modified: now,
		Size:     1024,
		MimeType: "text/plain",
		Meta:     map[string]string{"key": "value"},
	}

	if entry.Name != "test.txt" {
		t.Errorf("Name mismatch")
	}
	if entry.Path != "/test.txt" {
		t.Errorf("Path mismatch")
	}
	if entry.Size != 1024 {
		t.Errorf("Size mismatch")
	}
	if entry.MimeType != "text/plain" {
		t.Errorf("MimeType mismatch")
	}
	if entry.Meta["key"] != "value" {
		t.Errorf("Meta mismatch")
	}
	if entry.Modified.IsZero() {
		t.Error("Modified time is zero")
	}
}
