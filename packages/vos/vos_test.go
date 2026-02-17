package vos

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"
)

// mockSearchableProvider is a test provider that supports search.
type mockSearchableProvider struct {
	mockProvider
	searchResults []SearchResult
}

func (m *mockSearchableProvider) Search(ctx context.Context, query string, opts SearchOpts) ([]SearchResult, error) {
	return m.searchResults, nil
}

// mockExecutableProvider is a test provider that supports execution.
type mockExecutableProvider struct {
	mockProvider
	execResult string
}

func (m *mockExecutableProvider) Stat(ctx context.Context, path string) (*Entry, error) {
	return &Entry{Name: m.name, Path: path, Perm: PermRX}, nil
}

func (m *mockExecutableProvider) Exec(ctx context.Context, path string, args []string, stdin io.Reader) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader(m.execResult)), nil
}

// mockReadableProvider is a test provider that supports reading.
type mockReadableProvider struct {
	mockProvider
	content string
}

func (m *mockReadableProvider) Stat(ctx context.Context, path string) (*Entry, error) {
	return &Entry{Name: m.name, Path: path, Perm: PermRO}, nil
}

func (m *mockReadableProvider) Open(ctx context.Context, path string) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader(m.content)), nil
}

// mockWritableProvider is a test provider that supports writing.
type mockWritableProvider struct {
	mockProvider
	written []string
}

func (m *mockWritableProvider) Stat(ctx context.Context, path string) (*Entry, error) {
	return &Entry{Name: m.name, Path: path, Perm: PermRW}, nil
}

func (m *mockWritableProvider) Write(ctx context.Context, path string, r io.Reader) error {
	data, _ := io.ReadAll(r)
	m.written = append(m.written, path+":"+string(data))
	return nil
}

// TestNewVirtualOS 验证用户创建虚拟操作系统的场景。
// 用户故事：用户想要创建一个新的虚拟操作系统实例，用来管理多个文件系统挂载点。
func TestNewVirtualOS(t *testing.T) {
	v := New()
	if v == nil {
		t.Fatal("New returned nil")
	}
	if v.mounts == nil {
		t.Error("mounts not initialized")
	}
}

// TestVirtualOSMountUnmount 验证用户挂载和卸载文件系统的场景。
// 用户故事：用户想要将一个文件系统挂载到指定路径，并在不再需要时将其卸载。
func TestVirtualOSMountUnmount(t *testing.T) {
	v := New()
	p := &mockProvider{name: "test"}

	err := v.Mount("/test", p)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	err = v.Unmount("/test")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// TestVirtualOSStat 验证用户查看文件或目录信息的场景。
// 用户故事：用户想要查看虚拟操作系统中某个路径的详细信息，包括是否为目录、名称等。
func TestVirtualOSStat(t *testing.T) {
	ctx := context.Background()
	v := New()

	// Mount a provider
	p := &mockProvider{name: "test"}
	v.Mount("/fs", p)

	tests := []struct {
		name       string
		userStory  string
		setup      func()
		path       string
		wantErr    error
		checkEntry func(*testing.T, *Entry)
	}{
		{
			name:      "查看提供者中的已存在条目",
			userStory: "用户查看挂载点下的文件",
			path:      "/fs/file.txt",
			checkEntry: func(t *testing.T, e *Entry) {
				if e.Name != "test" {
					t.Errorf("Name = %q, want test", e.Name)
				}
			},
		},
		{
			name:      "虚拟目录有子挂载点",
			userStory: "用户查看包含子挂载点的目录",
			path:      "/fs",
			checkEntry: func(t *testing.T, e *Entry) {
				if !e.IsDir {
					t.Error("should be a dir")
				}
			},
		},
		{
			name:      "根目录作为虚拟目录",
			userStory: "用户查看根目录",
			path:      "/",
			checkEntry: func(t *testing.T, e *Entry) {
				if !e.IsDir {
					t.Error("root should be a dir")
				}
			},
		},
		{
			name:      "路径不存在",
			userStory: "用户查看一个不存在的路径",
			path:      "/nonexistent",
			wantErr:   ErrNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.setup != nil {
				tt.setup()
			}
			entry, err := v.Stat(ctx, tt.path)
			if tt.wantErr != nil {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr.Error()) {
					t.Errorf("got error %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tt.checkEntry != nil {
				tt.checkEntry(t, entry)
			}
		})
	}
}

// TestVirtualOSList 验证用户列出目录内容的场景。
// 用户故事：用户想要查看某个目录下有哪些文件和子挂载点。
func TestVirtualOSList(t *testing.T) {
	ctx := context.Background()
	v := New()

	// Use mockMemFS for more realistic testing
	mem := newMockMemFS(PermRW)
	mem.files["file1.txt"] = []byte("data1")
	mem.files["file2.txt"] = []byte("data2")
	v.Mount("/mem", mem)

	// Add another mount under /mem
	v.Mount("/mem/sub", &mockProvider{name: "sub"})

	t.Run("列出根目录显示挂载点", func(t *testing.T) {
		entries, err := v.List(ctx, "/", ListOpts{})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(entries) < 1 {
			t.Errorf("got %d entries, want at least 1", len(entries))
		}
	})

	t.Run("列出已挂载的提供者", func(t *testing.T) {
		entries, err := v.List(ctx, "/mem", ListOpts{})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		// Should have file1.txt, file2.txt, and sub mount
		if len(entries) < 3 {
			t.Errorf("got %d entries, want at least 3", len(entries))
		}
	})

	t.Run("列出不存在的目录", func(t *testing.T) {
		_, err := v.List(ctx, "/nonexistent", ListOpts{})
		if err == nil || !strings.Contains(err.Error(), ErrNotFound.Error()) {
			t.Errorf("got error %v, want %v", err, ErrNotFound)
		}
	})
}

// TestVirtualOSOpen 验证用户打开并读取文件内容的场景。
// 用户故事：用户想要读取虚拟操作系统中某个文件的内容。
func TestVirtualOSOpen(t *testing.T) {
	ctx := context.Background()
	v := New()

	p := &mockReadableProvider{
		mockProvider: mockProvider{name: "test"},
		content:      "hello world",
	}
	v.Mount("/readable", p)

	t.Run("打开可读文件", func(t *testing.T) {
		rc, err := v.Open(ctx, "/readable/file.txt")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		defer rc.Close()
		content, _ := io.ReadAll(rc)
		if string(content) != "hello world" {
			t.Errorf("content = %q, want %q", string(content), "hello world")
		}
	})

	t.Run("打开不存在的文件", func(t *testing.T) {
		_, err := v.Open(ctx, "/nonexistent/file.txt")
		if err == nil || !strings.Contains(err.Error(), ErrNotFound.Error()) {
			t.Errorf("got error %v, want %v", err, ErrNotFound)
		}
	})

	t.Run("打开不可读的提供者", func(t *testing.T) {
		v.Mount("/nonreadable", &mockProvider{name: "nr"})
		_, err := v.Open(ctx, "/nonreadable/file.txt")
		if err == nil || !strings.Contains(err.Error(), ErrNotReadable.Error()) {
			t.Errorf("got error %v, want %v", err, ErrNotReadable)
		}
	})
}

// TestVirtualOSWrite 验证用户写入文件内容的场景。
// 用户故事：用户想要在虚拟操作系统中创建新文件或更新已有文件的内容。
func TestVirtualOSWrite(t *testing.T) {
	ctx := context.Background()
	v := New()

	p := &mockWritableProvider{
		mockProvider: mockProvider{name: "test"},
		written:      []string{},
	}
	v.Mount("/writable", p)

	t.Run("写入可写的提供者", func(t *testing.T) {
		content := strings.NewReader("test content")
		err := v.Write(ctx, "/writable/file.txt", content)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(p.written) != 1 {
			t.Errorf("got %d writes, want 1", len(p.written))
		}
	})

	t.Run("写入不存在的挂载点", func(t *testing.T) {
		content := strings.NewReader("content")
		err := v.Write(ctx, "/nonexistent/file.txt", content)
		if err == nil || !strings.Contains(err.Error(), ErrNotFound.Error()) {
			t.Errorf("got error %v, want %v", err, ErrNotFound)
		}
	})

	t.Run("写入不可写的提供者", func(t *testing.T) {
		v.Mount("/nonwritable", &mockProvider{name: "nw"})
		content := strings.NewReader("content")
		err := v.Write(ctx, "/nonwritable/file.txt", content)
		if err == nil || !strings.Contains(err.Error(), ErrNotWritable.Error()) {
			t.Errorf("got error %v, want %v", err, ErrNotWritable)
		}
	})
}

// TestVirtualOSExec 验证用户执行可执行程序的场景。
// 用户故事：用户想要在虚拟操作系统中执行某个程序或命令，并获取其输出结果。
func TestVirtualOSExec(t *testing.T) {
	ctx := context.Background()
	v := New()

	p := &mockExecutableProvider{
		mockProvider: mockProvider{name: "test"},
		execResult:   "execution result",
	}
	v.Mount("/executable", p)

	t.Run("执行可执行程序", func(t *testing.T) {
		rc, err := v.Exec(ctx, "/executable/tool", []string{"--arg", "value"}, nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		defer rc.Close()
		content, _ := io.ReadAll(rc)
		if string(content) != "execution result" {
			t.Errorf("output = %q, want %q", string(content), "execution result")
		}
	})

	t.Run("执行不存在的程序", func(t *testing.T) {
		_, err := v.Exec(ctx, "/nonexistent/tool", nil, nil)
		if err == nil || !strings.Contains(err.Error(), ErrNotFound.Error()) {
			t.Errorf("got error %v, want %v", err, ErrNotFound)
		}
	})

	t.Run("执行不可执行的提供者", func(t *testing.T) {
		v.Mount("/nonexecutable", &mockProvider{name: "ne"})
		_, err := v.Exec(ctx, "/nonexecutable/tool", nil, nil)
		if err == nil || !strings.Contains(err.Error(), ErrNotExecutable.Error()) {
			t.Errorf("got error %v, want %v", err, ErrNotExecutable)
		}
	})
}

// TestVirtualOSSearch 验证用户搜索文件的场景。
// 用户故事：用户想要在虚拟操作系统中根据关键词搜索文件，可以在所有挂载点中或限定范围内搜索。
func TestVirtualOSSearch(t *testing.T) {
	ctx := context.Background()
	v := New()

	p1 := &mockSearchableProvider{
		mockProvider: mockProvider{name: "p1"},
		searchResults: []SearchResult{
			{Entry: Entry{Name: "result1", Path: "result1"}, Score: 0.9},
		},
	}
	p2 := &mockSearchableProvider{
		mockProvider: mockProvider{name: "p2"},
		searchResults: []SearchResult{
			{Entry: Entry{Name: "result2", Path: "result2"}, Score: 0.7},
		},
	}

	v.Mount("/search1", p1)
	v.Mount("/search2", p2)
	v.Mount("/nonsearchable", &mockProvider{})

	t.Run("跨所有挂载点搜索", func(t *testing.T) {
		results, err := v.Search(ctx, "test", SearchOpts{})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(results) != 2 {
			t.Errorf("got %d results, want 2", len(results))
		}
		// Should be sorted by score descending
		if results[0].Score < results[1].Score {
			t.Error("results not sorted by score")
		}
	})

	t.Run("在限定范围内搜索", func(t *testing.T) {
		results, err := v.Search(ctx, "test", SearchOpts{Scope: "/search1"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(results) != 1 {
			t.Errorf("got %d results, want 1", len(results))
		}
	})

	t.Run("限制搜索结果数量", func(t *testing.T) {
		results, err := v.Search(ctx, "test", SearchOpts{MaxResults: 1})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(results) != 1 {
			t.Errorf("got %d results, want 1", len(results))
		}
	})
}

// TestVirtualOSShell 验证用户创建Shell交互环境的场景。
// 用户故事：用户想要为虚拟操作系统创建一个Shell接口，用来执行命令行操作。
func TestVirtualOSShell(t *testing.T) {
	v := New()
	s := v.Shell("root")
	if s == nil {
		t.Fatal("Shell returned nil")
	}
	if s.vos != v {
		t.Error("shell not bound to v")
	}
}

// TestVirtualOSPathRewriting 验证用户访问深层嵌套路径时路径重写的场景。
// 用户故事：用户访问挂载点下的深层嵌套路径时，系统应该正确传递完整路径给提供者。
func TestVirtualOSPathRewriting(t *testing.T) {
	ctx := context.Background()
	v := New()

	p := &mockProvider{name: "test"}
	v.Mount("/mnt/path", p)

	// Stat should rewrite the path to be absolute
	entry, err := v.Stat(ctx, "/mnt/path/file")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if entry.Path != "/mnt/path/file" {
		t.Errorf("path = %q, want /mnt/path/file", entry.Path)
	}
}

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
		expected string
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
