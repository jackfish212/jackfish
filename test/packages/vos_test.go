// Integration tests for VOS - testing external behavior across multiple components.
package vos_test

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	vos "github.com/jackfish212/jackfish/vos"
	// Import builtins to trigger auto-registration with vos.New()
	_ "github.com/jackfish212/jackfish/vos/builtins"
	"github.com/jackfish212/jackfish/vos/mounts"
)

// TestVOSBasicOperations 验证用户在统一虚拟文件系统中操作多种存储的场景。
// 用户故事：用户想要同时访问本地磁盘和内存中的文件，就像它们在同一个文件夹里一样。
// 用户不需要关心文件实际存储在哪里，只要知道文件的路径就能读写。
func TestVOSBasicOperations(t *testing.T) {
	ctx := context.Background()
	v := vos.New()

	// Create temporary directory for local filesystem
	tempDir := t.TempDir()

	// Create test files
	testFile := filepath.Join(tempDir, "test.txt")
	if err := os.WriteFile(testFile, []byte("hello from local fs"), 0644); err != nil {
		t.Fatal(err)
	}

	// Mount local filesystem
	if err := v.Mount("/local", mounts.NewLocalFS(tempDir, vos.PermRO)); err != nil {
		t.Fatal(err)
	}

	// Mount in-memory filesystem
	mem := mounts.NewMemFS(vos.PermRW)
	mem.AddFile("mem.txt", []byte("hello from memory"), vos.PermRO)
	if err := v.Mount("/mem", mem); err != nil {
		t.Fatal(err)
	}

	// Test: Stat works across both mounts
	t.Run("查看不同存储位置的文件信息", func(t *testing.T) {
		userStory := "用户想要查看来自不同存储位置的文件详细信息"

		// Local file
		entry, err := v.Stat(ctx, "/local/test.txt")
		if err != nil {
			t.Fatalf("%s: stat /local/test.txt: %v", userStory, err)
		}
		if entry.Name != "test.txt" {
			t.Errorf("%s: name = %q, want test.txt", userStory, entry.Name)
		}

		// Memory file
		entry, err = v.Stat(ctx, "/mem/mem.txt")
		if err != nil {
			t.Fatalf("%s: stat /mem/mem.txt: %v", userStory, err)
		}
		if entry.Name != "mem.txt" {
			t.Errorf("%s: name = %q, want mem.txt", userStory, entry.Name)
		}

		// Virtual directories
		entry, err = v.Stat(ctx, "/")
		if err != nil {
			t.Fatalf("%s: stat /: %v", userStory, err)
		}
		if !entry.IsDir {
			t.Errorf("%s: root should be a directory", userStory)
		}

		entry, err = v.Stat(ctx, "/local")
		if err != nil {
			t.Fatalf("%s: stat /local: %v", userStory, err)
		}
		if !entry.IsDir {
			t.Errorf("%s: /local should be a directory", userStory)
		}
	})

	// Test: List merges entries from provider and child mounts
	t.Run("查看根目录下的所有文件夹", func(t *testing.T) {
		userStory := "用户想要查看根目录下挂载了哪些存储位置"

		entries, err := v.List(ctx, "/", vos.ListOpts{})
		if err != nil {
			t.Fatalf("%s: list /: %v", userStory, err)
		}
		// Should have at least 'local' and 'mem'
		names := make(map[string]bool)
		for _, e := range entries {
			names[e.Name] = true
		}
		if !names["local"] || !names["mem"] {
			t.Errorf("%s: list / missing mount points, got: %v", userStory, names)
		}
	})

	// Test: Open reads from different mount types
	t.Run("读取来自不同存储位置的文件内容", func(t *testing.T) {
		userStory := "用户想要读取存储在不同位置的文件内容"

		// Read from local
		rc, err := v.Open(ctx, "/local/test.txt")
		if err != nil {
			t.Fatalf("%s: open /local/test.txt: %v", userStory, err)
		}
		content, _ := io.ReadAll(rc)
		rc.Close()
		if string(content) != "hello from local fs" {
			t.Errorf("%s: local content = %q, want 'hello from local fs'", userStory, string(content))
		}

		// Read from memory
		rc, err = v.Open(ctx, "/mem/mem.txt")
		if err != nil {
			t.Fatalf("%s: open /mem/mem.txt: %v", userStory, err)
		}
		content, _ = io.ReadAll(rc)
		rc.Close()
		if string(content) != "hello from memory" {
			t.Errorf("%s: mem content = %q, want 'hello from memory'", userStory, string(content))
		}
	})

	// Test: Write to writable mount
	t.Run("在可写存储中创建新文件", func(t *testing.T) {
		userStory := "用户想要在内存存储中创建一个新文件并写入内容"
		content := strings.NewReader("new file content")
		if err := v.Write(ctx, "/mem/new.txt", content); err != nil {
			t.Fatalf("%s: write /mem/new.txt: %v", userStory, err)
		}

		// Verify it was written
		rc, _ := v.Open(ctx, "/mem/new.txt")
		data, _ := io.ReadAll(rc)
		rc.Close()
		if string(data) != "new file content" {
			t.Errorf("%s: content = %q, want 'new file content'", userStory, string(data))
		}
	})

	// Test: Error handling across mounts
	t.Run("处理跨存储的错误情况", func(t *testing.T) {
		userStory := "用户尝试访问不存在的文件或向只读存储写入"

		// Not found
		_, err := v.Stat(ctx, "/nonexistent/file")
		if err == nil || !strings.Contains(err.Error(), vos.ErrNotFound.Error()) {
			t.Errorf("%s: got error %v, want %v", userStory, err, vos.ErrNotFound)
		}

		// Write to read-only mount
		content := strings.NewReader("test")
		err = v.Write(ctx, "/local/file.txt", content)
		if err == nil || !strings.Contains(err.Error(), vos.ErrNotWritable.Error()) {
			t.Errorf("%s: got error %v, want %v", userStory, err, vos.ErrNotWritable)
		}
	})
}

// TestVOSDeepNesting 验证用户在多层嵌套目录结构中操作文件的场景。
// 用户故事：用户想要组织文件到多层嵌套的文件夹中，就像真实的文件系统结构一样。
// 用户希望系统能够正确找到最深层的路径匹配的文件。
func TestVOSDeepNesting(t *testing.T) {
	ctx := context.Background()
	v := vos.New()

	// Create deeply nested mounts
	mem1 := mounts.NewMemFS(vos.PermRW)
	mem1.AddFile("root.txt", []byte("level 1"), vos.PermRO)

	mem2 := mounts.NewMemFS(vos.PermRW)
	mem2.AddFile("nested.txt", []byte("level 2"), vos.PermRO)

	mem3 := mounts.NewMemFS(vos.PermRW)
	mem3.AddFile("deep.txt", []byte("level 3"), vos.PermRO)

	v.Mount("/a/b", mem1)
	v.Mount("/a/b/c", mem2)
	v.Mount("/a/b/c/d", mem3)

	// Test: Longest prefix matching works correctly
	t.Run("从最深层的嵌套路径读取文件", func(t *testing.T) {
		userStory := "用户访问路径较深的文件时，系统应该匹配到最具体的挂载点"

		// /a/b/c/d/deep.txt should resolve to mem3
		rc, err := v.Open(ctx, "/a/b/c/d/deep.txt")
		if err != nil {
			t.Fatalf("%s: open /a/b/c/d/deep.txt: %v", userStory, err)
		}
		content, _ := io.ReadAll(rc)
		rc.Close()
		if string(content) != "level 3" {
			t.Errorf("%s: content = %q, want 'level 3'", userStory, string(content))
		}

		// /a/b/c/nested.txt should resolve to mem2
		rc, err = v.Open(ctx, "/a/b/c/nested.txt")
		if err != nil {
			t.Fatalf("%s: open /a/b/c/nested.txt: %v", userStory, err)
		}
		content, _ = io.ReadAll(rc)
		rc.Close()
		if string(content) != "level 2" {
			t.Errorf("%s: content = %q, want 'level 2'", userStory, string(content))
		}

		// /a/b/root.txt should resolve to mem1
		rc, err = v.Open(ctx, "/a/b/root.txt")
		if err != nil {
			t.Fatalf("%s: open /a/b/root.txt: %v", userStory, err)
		}
		content, _ = io.ReadAll(rc)
		rc.Close()
		if string(content) != "level 1" {
			t.Errorf("%s: content = %q, want 'level 1'", userStory, string(content))
		}
	})

	// Test: Virtual directories exist at intermediate levels
	t.Run("访问中间层的虚拟目录", func(t *testing.T) {
		userStory := "用户希望即使中间层级没有显式挂载，也能访问到这些虚拟目录"

		// /a/b should exist as a virtual directory (has child mounts)
		entry, err := v.Stat(ctx, "/a/b")
		if err != nil {
			t.Fatalf("%s: stat /a/b: %v", userStory, err)
		}
		if !entry.IsDir {
			t.Errorf("%s: /a/b should be a directory", userStory)
		}

		// /a/b/c should exist
		entry, err = v.Stat(ctx, "/a/b/c")
		if err != nil {
			t.Fatalf("%s: stat /a/b/c: %v", userStory, err)
		}
		if !entry.IsDir {
			t.Errorf("%s: /a/b/c should be a directory", userStory)
		}
	})
}

// TestVOSShellIntegration 验证用户通过命令行界面操作虚拟文件系统的场景。
// 用户故事：用户喜欢用命令行的方式操作文件，比如列出目录、切换目录、读取文件等。
// 用户希望用熟悉的shell命令来管理虚拟文件系统中的文件。
func TestVOSShellIntegration(t *testing.T) {
	ctx := context.Background()
	v := vos.New()

	// Set up mounts
	tempDir := t.TempDir()
	os.WriteFile(filepath.Join(tempDir, "local.txt"), []byte("local content"), 0644)
	v.Mount("/local", mounts.NewLocalFS(tempDir, vos.PermRO))

	mem := mounts.NewMemFS(vos.PermRW)
	mem.AddFile("mem.txt", []byte("mem content"), vos.PermRO)
	v.Mount("/mem", mem)

	s := v.Shell("test")

	t.Run("列出根目录下的所有文件夹", func(t *testing.T) {
		userStory := "用户想要用ls命令查看根目录下有哪些挂载点"
		result := s.Execute(ctx, "ls /")
		if result.Code != 0 {
			t.Errorf("%s: ls / failed: %s", userStory, result.Output)
		}
		if !strings.Contains(result.Output, "local") {
			t.Errorf("%s: output missing 'local': %s", userStory, result.Output)
		}
		if !strings.Contains(result.Output, "mem") {
			t.Errorf("%s: output missing 'mem': %s", userStory, result.Output)
		}
	})

	t.Run("切换目录并读取文件内容", func(t *testing.T) {
		userStory := "用户想要切换到某个目录并读取其中的文件"
		s.Execute(ctx, "cd /local")
		result := s.Execute(ctx, "read local.txt")
		if result.Code != 0 {
			t.Errorf("%s: read failed: %s", userStory, result.Output)
		}
		if !strings.Contains(result.Output, "local content") {
			t.Errorf("%s: output missing 'local content': %s", userStory, result.Output)
		}
	})

	t.Run("显示当前所在目录的路径", func(t *testing.T) {
		userStory := "用户想要确认当前所在的目录路径"
		s.Execute(ctx, "cd /mem")
		result := s.Execute(ctx, "pwd")
		if result.Code != 0 {
			t.Errorf("%s: pwd failed: %s", userStory, result.Output)
		}
		if !strings.Contains(result.Output, "/mem") {
			t.Errorf("%s: pwd output: %s", userStory, result.Output)
		}
	})

	t.Run("查看文件的详细信息", func(t *testing.T) {
		userStory := "用户想要查看某个文件的详细元数据信息"
		result := s.Execute(ctx, "stat /local/local.txt")
		if result.Code != 0 {
			t.Errorf("%s: stat failed: %s", userStory, result.Output)
		}
		if !strings.Contains(result.Output, "local.txt") {
			t.Errorf("%s: output missing filename: %s", userStory, result.Output)
		}
	})

	t.Run("通过命令行写入文件到可写存储", func(t *testing.T) {
		userStory := "用户想要通过shell命令向可写存储创建文件"
		result := s.Execute(ctx, "write /mem/new.txt written via shell")
		if result.Code != 0 {
			t.Errorf("%s: write failed: %s", userStory, result.Output)
		}

		// Verify
		rc, _ := v.Open(ctx, "/mem/new.txt")
		content, _ := io.ReadAll(rc)
		rc.Close()
		if string(content) != "written via shell" {
			t.Errorf("%s: content = %q, want 'written via shell'", userStory, string(content))
		}
	})
}

// TestVOSSearchIntegration 验证用户在多个存储位置搜索文件的场景。
// 用户故事：用户想要在虚拟文件系统中搜索特定类型的文件，比如查找所有的Go源代码文件。
// 用户希望系统能够在所有挂载的存储位置中搜索，并返回所有匹配的文件。
func TestVOSSearchIntegration(t *testing.T) {
	ctx := context.Background()
	v := vos.New()

	// Create local filesystem with test files
	tempDir := t.TempDir()
	os.WriteFile(filepath.Join(tempDir, "readme.md"), []byte("README content"), 0644)
	os.WriteFile(filepath.Join(tempDir, "main.go"), []byte("package main"), 0644)
	os.WriteFile(filepath.Join(tempDir, "utils.go"), []byte("package utils"), 0644)

	v.Mount("/local", mounts.NewLocalFS(tempDir, vos.PermRO))

	// Add memory filesystem
	mem := mounts.NewMemFS(vos.PermRW)
	mem.AddFile("notes.md", []byte("some notes"), vos.PermRO)
	mem.AddFile("helper.go", []byte("helper code"), vos.PermRO)
	v.Mount("/mem", mem)

	// Test: Search across both mounts
	t.Run("在所有挂载点中搜索文件", func(t *testing.T) {
		userStory := "用户想要搜索所有存储中以.go结尾的文件"
		results, err := v.Search(ctx, ".go", vos.SearchOpts{})
		if err != nil {
			t.Fatalf("%s: search failed: %v", userStory, err)
		}

		// Should find files from both mounts (only LocalFS is searchable)
		if len(results) < 2 {
			t.Errorf("%s: got %d results, want at least 2", userStory, len(results))
		}

		// Verify paths are rewritten to absolute VOS paths
		for _, r := range results {
			if !strings.HasPrefix(r.Entry.Path, "/") {
				t.Errorf("%s: path %q not absolute", userStory, r.Entry.Path)
			}
		}
	})

	// Test: Search with scope
	t.Run("在指定范围内搜索文件", func(t *testing.T) {
		userStory := "用户只想在/local目录下搜索.go文件"
		results, err := v.Search(ctx, ".go", vos.SearchOpts{Scope: "/local"})
		if err != nil {
			t.Fatalf("%s: scoped search failed: %v", userStory, err)
		}
		// Should only find /local files
		for _, r := range results {
			if !strings.HasPrefix(r.Entry.Path, "/local") {
				t.Errorf("%s: scoped search returned %s from outside scope", userStory, r.Entry.Path)
			}
		}
	})

	// Test: Search with max results
	t.Run("限制搜索结果数量", func(t *testing.T) {
		userStory := "用户只想看到搜索结果的前两个文件"
		results, err := v.Search(ctx, ".", vos.SearchOpts{MaxResults: 2})
		if err != nil {
			t.Fatalf("%s: search with max failed: %v", userStory, err)
		}
		if len(results) > 2 {
			t.Errorf("%s: got %d results, want max 2", userStory, len(results))
		}
	})
}

// TestVOSPermissions 验证用户在不同权限设置下访问文件的场景。
// 用户故事：用户想要保护某些文件不被修改或读取，就像操作系统中的文件权限一样。
// 用户希望能够设置只读、读写或完全禁止访问的权限。
func TestVOSPermissions(t *testing.T) {
	ctx := context.Background()
	v := vos.New()

	// Read-only mount
	ro := mounts.NewMemFS(vos.PermRO)
	ro.AddFile("readonly.txt", []byte("content"), vos.PermRO)
	v.Mount("/ro", ro)

	// Read-write mount
	rw := mounts.NewMemFS(vos.PermRW)
	rw.AddFile("readwrite.txt", []byte("content"), vos.PermRW)
	v.Mount("/rw", rw)

	// No permission mount
	none := mounts.NewMemFS(vos.PermNone)
	none.AddFile("noaccess.txt", []byte("content"), vos.PermNone)
	v.Mount("/none", none)

	t.Run("读取有权限访问的文件", func(t *testing.T) {
		userStory := "用户想要读取一个有读取权限的文件"
		_, err := v.Open(ctx, "/ro/readonly.txt")
		if err != nil {
			t.Errorf("%s: open /ro/readonly.txt failed: %v", userStory, err)
		}
	})

	t.Run("尝试读取没有权限的文件", func(t *testing.T) {
		userStory := "用户尝试读取一个没有读取权限的文件，应该被拒绝"
		_, err := v.Open(ctx, "/none/noaccess.txt")
		if err == nil || !strings.Contains(err.Error(), vos.ErrNotReadable.Error()) {
			t.Errorf("%s: got error %v, want %v", userStory, err, vos.ErrNotReadable)
		}
	})

	t.Run("写入有写权限的文件", func(t *testing.T) {
		userStory := "用户想要向一个有写入权限的存储创建新文件"
		content := strings.NewReader("new")
		err := v.Write(ctx, "/rw/new.txt", content)
		if err != nil {
			t.Errorf("%s: write to /rw failed: %v", userStory, err)
		}
	})

	t.Run("尝试写入只读文件", func(t *testing.T) {
		userStory := "用户尝试向只读存储写入文件，应该被拒绝"
		content := strings.NewReader("new")
		err := v.Write(ctx, "/ro/new.txt", content)
		if err == nil || !strings.Contains(err.Error(), vos.ErrNotWritable.Error()) {
			t.Errorf("%s: got error %v, want %v", userStory, err, vos.ErrNotWritable)
		}
	})
}

// TestVOSConcurrency 验证用户在多线程环境下同时操作文件系统的场景。
// 用户故事：用户的程序有多个线程或协程需要同时访问文件系统。
// 用户希望系统能够安全地处理并发访问，不会出现数据竞争或冲突。
func TestVOSConcurrency(t *testing.T) {
	ctx := context.Background()
	v := vos.New()

	// Create multiple mounts
	for i := 0; i < 5; i++ {
		mem := mounts.NewMemFS(vos.PermRW)
		mem.AddFile("file.txt", []byte("content"), vos.PermRO)
		path := string(rune('a'+i)) + "/mount"
		if err := v.Mount(path, mem); err != nil {
			t.Fatal(err)
		}
	}

	// Concurrent reads
	t.Run("多个线程同时读取文件", func(t *testing.T) {
		userStory := "用户的程序有多个线程同时读取不同挂载点的文件"
		_ = userStory // 测试场景说明：并发读取验证系统稳定性
		done := make(chan bool)
		for i := 0; i < 10; i++ {
			go func(n int) {
				path := string(rune('a'+(n%5))) + "/mount/file.txt"
				v.Stat(ctx, path)
				done <- true
			}(i)
		}
		for i := 0; i < 10; i++ {
			<-done
		}
	})

	// Concurrent writes
	t.Run("多个线程同时写入文件", func(t *testing.T) {
		userStory := "用户的程序有多个线程同时向不同挂载点写入文件"
		_ = userStory // 测试场景说明：并发写入验证系统稳定性
		done := make(chan bool)
		for i := 0; i < 10; i++ {
			go func(n int) {
				path := string(rune('a'+(n%5))) + "/mount/new.txt"
				content := strings.NewReader("test")
				v.Write(ctx, path, content)
				done <- true
			}(i)
		}
		for i := 0; i < 10; i++ {
			<-done
		}
	})
}

// TestVOSMountUnmount 验证用户动态挂载和卸载存储的场景。
// 用户故事：用户想要在程序运行时动态地添加或移除存储位置。
// 用户希望挂载后可以访问文件，卸载后文件不再可访问。
func TestVOSMountUnmount(t *testing.T) {
	ctx := context.Background()
	v := vos.New()

	mem := mounts.NewMemFS(vos.PermRW)
	mem.AddFile("file.txt", []byte("content"), vos.PermRO)

	// Mount
	t.Run("挂载存储并访问文件", func(t *testing.T) {
		userStory := "用户挂载一个新的存储位置，并想要访问其中的文件"
		if err := v.Mount("/test", mem); err != nil {
			t.Fatalf("%s: mount failed: %v", userStory, err)
		}

		// Verify accessible
		_, err := v.Stat(ctx, "/test/file.txt")
		if err != nil {
			t.Errorf("%s: stat failed after mount: %v", userStory, err)
		}
	})

	// Unmount
	t.Run("卸载存储后无法访问", func(t *testing.T) {
		userStory := "用户卸载存储位置后，应该无法再访问其中的文件"
		if err := v.Unmount("/test"); err != nil {
			t.Fatalf("%s: unmount failed: %v", userStory, err)
		}

		// Verify not accessible
		_, err := v.Stat(ctx, "/test/file.txt")
		if err == nil || !strings.Contains(err.Error(), vos.ErrNotFound.Error()) {
			t.Errorf("%s: got error %v, want %v", userStory, err, vos.ErrNotFound)
		}
	})

	// Unmount non-existent
	t.Run("卸载不存在的挂载点", func(t *testing.T) {
		userStory := "用户尝试卸载一个不存在的挂载点，应该收到错误"
		err := v.Unmount("/nonexistent")
		if err == nil || !strings.Contains(err.Error(), vos.ErrNotFound.Error()) {
			t.Errorf("%s: got error %v, want %v", userStory, err, vos.ErrNotFound)
		}
	})
}

// TestVOSVirtualDirectories 验证用户访问虚拟目录的场景。
// 用户故事：用户在文件系统中创建嵌套的挂载点，希望中间层目录自动存在。
// 用户不需要手动创建中间目录，只要挂载了子目录，父目录就会自动存在。
func TestVOSVirtualDirectories(t *testing.T) {
	ctx := context.Background()
	v := vos.New()

	// Mount at /a/b/c and /a/b/d
	v.Mount("/a/b/c", mounts.NewMemFS(vos.PermRW))
	v.Mount("/a/b/d", mounts.NewMemFS(vos.PermRW))

	// /a/b should exist as a virtual directory
	t.Run("访问中间层的虚拟目录", func(t *testing.T) {
		userStory := "用户想要查看一个没有显式创建但包含子挂载的目录"

		entry, err := v.Stat(ctx, "/a/b")
		if err != nil {
			t.Fatalf("%s: stat /a/b: %v", userStory, err)
		}
		if !entry.IsDir {
			t.Errorf("%s: /a/b should be a directory", userStory)
		}

		entry, err = v.Stat(ctx, "/a")
		if err != nil {
			t.Fatalf("%s: stat /a: %v", userStory, err)
		}
		if !entry.IsDir {
			t.Errorf("%s: /a should be a directory", userStory)
		}
	})

	// List should show child mounts
	t.Run("列出虚拟目录中的子挂载点", func(t *testing.T) {
		userStory := "用户想要查看虚拟目录下有哪些子挂载点"
		entries, err := v.List(ctx, "/a/b", vos.ListOpts{})
		if err != nil {
			t.Fatalf("%s: list /a/b: %v", userStory, err)
		}
		names := make(map[string]bool)
		for _, e := range entries {
			names[e.Name] = true
		}
		if !names["c"] || !names["d"] {
			t.Errorf("%s: list /a/b missing child mounts, got: %v", userStory, names)
		}
	})
}

// TestVOSFuncFSIntegration 验证用户通过 FuncFS 注册 Go 函数为可执行命令的场景。
// 用户故事：用户想要将自定义的 Go 函数注册为虚拟文件系统中的可执行命令。
// 用户希望这些函数可以通过 VOS 的统一接口执行，就像普通的二进制文件一样。
func TestVOSFuncFSIntegration(t *testing.T) {
	ctx := context.Background()
	v := vos.New()

	// Create FuncFS provider
	funcFS := mounts.NewFuncFS()

	// Register a greet function
	funcFS.RegisterFunc("greet", func(_ context.Context, args []string, stdin string) (string, error) {
		name := "World"
		if len(args) > 0 {
			name = strings.Join(args, " ")
		}
		return "Hello, " + name + "!\n", nil
	}, mounts.FuncMeta{
		Description: "Greet someone by name",
		Usage:       "greet [--name <name>]",
	})

	// Register an echo function
	funcFS.RegisterFunc("echo", func(_ context.Context, args []string, stdin string) (string, error) {
		result := strings.Join(args, " ")
		if stdin != "" {
			result += " | stdin: " + stdin
		}
		return result + "\n", nil
	}, mounts.FuncMeta{
		Description: "Echo arguments and optional stdin",
	})

	// Mount FuncFS (use /tools since /bin is already registered by builtins)
	if err := v.Mount("/tools", funcFS); err != nil {
		t.Fatal(err)
	}

	s := v.Shell("test")

	t.Run("列出已注册的函数", func(t *testing.T) {
		userStory := "用户想要查看已注册了哪些函数"
		result := s.Execute(ctx, "ls /bin")
		if result.Code != 0 {
			t.Errorf("%s: ls /bin failed: %s", userStory, result.Output)
		}
		if !strings.Contains(result.Output, "greet") {
			t.Errorf("%s: output missing 'greet': %s", userStory, result.Output)
		}
		if !strings.Contains(result.Output, "echo") {
			t.Errorf("%s: output missing 'echo': %s", userStory, result.Output)
		}
	})

	t.Run("查看函数的帮助信息", func(t *testing.T) {
		userStory := "用户想要了解某个函数的用途和使用方法"
		result := s.Execute(ctx, "read /tools/greet")
		if result.Code != 0 {
			t.Errorf("%s: read /tools/greet failed: %s", userStory, result.Output)
		}
		if !strings.Contains(result.Output, "greet") {
			t.Errorf("%s: help missing function name: %s", userStory, result.Output)
		}
		if !strings.Contains(result.Output, "Greet someone by name") {
			t.Errorf("%s: help missing description: %s", userStory, result.Output)
		}
	})

	t.Run("执行不带参数的函数", func(t *testing.T) {
		userStory := "用户想要直接调用函数，使用默认参数"
		result := s.Execute(ctx, "/tools/greet")
		if result.Code != 0 {
			t.Errorf("%s: execute failed: %s", userStory, result.Output)
		}
		if result.Output != "Hello, World!\n" {
			t.Errorf("%s: output = %q, want 'Hello, World!\\n'", userStory, result.Output)
		}
	})

	t.Run("执行带参数的函数", func(t *testing.T) {
		userStory := "用户想要向函数传递参数"
		result := s.Execute(ctx, "/tools/greet Alice Bob")
		if result.Code != 0 {
			t.Errorf("%s: execute failed: %s", userStory, result.Output)
		}
		if result.Output != "Hello, Alice Bob!\n" {
			t.Errorf("%s: output = %q, want 'Hello, Alice Bob!\\n'", userStory, result.Output)
		}
	})

	t.Run("执行能处理 stdin 的函数", func(t *testing.T) {
		userStory := "用户想要通过管道向函数传递数据"
		// Write test data to memfs
		mem := mounts.NewMemFS(vos.PermRW)
		mem.AddFile("data.txt", []byte("from stdin"), vos.PermRO)
		v.Mount("/tmp", mem)

		// Pipe: read /tmp/data.txt | /tools/echo process
		result := s.Execute(ctx, "read /tmp/data.txt | /tools/echo")
		if result.Code != 0 {
			t.Errorf("%s: pipe execute failed: %s", userStory, result.Output)
		}
		if !strings.Contains(result.Output, "from stdin") {
			t.Errorf("%s: output missing stdin data: %s", userStory, result.Output)
		}
	})

	t.Run("动态注册新函数", func(t *testing.T) {
		userStory := "用户想要在运行时添加新的函数"

		// Register a new function
		funcFS.RegisterFunc("reverse", func(_ context.Context, args []string, stdin string) (string, error) {
			input := strings.Join(args, " ")
			runes := []rune(input)
			for i, j := 0, len(runes)-1; i < j; i, j = i+1, j-1 {
				runes[i], runes[j] = runes[j], runes[i]
			}
			return string(runes) + "\n", nil
		}, mounts.FuncMeta{
			Description: "Reverse the input string",
		})

		// Execute newly registered function
		result := s.Execute(ctx, "/tools/reverse hello")
		if result.Code != 0 {
			t.Errorf("%s: execute failed: %s", userStory, result.Output)
		}
		if result.Output != "olleh\n" {
			t.Errorf("%s: output = %q, want 'olleh\\n'", userStory, result.Output)
		}

		// Verify it appears in listing
		listResult := s.Execute(ctx, "ls /bin")
		if !strings.Contains(listResult.Output, "reverse") {
			t.Errorf("%s: new function not in listing: %s", userStory, listResult.Output)
		}
	})

	t.Run("注销函数后无法访问", func(t *testing.T) {
		userStory := "用户想要移除不再需要的函数"

		// Unregister a function
		removed := funcFS.UnregisterFunc("greet")
		if !removed {
			t.Errorf("%s: unregister should return true", userStory)
		}

		// Verify it's no longer accessible
		result := s.Execute(ctx, "/tools/greet")
		if result.Code == 0 {
			t.Errorf("%s: execute should fail after unregister", userStory)
		}
		// Error comes from VOS path resolution, not "error:" format
		if !strings.Contains(result.Output, "not found") {
			t.Errorf("%s: error message missing: %s", userStory, result.Output)
		}

		// Verify it's gone from listing
		listResult := s.Execute(ctx, "ls /bin")
		if strings.Contains(listResult.Output, "greet") {
			t.Errorf("%s: unregistered function still in listing: %s", userStory, listResult.Output)
		}
	})
}
