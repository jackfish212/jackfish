package vos

import (
	"context"
	"testing"
)

// TestNewShell 验证用户创建一个新的Shell交互环境的场景。
// 用户故事：用户想要在虚拟文件系统中创建一个命令行界面，用来执行各种文件操作。
func TestNewShell(t *testing.T) {
	v := New()
	s := NewShell(v, "root")
	if s == nil {
		t.Fatal("NewShell returned nil")
	}
	if s.vos != v {
		t.Error("shell not bound to v")
	}
	if s.Cwd() != "/" {
		t.Errorf("cwd = %q, want /", s.Cwd())
	}
}

// TestShellExecute 验证用户在Shell中执行各种命令的场景。
// 用户故事：用户想要通过命令行查看文件内容、列出目录、查看文件状态等操作。
// 实际测试在 package vos_test 的 shell_external_test.go 中（需 builtins）。
func TestShellExecute(t *testing.T) {
	t.Skip("requires builtins; see shell_external_test.go")
}

// TestShellExecuteErrors 验证用户在使用命令时出现各种错误的场景。
// 用户故事：用户在使用命令时可能会忘记输入参数、访问不存在的文件，系统应该给出清晰的错误提示。
func TestShellExecuteErrors(t *testing.T) {
	t.Skip("requires builtins; see shell_external_test.go")
}

// TestShellCd 验证用户切换工作目录的场景。
// 用户故事：用户想要在不同的目录之间切换，方便访问不同位置的文件，也可以随时返回根目录。
func TestShellCd(t *testing.T) {
	ctx := context.Background()
	v := New()
	mem := newMockMemFS(PermRW)
	v.Mount("/mem", mem)

	s := NewShell(v, "root")

	t.Run("用户想要切换到已挂载的目录", func(t *testing.T) {
		result := s.Execute(ctx, "cd /mem")
		if result.Code != 0 {
			t.Errorf("code = %d, want 0", result.Code)
		}
		if s.Cwd() != "/mem" {
			t.Errorf("cwd = %q, want /mem", s.Cwd())
		}
	})

	t.Run("用户想要返回根目录", func(t *testing.T) {
		s.setCwd("/mem")
		result := s.Execute(ctx, "cd")
		if result.Code != 0 {
			t.Errorf("code = %d, want 0", result.Code)
		}
		if s.Cwd() != "/" {
			t.Errorf("cwd = %q, want /", s.Cwd())
		}
	})
}

// TestShellWrite 验证用户创建和写入文件的场景。
// 用户故事：用户想要创建新文件并写入内容，或者更新已有文件的内容。
func TestShellWrite(t *testing.T) {
	t.Skip("requires builtins; see shell_external_test.go")
}

// TestShellPipe 验证用户使用管道操作的场景。
// 用户故事：用户想要将一个命令的输出传递给另一个命令，实现更复杂的操作。
func TestShellPipe(t *testing.T) {
	t.Skip("requires builtins; see shell_external_test.go")
}

// TestShellAbsPath 验证用户使用不同格式的路径访问文件的场景。
// 用户故事：用户可能使用绝对路径、相对路径或特殊符号（如.或..）来访问文件，系统应该正确解析。
func TestShellAbsPath(t *testing.T) {
	v := New()
	s := NewShell(v, "root")

	tests := []struct {
		name      string
		userStory string
		input     string
		expected  string
	}{
		{
			name:      "使用绝对路径访问文件",
			userStory: "用户使用从根目录开始的完整路径",
			input:     "/foo/bar",
			expected:  "/foo/bar",
		},
		{
			name:      "使用相对路径访问文件",
			userStory: "用户使用相对于当前目录的路径",
			input:     "foo/bar",
			expected:  "/foo/bar",
		},
		{
			name:      "使用./表示当前目录",
			userStory: "用户使用./前缀表示当前目录下的文件",
			input:     "./foo",
			expected:  "/foo",
		},
		{
			name:      "使用.表示当前目录",
			userStory: "用户使用.表示当前目录本身",
			input:     ".",
			expected:  "/",
		},
		{
			name:      "路径中包含多余的斜杠",
			userStory: "用户输入的路径可能有连续的斜杠",
			input:     "//foo",
			expected:  "/foo",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := s.absPath(tt.input)
			if result != tt.expected {
				t.Errorf("%s: absPath(%q) = %q, want %q", tt.userStory, tt.input, result, tt.expected)
			}
		})
	}

	t.Run("用户在子目录中使用相对路径", func(t *testing.T) {
		userStory := "用户当前在/mem目录下，使用相对路径访问文件"
		s.setCwd("/mem")
		if s.absPath("file") != "/mem/file" {
			t.Errorf("%s: absPath(file) = %q, want /mem/file", userStory, s.absPath("file"))
		}
		if s.absPath("../file") != "/file" {
			t.Errorf("%s: absPath(../file) = %q, want /file", userStory, s.absPath("../file"))
		}
	})
}

// TestShellStreamingNoBuffer 验证流式管道不会提前缓冲所有数据。
// 用户故事：用户希望管道中的数据能够真正流式传递，而不是在每个阶段都完全缓冲。
func TestShellStreamingNoBuffer(t *testing.T) {
	t.Skip("requires builtins; see shell_external_test.go")
}
