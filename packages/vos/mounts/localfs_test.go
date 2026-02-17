package mounts

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackfish212/jackfish/vos/types"
)

// TestNewLocalFS 验证用户创建本地文件系统提供者的场景。
// 用户故事：用户想要将本地文件系统的一个目录挂载到虚拟操作系统中，以便在统一的环境中访问本地文件。
func TestNewLocalFS(t *testing.T) {
	fs := NewLocalFS("/tmp", types.PermRO)
	// filepath.Clean converts to platform-specific separators
	wantRoot := filepath.Clean("/tmp")
	if fs.root != wantRoot {
		t.Errorf("root = %q, want %q", fs.root, wantRoot)
	}
	if fs.perm != types.PermRO {
		t.Errorf("perm = %v, want %v", fs.perm, types.PermRO)
	}
}

// TestLocalFSHostPath 验证用户将虚拟路径映射到主机路径的场景。
// 用户故事：用户在虚拟文件系统中操作文件时，系统需要将虚拟路径正确转换为主机文件系统的实际路径。
func TestLocalFSHostPath(t *testing.T) {
	tests := []struct {
		name      string
		userStory string
		root      string
		vosPath   string
		wantPath  string
	}{
		{
			name:      "空路径返回根目录",
			userStory: "用户使用空路径访问时，应该返回根目录",
			root:      "/base",
			vosPath:   "",
			wantPath:  "/base",
		},
		{
			name:      "简单文件路径",
			userStory: "用户访问根目录下的文件",
			root:      "/base",
			vosPath:   "file.txt",
			wantPath:  filepath.Join("/base", "file.txt"),
		},
		{
			name:      "嵌套路径",
			userStory: "用户访问子目录中的文件",
			root:      "/base",
			vosPath:   "dir/file.txt",
			wantPath:  filepath.Join("/base", "dir", "file.txt"),
		},
		{
			name:      "Windows系统上的Unix风格路径",
			userStory: "Windows用户使用Unix风格的路径访问文件",
			root:      "C:/base",
			vosPath:   "sub/file",
			// filepath.Clean converts "C:/base" to "C:\base" on Windows
			wantPath:  filepath.Clean("C:/base/sub/file"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fs := NewLocalFS(tt.root, types.PermRO)
			result := fs.hostPath(tt.vosPath)
			// Normalize both paths for comparison
			wantNormalized := filepath.Clean(tt.wantPath)
			if result != wantNormalized {
				t.Errorf("hostPath(%q) = %q, want %q", tt.vosPath, result, wantNormalized)
			}
		})
	}
}

// TestLocalFSStat 验证用户查看文件或目录详细信息的场景。
// 用户故事：用户想要查看某个文件的详细信息，如文件大小、权限、修改时间等，或者确认某个路径是否存在。
func TestLocalFSStat(t *testing.T) {
	ctx := context.Background()
	tempDir := t.TempDir()

	// Create test files and dirs
	testFile := filepath.Join(tempDir, "test.txt")
	if err := os.WriteFile(testFile, []byte("content"), 0o644); err != nil {
		t.Fatal(err)
	}
	testDir := filepath.Join(tempDir, "subdir")
	if err := os.Mkdir(testDir, 0o755); err != nil {
		t.Fatal(err)
	}

	fs := NewLocalFS(tempDir, types.PermRO)

	tests := []struct {
		name        string
		userStory   string
		setup       func() error
		path        string
		wantErr     error
		checkEntry  func(*testing.T, *types.Entry)
	}{
		{
			name:      "查看已存在的文件",
			userStory: "用户查看一个已存在文件的详细信息",
			path:      "test.txt",
			checkEntry: func(t *testing.T, e *types.Entry) {
				if e.Name != "test.txt" {
					t.Errorf("Name = %q, want test.txt", e.Name)
				}
				if e.IsDir {
					t.Error("file should not be a dir")
				}
				if e.Size != 7 {
					t.Errorf("Size = %d, want 7", e.Size)
				}
			},
		},
		{
			name:      "查看已存在的目录",
			userStory: "用户查看一个已存在目录的详细信息",
			path:      "subdir",
			checkEntry: func(t *testing.T, e *types.Entry) {
				if !e.IsDir {
					t.Error("should be a dir")
				}
				if !e.Perm.CanExec() {
					t.Error("dirs with RO perm should have exec bit")
				}
			},
		},
		{
			name:      "查看不存在的文件",
			userStory: "用户尝试查看一个不存在的文件",
			path:      "nonexistent",
			wantErr:   types.ErrNotFound,
		},
		{
			name:      "查看根目录",
			userStory: "用户查看根目录的详细信息",
			path:      "",
			checkEntry: func(t *testing.T, e *types.Entry) {
				if !e.IsDir {
					t.Error("root should be a dir")
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entry, err := fs.Stat(ctx, tt.path)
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

// TestLocalFSList 验证用户列出目录内容的场景。
// 用户故事：用户想要查看某个目录下有哪些文件和子目录，方便浏览和管理文件。
func TestLocalFSList(t *testing.T) {
	ctx := context.Background()
	tempDir := t.TempDir()

	// Create test structure
	os.WriteFile(filepath.Join(tempDir, "file1.txt"), []byte("data1"), 0o644)
	os.WriteFile(filepath.Join(tempDir, "file2.txt"), []byte("data2"), 0o644)
	os.Mkdir(filepath.Join(tempDir, "dir1"), 0o755)
	os.Mkdir(filepath.Join(tempDir, "dir2"), 0o755)
	os.WriteFile(filepath.Join(tempDir, "dir1", "nested.txt"), []byte("nested"), 0o644)

	fs := NewLocalFS(tempDir, types.PermRO)

	tests := []struct {
		name       string
		userStory  string
		path       string
		wantErr    error
		wantCount  int
		checkNames []string
	}{
		{
			name:       "列出根目录",
			userStory:  "用户查看根目录下有哪些文件和目录",
			path:       "",
			wantCount:  4,
			checkNames: []string{"file1.txt", "file2.txt", "dir1", "dir2"},
		},
		{
			name:       "列出子目录",
			userStory:  "用户查看子目录下有哪些文件",
			path:       "dir1",
			wantCount:  1,
			checkNames: []string{"nested.txt"},
		},
		{
			name:      "列出不存在的目录",
			userStory: "用户尝试列出一个不存在的目录",
			path:      "nonexistent",
			wantErr:   types.ErrNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entries, err := fs.List(ctx, tt.path, types.ListOpts{})
			if tt.wantErr != nil {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr.Error()) {
					t.Errorf("got error %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(entries) != tt.wantCount {
				t.Errorf("got %d entries, want %d", len(entries), tt.wantCount)
			}
			if len(tt.checkNames) > 0 {
				nameMap := make(map[string]bool)
				for _, e := range entries {
					nameMap[e.Name] = true
				}
				for _, want := range tt.checkNames {
					if !nameMap[want] {
						t.Errorf("expected entry %q not found", want)
					}
				}
			}
		})
	}
}

// TestLocalFSOpen 验证用户打开并读取文件内容的场景。
// 用户故事：用户想要读取某个文件的内容，系统需要根据权限检查是否允许读取。
func TestLocalFSOpen(t *testing.T) {
	ctx := context.Background()
	tempDir := t.TempDir()

	testFile := filepath.Join(tempDir, "readable.txt")
	os.WriteFile(testFile, []byte("hello world"), 0o644)

	t.Run("用户读取有权限的文件", func(t *testing.T) {
		fs := NewLocalFS(tempDir, types.PermRO)
		rc, err := fs.Open(ctx, "readable.txt")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		defer rc.Close()
		content, _ := io.ReadAll(rc)
		if string(content) != "hello world" {
			t.Errorf("content = %q, want %q", string(content), "hello world")
		}
	})

	t.Run("用户读取没有权限的文件", func(t *testing.T) {
		fs := NewLocalFS(tempDir, types.PermNone)
		_, err := fs.Open(ctx, "readable.txt")
		if err == nil || !strings.Contains(err.Error(), types.ErrNotReadable.Error()) {
			t.Errorf("got error %v, want %v", err, types.ErrNotReadable)
		}
	})

	t.Run("用户读取不存在的文件", func(t *testing.T) {
		fs := NewLocalFS(tempDir, types.PermRO)
		_, err := fs.Open(ctx, "nonexistent.txt")
		if err == nil {
			t.Error("expected error for nonexistent file")
		}
		// os.Open returns a system error, not types.ErrNotFound
	})
}

// TestLocalFSWrite 验证用户写入文件内容的场景。
// 用户故事：用户想要创建新文件或更新已有文件的内容，系统需要根据权限检查是否允许写入。
func TestLocalFSWrite(t *testing.T) {
	ctx := context.Background()
	tempDir := t.TempDir()

	t.Run("用户写入有权限的文件", func(t *testing.T) {
		fs := NewLocalFS(tempDir, types.PermRW)
		content := strings.NewReader("test content")
		err := fs.Write(ctx, "newfile.txt", content)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// Verify file exists
		data, err := os.ReadFile(filepath.Join(tempDir, "newfile.txt"))
		if err != nil {
			t.Fatalf("failed to read written file: %v", err)
		}
		if string(data) != "test content" {
			t.Errorf("content = %q, want %q", string(data), "test content")
		}
	})

	t.Run("用户写入没有权限的文件", func(t *testing.T) {
		fs := NewLocalFS(tempDir, types.PermRO)
		content := strings.NewReader("content")
		err := fs.Write(ctx, "file.txt", content)
		if err == nil || !strings.Contains(err.Error(), types.ErrNotWritable.Error()) {
			t.Errorf("got error %v, want %v", err, types.ErrNotWritable)
		}
	})

	t.Run("用户写入时自动创建嵌套目录", func(t *testing.T) {
		fs := NewLocalFS(tempDir, types.PermRW)
		content := strings.NewReader("nested content")
		err := fs.Write(ctx, "a/b/c/file.txt", content)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// Verify file exists
		data, _ := os.ReadFile(filepath.Join(tempDir, "a", "b", "c", "file.txt"))
		if string(data) != "nested content" {
			t.Errorf("content mismatch")
		}
	})

	t.Run("用户覆盖已存在的文件", func(t *testing.T) {
		existingFile := filepath.Join(tempDir, "overwrite.txt")
		os.WriteFile(existingFile, []byte("old"), 0o644)

		fs := NewLocalFS(tempDir, types.PermRW)
		content := strings.NewReader("new")
		err := fs.Write(ctx, "overwrite.txt", content)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		data, _ := os.ReadFile(existingFile)
		if string(data) != "new" {
			t.Errorf("content = %q, want %q", string(data), "new")
		}
	})
}

// TestLocalFSSearch 验证用户搜索文件的场景。
// 用户故事：用户想要根据关键词搜索文件，快速找到包含特定内容的文件或符合特定模式的文件名。
func TestLocalFSSearch(t *testing.T) {
	ctx := context.Background()
	tempDir := t.TempDir()

	// Create test files
	os.WriteFile(filepath.Join(tempDir, "README.md"), []byte("readme content"), 0o644)
	os.WriteFile(filepath.Join(tempDir, "main.go"), []byte("package main"), 0o644)
	os.WriteFile(filepath.Join(tempDir, "utils.go"), []byte("package utils"), 0o644)
	subdir := filepath.Join(tempDir, "src")
	os.Mkdir(subdir, 0o755)
	os.WriteFile(filepath.Join(subdir, "helper.go"), []byte("helper code"), 0o644)

	fs := NewLocalFS(tempDir, types.PermRO)

	tests := []struct {
		name       string
		userStory  string
		query      string
		wantCount  int
		checkNames []string
	}{
		{
			name:       "搜索Go文件",
			userStory:  "用户搜索所有Go源代码文件",
			query:      ".go",
			wantCount:  3,
			checkNames: []string{"main.go", "utils.go", "helper.go"},
		},
		{
			name:       "搜索readme文件",
			userStory:  "用户搜索包含readme的文件",
			query:      "readme",
			wantCount:  1,
			checkNames: []string{"README.md"},
		},
		{
			name:      "没有匹配结果",
			userStory: "用户搜索一个不存在的关键词",
			query:     "nonexistent",
			wantCount: 0,
		},
		{
			name:       "大小写不敏感搜索",
			userStory:  "用户使用大写搜索小写命名的文件",
			query:      "README",
			wantCount:  1,
			checkNames: []string{"README.md"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			results, err := fs.Search(ctx, tt.query, types.SearchOpts{})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(results) != tt.wantCount {
				t.Errorf("got %d results, want %d", len(results), tt.wantCount)
			}
			if len(tt.checkNames) > 0 {
				nameMap := make(map[string]bool)
				for _, r := range results {
					nameMap[r.Entry.Name] = true
				}
				for _, want := range tt.checkNames {
					if !nameMap[want] {
						t.Errorf("expected result %q not found", want)
					}
				}
			}
		})
	}
}

// TestLocalFSSearchMaxResults 验证用户限制搜索结果数量的场景。
// 用户故事：用户只想要查看搜索结果的前N个结果，避免返回过多数据。
func TestLocalFSSearchMaxResults(t *testing.T) {
	ctx := context.Background()
	tempDir := t.TempDir()

	// Create many files
	for i := 0; i < 10; i++ {
		os.WriteFile(filepath.Join(tempDir, "file"+string(rune('0'+i))+".txt"), []byte("data"), 0o644)
	}

	fs := NewLocalFS(tempDir, types.PermRO)

	results, err := fs.Search(ctx, "file", types.SearchOpts{MaxResults: 3})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 3 {
		t.Errorf("got %d results, want 3", len(results))
	}
}

// TestLocalFSPermissions 验证用户设置文件系统权限的场景。
// 用户故事：用户想要控制对文件系统的访问权限，限制或允许读取、写入和执行操作。
func TestLocalFSPermissions(t *testing.T) {
	tests := []struct {
		name      string
		userStory string
		perm      types.Perm
		wantRead  bool
		wantWrite bool
		wantExec  bool
	}{
		{
			name:      "只读权限",
			userStory: "用户设置文件系统为只读模式",
			perm:      types.PermRO, wantRead: true, wantWrite: false, wantExec: false,
		},
		{
			name:      "读写权限",
			userStory: "用户设置文件系统为读写模式",
			perm:      types.PermRW, wantRead: true, wantWrite: true, wantExec: false,
		},
		{
			name:      "读执行权限",
			userStory: "用户设置文件系统为可读可执行模式",
			perm:      types.PermRX, wantRead: true, wantWrite: false, wantExec: true,
		},
		{
			name:      "完全权限",
			userStory: "用户设置文件系统为完全访问模式",
			perm:      types.PermRWX, wantRead: true, wantWrite: true, wantExec: true,
		},
		{
			name:      "无权限",
			userStory: "用户设置文件系统为无权限模式",
			perm:      types.PermNone, wantRead: false, wantWrite: false, wantExec: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.perm.CanRead() != tt.wantRead {
				t.Errorf("CanRead() = %v, want %v", tt.perm.CanRead(), tt.wantRead)
			}
			if tt.perm.CanWrite() != tt.wantWrite {
				t.Errorf("CanWrite() = %v, want %v", tt.perm.CanWrite(), tt.wantWrite)
			}
			if tt.perm.CanExec() != tt.wantExec {
				t.Errorf("CanExec() = %v, want %v", tt.perm.CanExec(), tt.wantExec)
			}
		})
	}
}
