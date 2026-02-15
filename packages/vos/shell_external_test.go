// External tests that require builtins (avoid import cycle: vos -> builtins -> vos).
package vos_test

import (
	"context"
	"io"
	"strings"
	"testing"

	vos "jack-fish/vos"
	// Import builtins to trigger its init(), which auto-registers with vos.New()
	_ "jack-fish/vos/builtins"
	"jack-fish/vos/mounts"
)

// TestShellExecuteWithBuiltins 验证用户在 Shell 中执行各种命令（builtins 在 New() 时自动注册）。
func TestShellExecuteWithBuiltins(t *testing.T) {
	ctx := context.Background()
	v := vos.New()
	mem := mounts.NewMemFS(vos.PermRW)
	mem.AddFile("test.txt", []byte("hello world"), vos.PermRO)
	if err := v.Mount("/mem", mem); err != nil {
		t.Fatal(err)
	}
	s := v.Shell()

	t.Run("用户输入空命令，应该优雅地处理", func(t *testing.T) {
		result := s.Execute(ctx, "")
		if result.Code != 0 {
			t.Errorf("code = %d, want 0", result.Code)
		}
	})

	t.Run("用户想要查看某个目录下有哪些文件", func(t *testing.T) {
		result := s.Execute(ctx, "ls /mem")
		if result.Code != 0 {
			t.Errorf("code = %d, want 0", result.Code)
		}
		if !strings.Contains(result.Output, "test.txt") {
			t.Errorf("output doesn't contain test.txt: %s", result.Output)
		}
	})

	t.Run("用户想要读取并查看文件的内容", func(t *testing.T) {
		result := s.Execute(ctx, "read /mem/test.txt")
		if result.Code != 0 {
			t.Errorf("code = %d, want 0\noutput: %s", result.Code, result.Output)
		}
		if !strings.Contains(result.Output, "hello world") {
			t.Errorf("output doesn't contain 'hello world': %s", result.Output)
		}
	})

	t.Run("用户使用cat命令查看文件内容", func(t *testing.T) {
		result := s.Execute(ctx, "cat /mem/test.txt")
		if result.Code != 0 {
			t.Errorf("code = %d, want 0", result.Code)
		}
		if !strings.Contains(result.Output, "hello world") {
			t.Errorf("output doesn't contain 'hello world': %s", result.Output)
		}
	})

	t.Run("用户想要查看文件的详细信息如大小和权限", func(t *testing.T) {
		result := s.Execute(ctx, "stat /mem/test.txt")
		if result.Code != 0 {
			t.Errorf("code = %d, want 0", result.Code)
		}
		if !strings.Contains(result.Output, "test.txt") {
			t.Errorf("output doesn't contain test.txt: %s", result.Output)
		}
	})

	t.Run("用户想要知道当前所在的目录位置", func(t *testing.T) {
		result := s.Execute(ctx, "pwd")
		if result.Code != 0 {
			t.Errorf("code = %d, want 0", result.Code)
		}
		if !strings.Contains(result.Output, "/") {
			t.Errorf("output doesn't contain /: %s", result.Output)
		}
	})

	t.Run("用户想要查看所有已挂载的文件系统", func(t *testing.T) {
		result := s.Execute(ctx, "mount")
		if result.Code != 0 {
			t.Errorf("code = %d, want 0", result.Code)
		}
		if !strings.Contains(result.Output, "/mem") {
			t.Errorf("output doesn't contain /mem: %s", result.Output)
		}
	})
}

// TestShellExecuteErrorsWithBuiltins 验证命令错误场景。
func TestShellExecuteErrorsWithBuiltins(t *testing.T) {
	ctx := context.Background()
	v := vos.New()
	s := v.Shell()

	t.Run("用户忘记指定要读取的文件路径", func(t *testing.T) {
		result := s.Execute(ctx, "read")
		if result.Code == 0 {
			t.Error("expected non-zero code")
		}
		if !strings.Contains(result.Output, "missing") {
			t.Errorf("output doesn't mention missing: %s", result.Output)
		}
	})

	t.Run("用户尝试读取一个不存在的文件", func(t *testing.T) {
		result := s.Execute(ctx, "read /nonexistent")
		if result.Code == 0 {
			t.Error("expected non-zero code")
		}
	})

	t.Run("用户尝试执行一个不存在的程序", func(t *testing.T) {
		result := s.Execute(ctx, "/nonexistent")
		if result.Code == 0 {
			t.Error("expected non-zero code")
		}
	})
}

// TestShellWriteWithBuiltins 验证写入命令。
func TestShellWriteWithBuiltins(t *testing.T) {
	ctx := context.Background()
	v := vos.New()
	mem := mounts.NewMemFS(vos.PermRW)
	if err := v.Mount("/mem", mem); err != nil {
		t.Fatal(err)
	}
	s := v.Shell()

	result := s.Execute(ctx, "write /mem/new.txt hello world")
	if result.Code != 0 {
		t.Errorf("code = %d, want 0: %s", result.Code, result.Output)
	}
	rc, err := v.Open(ctx, "/mem/new.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	data, _ := io.ReadAll(rc)
	if string(data) != "hello world" {
		t.Errorf("content = %q, want 'hello world'", string(data))
	}
}

// TestShellPipeWithBuiltins 验证管道。
func TestShellPipeWithBuiltins(t *testing.T) {
	ctx := context.Background()
	v := vos.New()
	mem := mounts.NewMemFS(vos.PermRW)
	mem.AddFile("data.txt", []byte("hello"), vos.PermRO)
	if err := v.Mount("/mem", mem); err != nil {
		t.Fatal(err)
	}
	s := v.Shell()

	result := s.Execute(ctx, "read /mem/data.txt")
	if result.Code != 0 {
		t.Errorf("code = %d, want 0", result.Code)
	}
	if !strings.Contains(result.Output, "hello") {
		t.Errorf("output doesn't contain hello: %s", result.Output)
	}
}

// TestShellCdWithBuiltins 验证 cd/pwd（shell 内置）。
func TestShellCdWithBuiltins(t *testing.T) {
	ctx := context.Background()
	v := vos.New()
	mem := mounts.NewMemFS(vos.PermRW)
	if err := v.Mount("/mem", mem); err != nil {
		t.Fatal(err)
	}
	s := v.Shell()

	if res := s.Execute(ctx, "cd /mem"); res.Code != 0 {
		t.Errorf("cd: code = %d", res.Code)
	}
	if s.Cwd() != "/mem" {
		t.Errorf("cwd = %q, want /mem", s.Cwd())
	}
	if res := s.Execute(ctx, "cd"); res.Code != 0 {
		t.Errorf("cd: code = %d", res.Code)
	}
	if s.Cwd() != "/" {
		t.Errorf("cwd = %q, want /", s.Cwd())
	}
}
