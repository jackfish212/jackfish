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

// tempDB creates a temporary database file and returns its path.
// The caller is responsible for cleaning up the file.
func tempDB(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	return filepath.Join(dir, "test.db")
}

// TestNewSQLiteFS 验证用户创建基于 SQLite 的文件系统的场景。
// 用户故事：用户需要一个持久化存储的文件系统，数据保存在 SQLite 数据库中，
// 这样数据可以跨程序运行保持不变。
func TestNewSQLiteFS(t *testing.T) {
	dbPath := tempDB(t)

	// 用户创建了一个有读写权限的 SQLite 文件系统
	fs, err := NewSQLiteFS(dbPath, types.PermRW)
	if err != nil {
		t.Fatalf("创建 SQLite 文件系统失败: %v", err)
	}
	defer fs.Close()

	if fs == nil {
		t.Fatal("文件系统为 nil")
	}
	// 用户希望确保这个文件系统有正确的默认权限
	if fs.perm != types.PermRW {
		t.Errorf("权限设置错误，期望 %v，实际 %v", types.PermRW, fs.perm)
	}
}

// TestSQLiteFSInitDB 验证初始化数据库表结构的场景。
// 用户故事：首次使用 SQLite 文件系统时，系统应该自动创建所需的表结构。
func TestSQLiteFSInitDB(t *testing.T) {
	dbPath := tempDB(t)

	// 用户首次创建 SQLite 文件系统
	fs, err := NewSQLiteFS(dbPath, types.PermRW)
	if err != nil {
		t.Fatalf("创建文件系统失败: %v", err)
	}
	defer fs.Close()

	// 用户验证数据库文件已创建
	if _, err := os.Stat(dbPath); os.IsNotExist(err) {
		t.Error("数据库文件未创建")
	}

	// 用户再次打开同一个数据库，应该成功
	fs2, err := NewSQLiteFS(dbPath, types.PermRW)
	if err != nil {
		t.Fatalf("再次打开数据库失败: %v", err)
	}
	defer fs2.Close()
}

// TestSQLiteFSWrite 验证用户向文件系统写入文件的场景。
// 用户故事：用户想要创建一个新文件并写入内容，内容应该保存在数据库中。
func TestSQLiteFSWrite(t *testing.T) {
	ctx := context.Background()
	dbPath := tempDB(t)

	t.Run("向有写权限的文件系统写入", func(t *testing.T) {
		userStory := "用户想要创建一个新文件并写入内容"
		fs, err := NewSQLiteFS(dbPath, types.PermRW)
		if err != nil {
			t.Fatalf("创建文件系统失败: %v", err)
		}
		defer fs.Close()

		content := strings.NewReader("hello, sqlite fs!")
		err = fs.Write(ctx, "test.txt", content)
		if err != nil {
			t.Fatalf("%s: 写入失败: %v", userStory, err)
		}

		// 验证文件已写入
		entry, err := fs.Stat(ctx, "test.txt")
		if err != nil {
			t.Fatalf("%s: 验证写入失败: %v", userStory, err)
		}
		if entry.IsDir {
			t.Errorf("%s: 写入的条目不应该是目录", userStory)
		}
		if entry.Size != 17 {
			t.Errorf("%s: 文件大小错误，期望 17，实际 %d", userStory, entry.Size)
		}
	})

	t.Run("向无写权限的文件系统写入", func(t *testing.T) {
		userStory := "用户的文件系统是只读的，无法写入"
		fs, err := NewSQLiteFS(dbPath, types.PermRO)
		if err != nil {
			t.Fatalf("创建文件系统失败: %v", err)
		}
		defer fs.Close()

		content := strings.NewReader("content")
		err = fs.Write(ctx, "file.txt", content)
		if err == nil || !strings.Contains(err.Error(), types.ErrNotWritable.Error()) {
			t.Errorf("%s: 期望错误 %v，实际 %v", userStory, types.ErrNotWritable, err)
		}
	})

	t.Run("覆盖已存在的文件", func(t *testing.T) {
		userStory := "用户想要更新现有文件的内容"
		fs, err := NewSQLiteFS(dbPath, types.PermRW)
		if err != nil {
			t.Fatalf("创建文件系统失败: %v", err)
		}
		defer fs.Close()

		// 先写入初始内容
		fs.Write(ctx, "existing.txt", strings.NewReader("old content"))

		newContent := strings.NewReader("new content")
		err = fs.Write(ctx, "existing.txt", newContent)
		if err != nil {
			t.Fatalf("%s: 覆盖失败: %v", userStory, err)
		}

		// 验证内容已更新
		rc, _ := fs.Open(ctx, "existing.txt")
		content, _ := io.ReadAll(rc)
		rc.Close()
		if string(content) != "new content" {
			t.Errorf("%s: 内容未更新，期望 'new content'，实际 %q", userStory, string(content))
		}
	})

	t.Run("写入带目录层级的文件", func(t *testing.T) {
		userStory := "用户想要在子目录中创建文件"
		fs, err := NewSQLiteFS(dbPath, types.PermRW)
		if err != nil {
			t.Fatalf("创建文件系统失败: %v", err)
		}
		defer fs.Close()

		content := strings.NewReader("nested file content")
		err = fs.Write(ctx, "subdir/nested.txt", content)
		if err != nil {
			t.Fatalf("%s: 写入失败: %v", userStory, err)
		}

		// 验证文件可访问
		entry, err := fs.Stat(ctx, "subdir/nested.txt")
		if err != nil {
			t.Fatalf("%s: 文件未找到: %v", userStory, err)
		}
		if entry.Name != "nested.txt" {
			t.Errorf("%s: 文件名错误，期望 nested.txt，实际 %q", userStory, entry.Name)
		}
	})
}

// TestSQLiteFSStat 验证用户查询文件信息的场景。
// 用户故事：用户想要查看某个文件或目录的详细信息。
func TestSQLiteFSStat(t *testing.T) {
	ctx := context.Background()

	t.Run("查看已存在的文件信息", func(t *testing.T) {
		dbPath := tempDB(t)
		userStory := "用户写入了一个文件后，想要查看它的详细信息"
		fs, err := NewSQLiteFS(dbPath, types.PermRW)
		if err != nil {
			t.Fatalf("创建文件系统失败: %v", err)
		}
		defer fs.Close()

		fs.Write(ctx, "test.txt", strings.NewReader("content"))

		entry, err := fs.Stat(ctx, "test.txt")
		if err != nil {
			t.Fatalf("%s: %v", userStory, err)
		}

		if entry.Name != "test.txt" {
			t.Errorf("%s: 文件名错误，期望 test.txt，实际 %q", userStory, entry.Name)
		}
		if entry.IsDir {
			t.Errorf("%s: 文件不应该是目录", userStory)
		}
		if entry.Size != 7 {
			t.Errorf("%s: 文件大小错误，期望 7，实际 %d", userStory, entry.Size)
		}
		if !entry.Perm.CanRead() {
			t.Errorf("%s: 文件应该是可读的", userStory)
		}
	})

	t.Run("查看目录信息", func(t *testing.T) {
		dbPath := tempDB(t)
		userStory := "用户创建了子目录中的文件后，想要查看目录信息"
		fs, err := NewSQLiteFS(dbPath, types.PermRW)
		if err != nil {
			t.Fatalf("创建文件系统失败: %v", err)
		}
		defer fs.Close()

		fs.Write(ctx, "mydir/file.txt", strings.NewReader("content"))

		entry, err := fs.Stat(ctx, "mydir")
		if err != nil {
			t.Fatalf("%s: %v", userStory, err)
		}

		if !entry.IsDir {
			t.Errorf("%s: 应该是目录", userStory)
		}
	})

	t.Run("查看根目录", func(t *testing.T) {
		dbPath := tempDB(t)
		userStory := "用户查看根目录，应该总是能访问"
		fs, err := NewSQLiteFS(dbPath, types.PermRW)
		if err != nil {
			t.Fatalf("创建文件系统失败: %v", err)
		}
		defer fs.Close()

		entry, err := fs.Stat(ctx, "")
		if err != nil {
			t.Fatalf("%s: %v", userStory, err)
		}

		if !entry.IsDir {
			t.Errorf("%s: 根目录应该是目录", userStory)
		}
	})

	t.Run("查看不存在的文件", func(t *testing.T) {
		dbPath := tempDB(t)
		userStory := "用户尝试查看一个不存在的文件，应该收到错误"
		fs, err := NewSQLiteFS(dbPath, types.PermRW)
		if err != nil {
			t.Fatalf("创建文件系统失败: %v", err)
		}
		defer fs.Close()

		_, err = fs.Stat(ctx, "nonexistent.txt")
		if err == nil || !strings.Contains(err.Error(), types.ErrNotFound.Error()) {
			t.Errorf("%s: 期望错误 %v，实际 %v", userStory, types.ErrNotFound, err)
		}
	})

	t.Run("带前导斜杠的路径", func(t *testing.T) {
		dbPath := tempDB(t)
		userStory := "用户输入的路径带有前导斜杠，系统应该能正确处理"
		fs, err := NewSQLiteFS(dbPath, types.PermRW)
		if err != nil {
			t.Fatalf("创建文件系统失败: %v", err)
		}
		defer fs.Close()

		fs.Write(ctx, "test.txt", strings.NewReader("content"))

		entry, err := fs.Stat(ctx, "/test.txt")
		if err != nil {
			t.Fatalf("%s: %v", userStory, err)
		}
		if entry.Name != "test.txt" {
			t.Errorf("%s: 文件名错误", userStory)
		}
	})
}

// TestSQLiteFSList 验证用户列出目录内容的场景。
// 用户故事：用户想要查看某个文件夹里有什么文件和子文件夹。
func TestSQLiteFSList(t *testing.T) {
	ctx := context.Background()

	t.Run("列出根目录内容", func(t *testing.T) {
		dbPath := tempDB(t)
		userStory := "用户查看根目录里有什么文件和文件夹"
		fs, err := NewSQLiteFS(dbPath, types.PermRW)
		if err != nil {
			t.Fatalf("创建文件系统失败: %v", err)
		}
		defer fs.Close()

		fs.Write(ctx, "file1.txt", strings.NewReader("content1"))
		fs.Write(ctx, "file2.txt", strings.NewReader("content2"))
		fs.Write(ctx, "subdir/nested.txt", strings.NewReader("nested"))

		entries, err := fs.List(ctx, "", types.ListOpts{})
		if err != nil {
			t.Fatalf("%s: %v", userStory, err)
		}

		if len(entries) != 3 {
			t.Errorf("%s: 期望 3 个条目，实际 %d", userStory, len(entries))
		}

		nameMap := make(map[string]bool)
		for _, e := range entries {
			nameMap[e.Name] = true
		}
		for _, want := range []string{"file1.txt", "file2.txt", "subdir"} {
			if !nameMap[want] {
				t.Errorf("%s: 期望的条目 %q 未找到", userStory, want)
			}
		}
	})

	t.Run("列出子目录内容", func(t *testing.T) {
		dbPath := tempDB(t)
		userStory := "用户进入子目录查看里面的文件"
		fs, err := NewSQLiteFS(dbPath, types.PermRW)
		if err != nil {
			t.Fatalf("创建文件系统失败: %v", err)
		}
		defer fs.Close()

		fs.Write(ctx, "subdir/file1.txt", strings.NewReader("content1"))
		fs.Write(ctx, "subdir/file2.txt", strings.NewReader("content2"))

		entries, err := fs.List(ctx, "subdir", types.ListOpts{})
		if err != nil {
			t.Fatalf("%s: %v", userStory, err)
		}

		if len(entries) != 2 {
			t.Errorf("%s: 期望 2 个条目，实际 %d", userStory, len(entries))
		}
	})

	t.Run("列出不存在的目录", func(t *testing.T) {
		dbPath := tempDB(t)
		userStory := "用户尝试列出一个不存在的目录，应该收到错误"
		fs, err := NewSQLiteFS(dbPath, types.PermRW)
		if err != nil {
			t.Fatalf("创建文件系统失败: %v", err)
		}
		defer fs.Close()

		_, err = fs.List(ctx, "nonexistent", types.ListOpts{})
		if err == nil || !strings.Contains(err.Error(), types.ErrNotFound.Error()) {
			t.Errorf("%s: 期望错误 %v，实际 %v", userStory, types.ErrNotFound, err)
		}
	})
}

// TestSQLiteFSOpen 验证用户打开并读取文件内容的场景。
// 用户故事：用户想要读取之前保存的文件内容。
func TestSQLiteFSOpen(t *testing.T) {
	ctx := context.Background()

	t.Run("打开已存在的文件", func(t *testing.T) {
		dbPath := tempDB(t)
		userStory := "用户打开一个有内容的文件"
		fs, err := NewSQLiteFS(dbPath, types.PermRW)
		if err != nil {
			t.Fatalf("创建文件系统失败: %v", err)
		}
		defer fs.Close()

		fs.Write(ctx, "test.txt", strings.NewReader("hello, world!"))

		rc, err := fs.Open(ctx, "test.txt")
		if err != nil {
			t.Fatalf("%s: %v", userStory, err)
		}
		defer rc.Close()

		content, err := io.ReadAll(rc)
		if err != nil {
			t.Fatalf("%s: 读取失败: %v", userStory, err)
		}
		if string(content) != "hello, world!" {
			t.Errorf("%s: 内容不匹配，期望 'hello, world!'，实际 %q", userStory, string(content))
		}
	})

	t.Run("打开不存在的文件", func(t *testing.T) {
		dbPath := tempDB(t)
		userStory := "用户尝试打开一个不存在的文件，应该收到错误"
		fs, err := NewSQLiteFS(dbPath, types.PermRW)
		if err != nil {
			t.Fatalf("创建文件系统失败: %v", err)
		}
		defer fs.Close()

		_, err = fs.Open(ctx, "missing.txt")
		if err == nil || !strings.Contains(err.Error(), types.ErrNotFound.Error()) {
			t.Errorf("%s: 期望错误 %v，实际 %v", userStory, types.ErrNotFound, err)
		}
	})

	t.Run("读取嵌套目录中的文件", func(t *testing.T) {
		dbPath := tempDB(t)
		userStory := "用户读取子目录中的文件"
		fs, err := NewSQLiteFS(dbPath, types.PermRW)
		if err != nil {
			t.Fatalf("创建文件系统失败: %v", err)
		}
		defer fs.Close()

		fs.Write(ctx, "a/b/c.txt", strings.NewReader("deep content"))

		rc, err := fs.Open(ctx, "a/b/c.txt")
		if err != nil {
			t.Fatalf("%s: %v", userStory, err)
		}
		defer rc.Close()

		content, _ := io.ReadAll(rc)
		if string(content) != "deep content" {
			t.Errorf("%s: 内容不匹配", userStory)
		}
	})
}

// TestSQLiteFSPersistence 验证数据持久化的场景。
// 用户故事：用户写入数据后关闭文件系统，再次打开时数据应该仍然存在。
func TestSQLiteFSPersistence(t *testing.T) {
	ctx := context.Background()

	t.Run("数据跨会话保持", func(t *testing.T) {
		dbPath := tempDB(t)
		userStory := "用户写入数据后关闭，再次打开时数据仍然存在"

		// 第一次会话：写入数据
		fs1, err := NewSQLiteFS(dbPath, types.PermRW)
		if err != nil {
			t.Fatalf("创建文件系统失败: %v", err)
		}
		fs1.Write(ctx, "persistent.txt", strings.NewReader("I will persist!"))
		fs1.Write(ctx, "data/file.bin", strings.NewReader("binary data"))
		fs1.Close()

		// 第二次会话：读取数据
		fs2, err := NewSQLiteFS(dbPath, types.PermRW)
		if err != nil {
			t.Fatalf("再次打开文件系统失败: %v", err)
		}
		defer fs2.Close()

		rc, err := fs2.Open(ctx, "persistent.txt")
		if err != nil {
			t.Fatalf("%s: 无法读取持久化文件: %v", userStory, err)
		}
		content, _ := io.ReadAll(rc)
		rc.Close()

		if string(content) != "I will persist!" {
			t.Errorf("%s: 持久化内容不正确，期望 'I will persist!'，实际 %q", userStory, string(content))
		}

		// 验证嵌套文件也持久化了
		entry, err := fs2.Stat(ctx, "data/file.bin")
		if err != nil {
			t.Fatalf("%s: 嵌套文件未持久化: %v", userStory, err)
		}
		if entry.Size != 11 {
			t.Errorf("%s: 嵌套文件大小错误，期望 11，实际 %d", userStory, entry.Size)
		}
	})
}

// TestSQLiteFSDelete 验证用户删除文件或目录的场景。
// 用户故事：用户想要删除不再需要的文件。
func TestSQLiteFSDelete(t *testing.T) {
	ctx := context.Background()

	t.Run("删除已存在的文件", func(t *testing.T) {
		dbPath := tempDB(t)
		userStory := "用户删除一个不再需要的文件"
		fs, err := NewSQLiteFS(dbPath, types.PermRW)
		if err != nil {
			t.Fatalf("创建文件系统失败: %v", err)
		}
		defer fs.Close()

		fs.Write(ctx, "toberemoved.txt", strings.NewReader("delete me"))

		// 验证文件存在
		_, err = fs.Stat(ctx, "toberemoved.txt")
		if err != nil {
			t.Fatalf("%s: 文件应该存在: %v", userStory, err)
		}

		// 删除文件
		err = fs.Delete(ctx, "toberemoved.txt")
		if err != nil {
			t.Fatalf("%s: 删除失败: %v", userStory, err)
		}

		// 验证文件已删除
		_, err = fs.Stat(ctx, "toberemoved.txt")
		if err == nil || !strings.Contains(err.Error(), types.ErrNotFound.Error()) {
			t.Errorf("%s: 文件应该已删除", userStory)
		}
	})

	t.Run("删除不存在的文件", func(t *testing.T) {
		dbPath := tempDB(t)
		userStory := "用户尝试删除一个不存在的文件"
		fs, err := NewSQLiteFS(dbPath, types.PermRW)
		if err != nil {
			t.Fatalf("创建文件系统失败: %v", err)
		}
		defer fs.Close()

		err = fs.Delete(ctx, "nonexistent.txt")
		if err == nil || !strings.Contains(err.Error(), types.ErrNotFound.Error()) {
			t.Errorf("%s: 期望错误 %v，实际 %v", userStory, types.ErrNotFound, err)
		}
	})

	t.Run("删除目录及其内容", func(t *testing.T) {
		dbPath := tempDB(t)
		userStory := "用户删除一个目录，目录下的所有文件也应该被删除"
		fs, err := NewSQLiteFS(dbPath, types.PermRW)
		if err != nil {
			t.Fatalf("创建文件系统失败: %v", err)
		}
		defer fs.Close()

		fs.Write(ctx, "dir/file1.txt", strings.NewReader("content1"))
		fs.Write(ctx, "dir/file2.txt", strings.NewReader("content2"))
		fs.Write(ctx, "dir/subdir/nested.txt", strings.NewReader("nested"))

		// 删除目录
		err = fs.Delete(ctx, "dir")
		if err != nil {
			t.Fatalf("%s: 删除目录失败: %v", userStory, err)
		}

		// 验证目录和子文件都已删除
		_, err = fs.Stat(ctx, "dir")
		if err == nil || !strings.Contains(err.Error(), types.ErrNotFound.Error()) {
			t.Errorf("%s: 目录应该已删除", userStory)
		}
		_, err = fs.Stat(ctx, "dir/file1.txt")
		if err == nil || !strings.Contains(err.Error(), types.ErrNotFound.Error()) {
			t.Errorf("%s: 子文件应该已删除", userStory)
		}
	})
}
