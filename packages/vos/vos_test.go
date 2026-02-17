package vos

import (
	"context"
	"fmt"
	"io"
	"strings"
	"testing"
)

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

	// 挂载到根路径 "/" (始终允许挂载)
	err := v.Mount("/", p)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	err = v.Unmount("/")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// TestVirtualOSMountPointMustExist 验证挂载点必须已存在的场景。
// 用户故事：用户尝试将文件系统挂载到一个不存在的路径，系统应该拒绝并返回错误。
func TestVirtualOSMountPointMustExist(t *testing.T) {
	v := New()

	// 挂载到根路径
	err := v.Mount("/", &mockProvider{name: "root"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// 挂载到根路径后，可以挂载任意子路径（因为父目录 "/" 已挂载）
	// 这是正确的行为：根挂载点覆盖所有路径
	err = v.Mount("/nonexistent/path", &mockProvider{name: "test"})
	if err != nil {
		t.Fatalf("unexpected error when mounting under root: %v", err)
	}

	// 先挂载父路径，再挂载子路径应该成功
	err = v.Mount("/parent", &mockProvider{name: "parent"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	err = v.Mount("/parent/child", &mockProvider{name: "child"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// 不先挂载父路径，直接挂载子路径应该失败（因为没有根挂载）
	v2 := New()
	err = v2.Mount("/parent/child", &mockProvider{name: "child"})
	if err == nil {
		t.Fatal("expected error when mounting to nonexistent parent path")
	}
	if !strings.Contains(err.Error(), ErrParentNotExist.Error()) {
		t.Errorf("got error %v, want %v", err, ErrParentNotExist)
	}
}

// TestVirtualOSMountValidation 验证挂载检查逻辑的场景。
// 用户故事：用户挂载文件系统时，系统需要正确验证：
// 1. 不能重复挂载到同一路径
// 2. 挂载到有子挂载点的虚拟目录应该成功
// 3. 挂载到已存在挂载点的子路径应该成功
func TestVirtualOSMountValidation(t *testing.T) {
	v := New()

	// 挂载到根路径
	err := v.Mount("/", &mockProvider{name: "root"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// 场景1: 挂载到根路径后，不能再次挂载到根路径
	err = v.Mount("/", &mockProvider{name: "root2"})
	if err == nil {
		t.Fatal("expected error when mounting to root twice")
	}
	if !strings.Contains(err.Error(), ErrAlreadyMounted.Error()) {
		t.Errorf("got error %v, want %v", err, ErrAlreadyMounted)
	}

	// 场景2: 挂载到 /parent 后，不能再次挂载到 /parent
	err = v.Mount("/parent", &mockProvider{name: "parent"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	err = v.Mount("/parent", &mockProvider{name: "parent2"})
	if err == nil {
		t.Fatal("expected error when mounting to same path twice")
	}
	if !strings.Contains(err.Error(), ErrAlreadyMounted.Error()) {
		t.Errorf("got error %v, want %v", err, ErrAlreadyMounted)
	}

	// 场景3: 在已挂载路径下挂载子路径应该成功
	err = v.Mount("/parent/child", &mockProvider{name: "child"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// 场景4: 挂载到有子挂载点的虚拟目录应该成功
	// /tools 是虚拟目录（有子挂载点 github），挂载 /tools/email 应该成功
	err = v.Mount("/tools/github", &mockProvider{name: "github"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// /tools 是虚拟目录（因为有子挂载点），所以可以在 /tools 下挂载新路径
	err = v.Mount("/tools/email", &mockProvider{name: "email"})
	if err != nil {
		t.Fatalf("unexpected error when mounting under virtual directory: %v", err)
	}

	// 场景5: 挂载到已存在挂载点的精确路径应该失败
	err = v.Mount("/tools/github", &mockProvider{name: "github2"})
	if err == nil {
		t.Fatal("expected error when mounting to existing mount point")
	}
	if !strings.Contains(err.Error(), ErrAlreadyMounted.Error()) {
		t.Errorf("got error %v, want %v", err, ErrAlreadyMounted)
	}
}

// mockProviderWithDirs 是一个只允许在特定目录挂载的 provider。
// 用于测试挂载到不存在的目录时应该失败，挂载到文件时也应该失败。
type mockProviderWithDirs struct {
	mockProvider
	allowedDirs map[string]bool
	files       map[string]bool // 存在但不是目录的路径（IsDir=false）
}

func (m *mockProviderWithDirs) Stat(ctx context.Context, path string) (*Entry, error) {
	if m.allowedDirs[path] {
		return &Entry{Name: m.name, Path: path, IsDir: true, Perm: PermRX}, nil
	}
	if m.files != nil && m.files[path] {
		return &Entry{Name: m.name, Path: path, IsDir: false, Perm: PermRO}, nil
	}
	return nil, fmt.Errorf("%w: %s", ErrNotFound, path)
}

// TestVirtualOSMountMustBeRealDirectory 验证挂载路径必须存在且是目录的场景。
// Linux 行为：mount(2) 要求挂载点 (target) 必须是一个已存在的目录，否则返回 ENOTDIR 或 ENOENT。
// 用户故事：当用户挂载到一个路径，但该路径在父 provider 中不存在或是文件而非目录时，系统应该拒绝挂载。
func TestVirtualOSMountMustBeRealDirectory(t *testing.T) {
	v := New()

	// 创建一个同时包含目录和文件的 provider
	pWithDirs := &mockProviderWithDirs{
		mockProvider: mockProvider{name: "limited"},
		allowedDirs:  map[string]bool{"/real": true, "real": true, "/real/sub": true, "real/sub": true},
		files:        map[string]bool{"/afile": true, "afile": true},
	}

	// 先挂载根路径 "/" - 这允许访问所有路径
	err := v.Mount("/", pWithDirs)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// 场景1: 挂载到 /real 应该成功（路径存在且是目录）
	err = v.Mount("/real", &mockProvider{name: "real"})
	if err != nil {
		t.Fatalf("unexpected error when mounting to existing directory: %v", err)
	}

	// 场景2: 挂载到 /nonexistent 应该失败（路径不存在）
	err = v.Mount("/nonexistent", &mockProvider{name: "nonexistent"})
	if err == nil {
		t.Fatal("expected error when mounting to nonexistent directory")
	}
	if !strings.Contains(err.Error(), ErrParentNotExist.Error()) {
		t.Errorf("got error %v, want containing %v", err, ErrParentNotExist)
	}

	// 场景3: 挂载到 /afile 应该失败（路径存在但不是目录）
	// 类似 Linux 的 ENOTDIR 错误
	err = v.Mount("/afile", &mockProvider{name: "afile"})
	if err == nil {
		t.Fatal("expected error when mounting to a file (not directory)")
	}
	if !strings.Contains(err.Error(), "is not a directory") {
		t.Errorf("got error %v, want containing 'is not a directory'", err)
	}
}

// TestVirtualOSMountOrderMatters 验证挂载顺序影响行为的场景。
// Linux 行为：
//   - 先挂载 /a，再挂载 /a/b：成功，/a/b 的挂载叠加在 /a 之上（最长前缀匹配）
//   - 先挂载 /a/b，再挂载 /a：在 Linux 中会成功但隐藏 /a/b 的挂载；
//     在 VOS 中会拒绝（ErrMountUnderMount），以防止意外遮蔽已有挂载
//
// 用户故事：用户在不同的挂载顺序下操作，系统应该正确地处理嵌套挂载关系。
func TestVirtualOSMountOrderMatters(t *testing.T) {
	t.Run("先挂载父路径再挂载子路径应该成功", func(t *testing.T) {
		v := New()

		// 根文件系统
		err := v.Mount("/", &mockProvider{name: "root"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// 先挂载 /a
		err = v.Mount("/a", &mockProvider{name: "a"})
		if err != nil {
			t.Fatalf("unexpected error mounting /a: %v", err)
		}

		// 再挂载 /a/b，叠加在 /a 之上
		err = v.Mount("/a/b", &mockProvider{name: "b"})
		if err != nil {
			t.Fatalf("unexpected error mounting /a/b: %v", err)
		}

		// 验证最长前缀匹配：/a/b/file 应该解析到 "b" provider
		ctx := context.Background()
		entry, err := v.Stat(ctx, "/a/b/file")
		if err != nil {
			t.Fatalf("unexpected error stating /a/b/file: %v", err)
		}
		if entry.Name != "b" {
			t.Errorf("Stat /a/b/file: provider name = %q, want %q", entry.Name, "b")
		}

		// /a/file 应该解析到 "a" provider
		entry, err = v.Stat(ctx, "/a/file")
		if err != nil {
			t.Fatalf("unexpected error stating /a/file: %v", err)
		}
		if entry.Name != "a" {
			t.Errorf("Stat /a/file: provider name = %q, want %q", entry.Name, "a")
		}
	})

	t.Run("先挂载子路径再挂载父路径应该失败", func(t *testing.T) {
		v := New()

		// 根文件系统
		err := v.Mount("/", &mockProvider{name: "root"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// 先挂载 /a/b
		err = v.Mount("/a/b", &mockProvider{name: "b"})
		if err != nil {
			t.Fatalf("unexpected error mounting /a/b: %v", err)
		}

		// 再挂载 /a 应该失败：/a 是已挂载路径 /a/b 的祖先
		// VOS 拒绝此操作以防止遮蔽已有的 /a/b 挂载
		err = v.Mount("/a", &mockProvider{name: "a"})
		if err == nil {
			t.Fatal("expected error when mounting /a after /a/b is already mounted")
		}
		if !strings.Contains(err.Error(), ErrMountUnderMount.Error()) {
			t.Errorf("got error %v, want containing %v", err, ErrMountUnderMount)
		}
	})

	t.Run("卸载子路径后可以挂载父路径", func(t *testing.T) {
		v := New()

		// 根文件系统
		err := v.Mount("/", &mockProvider{name: "root"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// 先挂载 /a/b
		err = v.Mount("/a/b", &mockProvider{name: "b"})
		if err != nil {
			t.Fatalf("unexpected error mounting /a/b: %v", err)
		}

		// 卸载 /a/b
		err = v.Unmount("/a/b")
		if err != nil {
			t.Fatalf("unexpected error unmounting /a/b: %v", err)
		}

		// 现在可以挂载 /a
		err = v.Mount("/a", &mockProvider{name: "a"})
		if err != nil {
			t.Fatalf("unexpected error mounting /a after unmounting /a/b: %v", err)
		}
	})
}

// TestVirtualOSStat 验证用户查看文件或目录信息的场景。
// 用户故事：用户想要查看虚拟操作系统中某个路径的详细信息，包括是否为目录、名称等。
func TestVirtualOSStat(t *testing.T) {
	ctx := context.Background()
	v := New()

	// 先挂载父路径 /parent，再挂载子路径 /parent/fs
	v.Mount("/parent", &mockProvider{name: "parent"})

	// Mount a provider at /parent/fs (parent /parent exists)
	p := &mockProvider{name: "test"}
	v.Mount("/parent/fs", p)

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
			path:      "/parent/fs/file.txt",
			checkEntry: func(t *testing.T, e *Entry) {
				if e.Name != "test" {
					t.Errorf("Name = %q, want test", e.Name)
				}
			},
		},
		{
			name:      "虚拟目录有子挂载点",
			userStory: "用户查看包含子挂载点的目录",
			path:      "/parent/fs",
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
	mem.files["sub/file.txt"] = []byte("data3") // Add file in sub directory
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
	// 先挂载父目录 /mnt，再挂载子目录 /mnt/path
	v.Mount("/mnt", &mockProvider{name: "mnt"})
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
