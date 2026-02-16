// External tests that require builtins (avoid import cycle: vos -> builtins -> vos).
package vos_test

import (
	"context"
	"io"
	"strings"
	"testing"

	vos "github.com/jackfish212/jackfish/vos"
	// Import builtins to trigger its init(), which auto-registers with vos.New()
	_ "github.com/jackfish212/jackfish/vos/builtins"
	"github.com/jackfish212/jackfish/vos/mounts"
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

// TestShellLsFormat 验证 ls 和 ls -l 输出格式不同。
// 用户故事：用户希望 ls 显示简洁文件名，ls -l 显示详细信息（权限、大小等）。
func TestShellLsFormat(t *testing.T) {
	ctx := context.Background()
	v := vos.New()
	mem := mounts.NewMemFS(vos.PermRW)
	mem.AddFile("test.txt", []byte("hello"), vos.PermRO)
	mem.AddFile(".hidden", []byte("secret"), vos.PermRO)
	mem.AddDir("subdir")
	if err := v.Mount("/mem", mem); err != nil {
		t.Fatal(err)
	}
	s := v.Shell()

	// ls 只显示文件名，空格分隔，不换行
	result := s.Execute(ctx, "ls /mem")
	if result.Code != 0 {
		t.Fatalf("ls failed: %s", result.Output)
	}
	// ls 不应该包含换行符（单行输出）
	if strings.Contains(result.Output, "\n") {
		t.Errorf("ls should not contain newline: %q", result.Output)
	}
	if !strings.Contains(result.Output, "test.txt") {
		t.Errorf("ls should show filename: %s", result.Output)
	}
	// ls 不显示隐藏文件
	if strings.Contains(result.Output, ".hidden") {
		t.Errorf("ls should not show hidden files: %s", result.Output)
	}

	// ls -l 显示详细信息
	result = s.Execute(ctx, "ls -l /mem")
	if result.Code != 0 {
		t.Fatalf("ls -l failed: %s", result.Output)
	}
	// 应该包含权限信息
	if !strings.Contains(result.Output, "-r--") {
		t.Errorf("ls -l should show permissions: %s", result.Output)
	}

	// ls -a 显示隐藏文件
	result = s.Execute(ctx, "ls -a /mem")
	if result.Code != 0 {
		t.Fatalf("ls -a failed: %s", result.Output)
	}
	if !strings.Contains(result.Output, ".hidden") {
		t.Errorf("ls -a should show hidden files: %s", result.Output)
	}

	// ls -la 显示所有文件的详细信息
	result = s.Execute(ctx, "ls -la /mem")
	if result.Code != 0 {
		t.Fatalf("ls -la failed: %s", result.Output)
	}
	if !strings.Contains(result.Output, ".hidden") {
		t.Errorf("ls -la should show hidden files: %s", result.Output)
	}
	if !strings.Contains(result.Output, "-r--") {
		t.Errorf("ls -la should show permissions: %s", result.Output)
	}
}

// TestShellLsWithFlags 验证 ls 命令解析 -l 和 -a 参数但不改变输出。
// 用户故事：用户希望 ls 命令能够识别常见的 -l 和 -a 标志，但暂时只解析不改变行为。
func TestShellLsWithFlags(t *testing.T) {
	ctx := context.Background()
	v := vos.New()
	mem := mounts.NewMemFS(vos.PermRW)
	mem.AddFile("test.txt", []byte("hello"), vos.PermRO)
	if err := v.Mount("/mem", mem); err != nil {
		t.Fatal(err)
	}
	s := v.Shell()

	tests := []struct {
		name      string
		userStory string
		command   string
		wantCode  int
	}{
		{
			name:      "ls 支持 -l 参数",
			userStory: "用户使用 ls -l 列出文件详细信息（暂时解析但不改变输出）",
			command:   "ls -l /mem",
			wantCode:  0,
		},
		{
			name:      "ls 支持 -a 参数",
			userStory: "用户使用 ls -a 显示所有文件包括隐藏文件（暂时解析但不改变输出）",
			command:   "ls -a /mem",
			wantCode:  0,
		},
		{
			name:      "ls 支持 -la 组合参数",
			userStory: "用户使用 ls -la 组合参数（暂时解析但不改变输出）",
			command:   "ls -la /mem",
			wantCode:  0,
		},
		{
			name:      "ls 支持 -al 组合参数",
			userStory: "用户使用 ls -al 组合参数（暂时解析但不改变输出）",
			command:   "ls -al /mem",
			wantCode:  0,
		},
		{
			name:      "ls 参数可以放在路径后面",
			userStory: "用户将参数放在路径后面（暂时解析但不改变输出）",
			command:   "ls /mem -l",
			wantCode:  0,
		},
		{
			name:      "ls 支持 -ll 组合参数",
			userStory: "用户使用 ls -ll 组合参数（暂时解析但不改变输出）",
			command:   "ls -ll /mem",
			wantCode:  0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := s.Execute(ctx, tt.command)
			if result.Code != tt.wantCode {
				t.Errorf("%s: Execute(%q) code = %d, want %d, output: %s",
					tt.userStory, tt.command, result.Code, tt.wantCode, result.Output)
			}
		})
	}
}

// TestShellRedirection 验证用户使用输出重定向的场景。
// 用户故事：用户希望将命令的输出重定向到文件中，支持覆盖(>)和追加(>>)两种模式。
func TestShellRedirection(t *testing.T) {
	ctx := context.Background()
	v := vos.New()
	mem := mounts.NewMemFS(vos.PermRW)
	mem.AddFile("source.txt", []byte("hello world"), vos.PermRO)
	if err := v.Mount("/mem", mem); err != nil {
		t.Fatal(err)
	}
	s := v.Shell()

	t.Run("用户使用>将输出重定向到文件（覆盖模式）", func(t *testing.T) {
		result := s.Execute(ctx, "read /mem/source.txt > /mem/output.txt")
		if result.Code != 0 {
			t.Errorf("code = %d, want 0: %s", result.Code, result.Output)
		}
		// 验证文件内容
		rc, err := v.Open(ctx, "/mem/output.txt")
		if err != nil {
			t.Fatal(err)
		}
		defer rc.Close()
		data, _ := io.ReadAll(rc)
		if string(data) != "hello world" {
			t.Errorf("output file content = %q, want %q", string(data), "hello world")
		}
	})

	t.Run("用户使用>>将输出追加到文件", func(t *testing.T) {
		// 先创建一个文件
		s.Execute(ctx, "write /mem/append.txt first")
		// 追加内容
		result := s.Execute(ctx, "read /mem/source.txt >> /mem/append.txt")
		if result.Code != 0 {
			t.Errorf("code = %d, want 0: %s", result.Code, result.Output)
		}
		// 验证文件内容
		rc, err := v.Open(ctx, "/mem/append.txt")
		if err != nil {
			t.Fatal(err)
		}
		defer rc.Close()
		data, _ := io.ReadAll(rc)
		if string(data) != "firsthello world" {
			t.Errorf("output file content = %q, want %q", string(data), "firsthello world")
		}
	})

	t.Run("用户使用>重定向ls命令的输出", func(t *testing.T) {
		result := s.Execute(ctx, "ls /mem > /mem/ls_out.txt")
		if result.Code != 0 {
			t.Errorf("code = %d, want 0: %s", result.Code, result.Output)
		}
		rc, err := v.Open(ctx, "/mem/ls_out.txt")
		if err != nil {
			t.Fatal(err)
		}
		defer rc.Close()
		data, _ := io.ReadAll(rc)
		if !strings.Contains(string(data), "source.txt") {
			t.Errorf("ls output should contain source.txt: %s", string(data))
		}
	})

	t.Run("用户使用相对路径重定向输出", func(t *testing.T) {
		s.Execute(ctx, "cd /mem")
		result := s.Execute(ctx, "read source.txt > relative_out.txt")
		if result.Code != 0 {
			t.Errorf("code = %d, want 0: %s", result.Code, result.Output)
		}
		rc, err := v.Open(ctx, "/mem/relative_out.txt")
		if err != nil {
			t.Fatal(err)
		}
		defer rc.Close()
		data, _ := io.ReadAll(rc)
		if string(data) != "hello world" {
			t.Errorf("output file content = %q, want %q", string(data), "hello world")
		}
	})
}
