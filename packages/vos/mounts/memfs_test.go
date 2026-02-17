package mounts

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/jackfish212/jackfish/vos/types"
)

// TestNewMemFS 验证用户创建内存文件系统的场景。
// 用户故事：用户需要在程序中创建一个临时存储空间，用于保存运行时的数据。
// 这个内存文件系统就像一个虚拟的文件夹，可以读写文件，但数据只保存在内存中。
func TestNewMemFS(t *testing.T) {
	// 用户创建了一个有读写权限的内存文件系统
	fs := NewMemFS(types.PermRW)
	if fs == nil {
		t.Fatal("创建内存文件系统失败")
	}
	// 用户希望确保这个文件系统有正确的默认权限
	if fs.perm != types.PermRW {
		t.Errorf("权限设置错误，期望 %v，实际 %v", types.PermRW, fs.perm)
	}
	// 用户期望文件存储已被初始化
	if fs.files == nil {
		t.Error("文件存储未初始化")
	}
}

// TestMemFSAddFile 验证用户向内存系统添加文件的场景。
// 用户故事：用户有一个文本内容需要保存，并且希望指定谁能读取这个文件。
func TestMemFSAddFile(t *testing.T) {
	fs := NewMemFS(types.PermRW)
	content := []byte("hello world")

	// 用户添加一个只读文件，内容是"hello world"
	fs.AddFile("test.txt", content, types.PermRO)

	fs.mu.RLock()
	defer fs.mu.RUnlock()

	if len(fs.files) != 1 {
		t.Fatalf("期望1个文件，实际 %d", len(fs.files))
	}

	f, ok := fs.files["test.txt"]
	if !ok {
		t.Fatal("文件未在存储中找到")
	}

	if string(f.content) != "hello world" {
		t.Errorf("内容不匹配，期望 %q，实际 %q", "hello world", string(f.content))
	}
	if f.perm != types.PermRO {
		t.Errorf("权限不匹配，期望 %v，实际 %v", types.PermRO, f.perm)
	}
}

// TestMemFSAddDir 验证用户创建目录的场景。
// 用户故事：用户需要在内存文件系统中创建一个文件夹，用于组织其他文件。
func TestMemFSAddDir(t *testing.T) {
	fs := NewMemFS(types.PermRW)

	// 用户创建一个名为"mydir"的目录
	fs.AddDir("mydir")

	fs.mu.RLock()
	defer fs.mu.RUnlock()

	f, ok := fs.files["mydir"]
	if !ok {
		t.Fatal("目录未在存储中找到")
	}

	if !f.isDir {
		t.Error("目录的isDir标志应该是true")
	}
}

// TestMemFSStat 验证用户查询文件信息的场景。
// 用户故事：用户想要查看某个文件或目录的详细信息，比如它是文件还是文件夹、有多大、有什么权限。
func TestMemFSStat(t *testing.T) {
	ctx := context.Background()
	fs := NewMemFS(types.PermRW)
	fs.AddFile("test.txt", []byte("content"), types.PermRO)
	fs.AddDir("mydir")

	tests := []struct {
		name       string
		userStory  string
		path       string
		wantErr    error
		checkEntry func(*testing.T, *types.Entry)
	}{
		{
			name:      "查看已存在的文件信息",
			userStory: "用户添加了一个文件后，想要查看它的详细信息",
			path:      "test.txt",
			wantErr:   nil,
			checkEntry: func(t *testing.T, e *types.Entry) {
				if e.Name != "test.txt" {
					t.Errorf("文件名错误，期望 test.txt，实际 %q", e.Name)
				}
				if e.IsDir {
					t.Error("文件不应该是目录")
				}
				if e.Size != 7 {
					t.Errorf("文件大小错误，期望 7，实际 %d", e.Size)
				}
				if !e.Perm.CanRead() {
					t.Error("文件应该是可读的")
				}
			},
		},
		{
			name:      "查看已存在的目录信息",
			userStory: "用户创建了一个目录后，想要查看它的信息",
			path:      "mydir",
			wantErr:   nil,
			checkEntry: func(t *testing.T, e *types.Entry) {
				if !e.IsDir {
					t.Error("应该是目录")
				}
			},
		},
		{
			name:      "查看根目录（隐式目录，有子内容）",
			userStory: "用户查看根目录，即使没有显式创建，只要有子内容就应该能访问",
			path:      "",
			wantErr:   nil,
			checkEntry: func(t *testing.T, e *types.Entry) {
				if !e.IsDir {
					t.Error("根目录应该是目录")
				}
			},
		},
		{
			name:      "查看不存在的文件",
			userStory: "用户尝试查看一个不存在的文件，应该收到错误",
			path:      "nonexistent.txt",
			wantErr:   types.ErrNotFound,
		},
		{
			name:      "带前导斜杠的路径",
			userStory: "用户输入的路径带有前导斜杠，系统应该能正确处理",
			path:      "/test.txt",
			wantErr:   nil,
			checkEntry: func(t *testing.T, e *types.Entry) {
				if e.Name != "test.txt" {
					t.Errorf("文件名错误，期望 test.txt，实际 %q", e.Name)
				}
			},
		},
		{
			name:      "带尾部斜杠的路径",
			userStory: "用户输入的路径带有尾部斜杠，系统应该能正确处理",
			path:      "test.txt/",
			wantErr:   nil,
			checkEntry: func(t *testing.T, e *types.Entry) {
				if e.Name != "test.txt" {
					t.Errorf("文件名错误，期望 test.txt，实际 %q", e.Name)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entry, err := fs.Stat(ctx, tt.path)
			if tt.wantErr != nil {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr.Error()) {
					t.Errorf("%s: 期望错误 %v，实际 %v", tt.userStory, tt.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("%s: 意外的错误: %v", tt.userStory, err)
			}
			if tt.checkEntry != nil {
				tt.checkEntry(t, entry)
			}
		})
	}
}

// TestMemFSList 验证用户列出目录内容的场景。
// 用户故事：用户想要查看某个文件夹里有什么文件和子文件夹。
func TestMemFSList(t *testing.T) {
	ctx := context.Background()
	fs := NewMemFS(types.PermRW)
	fs.AddFile("file1.txt", []byte("content1"), types.PermRO)
	fs.AddFile("file2.txt", []byte("content2"), types.PermRO)
	fs.AddDir("subdir")
	fs.AddFile("subdir/nested.txt", []byte("nested"), types.PermRO)

	tests := []struct {
		name       string
		userStory  string
		path       string
		wantErr    error
		wantCount  int
		checkNames []string
	}{
		{
			name:       "列出根目录内容",
			userStory:   "用户查看根目录里有什么文件和文件夹",
			path:       "",
			wantErr:    nil,
			wantCount:   3,
			checkNames:  []string{"file1.txt", "file2.txt", "subdir"},
		},
		{
			name:       "列出子目录内容",
			userStory:   "用户进入子目录查看里面的文件",
			path:       "subdir",
			wantErr:    nil,
			wantCount:   1,
			checkNames: []string{"nested.txt"},
		},
		{
			name:      "列出不存在的目录",
			userStory: "用户尝试列出一个不存在的目录的内容，系统应该报错",
			path:      "nonexistent",
			wantErr:   types.ErrNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entries, err := fs.List(ctx, tt.path, types.ListOpts{})
			if tt.wantErr != nil {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr.Error()) {
					t.Errorf("%s: 期望错误 %v，实际 %v", tt.userStory, tt.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("%s: 意外的错误: %v", tt.userStory, err)
			}
			if len(entries) != tt.wantCount {
				t.Errorf("%s: 期望 %d 个条目，实际 %d", tt.userStory, tt.wantCount, len(entries))
			}
			if len(tt.checkNames) > 0 {
				gotNames := make([]string, len(entries))
				for i, e := range entries {
					gotNames[i] = e.Name
				}
				nameMap := make(map[string]bool)
				for _, n := range gotNames {
					nameMap[n] = true
				}
				for _, want := range tt.checkNames {
					if !nameMap[want] {
						t.Errorf("%s: 期望的条目 %q 未找到", tt.userStory, want)
					}
				}
			}
		})
	}
}

// TestMemFSOpen 验证用户打开并读取文件内容的场景。
// 用户故事：用户想要读取之前保存的文件内容。
func TestMemFSOpen(t *testing.T) {
	ctx := context.Background()
	fs := NewMemFS(types.PermRW)
	fs.AddFile("readable.txt", []byte("hello"), types.PermRO)
	fs.AddFile("notreadable.txt", []byte("world"), types.PermNone)

	tests := []struct {
		name        string
		userStory   string
		path        string
		wantErr     error
		wantContent string
	}{
		{
			name:       "打开可读文件",
			userStory:   "用户打开一个有读取权限的文件",
			path:       "readable.txt",
			wantErr:    nil,
			wantContent: "hello",
		},
		{
			name:      "打开无读取权限的文件",
			userStory: "用户尝试打开一个没有读取权限的文件，应该被拒绝",
			path:      "notreadable.txt",
			wantErr:   types.ErrNotReadable,
		},
		{
			name:      "打开不存在的文件",
			userStory: "用户尝试打开一个不存在的文件，应该收到错误",
			path:      "missing.txt",
			wantErr:   types.ErrNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rc, err := fs.Open(ctx, tt.path)
			if tt.wantErr != nil {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr.Error()) {
					t.Errorf("%s: 期望错误 %v，实际 %v", tt.userStory, tt.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("%s: 意外的错误: %v", tt.userStory, err)
			}
			defer rc.Close()
			content, _ := io.ReadAll(rc)
			if string(content) != tt.wantContent {
				t.Errorf("%s: 内容不匹配，期望 %q，实际 %q", tt.userStory, tt.wantContent, string(content))
			}
		})
	}
}

// TestMemFSWrite 验证用户写入文件内容的场景。
// 用户故事：用户想要创建新文件或更新现有文件的内容。
func TestMemFSWrite(t *testing.T) {
	ctx := context.Background()

	t.Run("向有写权限的文件系统写入", func(t *testing.T) {
		userStory := "用户想要创建一个新文件并写入内容"
		fs := NewMemFS(types.PermRW)
		content := strings.NewReader("new content")

		err := fs.Write(ctx, "newfile.txt", content)
		if err != nil {
			t.Fatalf("%s: 写入失败: %v", userStory, err)
		}

		// 验证文件已写入
		entry, err := fs.Stat(ctx, "newfile.txt")
		if err != nil {
			t.Fatalf("%s: 验证写入失败: %v", userStory, err)
		}
		if entry.IsDir {
			t.Errorf("%s: 写入的条目不应该是目录", userStory)
		}
	})

	t.Run("向无写权限的文件系统写入", func(t *testing.T) {
		userStory := "用户的文件系统是只读的，无法写入"
		fs := NewMemFS(types.PermRO)
		content := strings.NewReader("content")

		err := fs.Write(ctx, "file.txt", content)
		if err == nil || !strings.Contains(err.Error(), types.ErrNotWritable.Error()) {
			t.Errorf("%s: 期望错误 %v，实际 %v", userStory, types.ErrNotWritable, err)
		}
	})

	t.Run("覆盖已存在的文件", func(t *testing.T) {
		userStory := "用户想要更新现有文件的内容"
		fs := NewMemFS(types.PermRW)
		fs.AddFile("existing.txt", []byte("old"), types.PermRW)

		newContent := strings.NewReader("new")
		err := fs.Write(ctx, "existing.txt", newContent)
		if err != nil {
			t.Fatalf("%s: 覆盖失败: %v", userStory, err)
		}

		// 验证内容已更新
		rc, _ := fs.Open(ctx, "existing.txt")
		content, _ := io.ReadAll(rc)
		rc.Close()
		if string(content) != "new" {
			t.Errorf("%s: 内容未更新，期望 'new'，实际 %q", userStory, string(content))
		}
	})
}

// TestMemFSConcurrentAccess 验证多线程同时访问文件系统的场景。
// 用户故事：用户的程序有多个线程需要同时读写文件系统，需要确保不会出现数据竞争。
func TestMemFSConcurrentAccess(t *testing.T) {
	ctx := context.Background()
	fs := NewMemFS(types.PermRW)

	// 用户预先添加一些文件
	for i := 0; i < 10; i++ {
		fs.AddFile(string(rune('a'+i)), []byte("data"), types.PermRO)
	}

	// 模拟多个线程同时读取
	done := make(chan bool)
	for i := 0; i < 5; i++ {
		go func() {
			for j := 0; j < 10; j++ {
				fs.Stat(ctx, string(rune('a'+(j%10))))
			}
			done <- true
		}()
	}

	for i := 0; i < 5; i++ {
		<-done
	}
}
