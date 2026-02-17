package vos

import (
	"context"
	"testing"
)

// TestShellEcho 验证 echo 命令和环境变量展开功能。
// 用户故事：用户想要输出文本或使用环境变量。
func TestShellEcho(t *testing.T) {
	ctx := context.Background()
	v := New()
	s := NewShell(v, "root")

	t.Run("用户想要输出简单文本", func(t *testing.T) {
		result := s.Execute(ctx, "echo hello world")
		if result.Output != "hello world\n" {
			t.Errorf("output = %q, want %q", result.Output, "hello world\n")
		}
	})

	t.Run("用户想要使用 $VAR 环境变量", func(t *testing.T) {
		s.Env.Set("NAME", "Alice")
		result := s.Execute(ctx, "echo hello $NAME")
		if result.Output != "hello Alice\n" {
			t.Errorf("output = %q, want %q", result.Output, "hello Alice\n")
		}
	})

	t.Run("用户想要使用 ${VAR} 环境变量", func(t *testing.T) {
		s.Env.Set("GREETING", "Hi")
		result := s.Execute(ctx, "echo ${GREETING} there")
		if result.Output != "Hi there\n" {
			t.Errorf("output = %q, want %q", result.Output, "Hi there\n")
		}
	})

	t.Run("用户想要输出空文本", func(t *testing.T) {
		result := s.Execute(ctx, "echo")
		if result.Output != "\n" {
			t.Errorf("output = %q, want %q", result.Output, "\n")
		}
	})

	t.Run("不存在的环境变量应展开为空", func(t *testing.T) {
		result := s.Execute(ctx, "echo hello $UNKNOWN_VAR")
		if result.Output != "hello\n" {
			t.Errorf("output = %q, want %q", result.Output, "hello\n")
		}
	})

	t.Run("转义的 $ 应保持原样", func(t *testing.T) {
		result := s.Execute(ctx, "echo $")
		if result.Output != "$\n" {
			t.Errorf("output = %q, want %q", result.Output, "$\n")
		}
	})

	t.Run("默认环境变量 USER 和 HOME 应该可用", func(t *testing.T) {
		result := s.Execute(ctx, "echo user=$USER home=$HOME")
		if result.Output != "user=root home=/root\n" {
			t.Errorf("output = %q, want %q", result.Output, "user=root home=/root\n")
		}
	})
}

// TestShellTildeExpand 验证 ~ 展开功能。
// 用户故事：用户想要使用 ~ 快速访问主目录。
func TestShellTildeExpand(t *testing.T) {
	ctx := context.Background()
	v := New()
	s := NewShell(v, "root")

	t.Run("~ 应该展开为 HOME", func(t *testing.T) {
		result := s.Execute(ctx, "echo ~")
		if result.Output != "/root\n" {
			t.Errorf("output = %q, want %q", result.Output, "/root\n")
		}
	})

	t.Run("~/path 应该展开为 HOME/path", func(t *testing.T) {
		result := s.Execute(ctx, "echo ~/foo/bar")
		if result.Output != "/root/foo/bar\n" {
			t.Errorf("output = %q, want %q", result.Output, "/root/foo/bar\n")
		}
	})

	t.Run("~ 在其他路径中不应展开", func(t *testing.T) {
		result := s.Execute(ctx, "echo /home/~")
		if result.Output != "/home/~\n" {
			t.Errorf("output = %q, want %q", result.Output, "/home/~\n")
		}
	})

	t.Run("cd ~ 应该切换到 HOME 目录", func(t *testing.T) {
		s.Execute(ctx, "cd /tmp")
		s.Execute(ctx, "cd ~")
		if s.Cwd() != "/root" {
			t.Errorf("cwd = %q, want %q", s.Cwd(), "/root")
		}
	})

	t.Run("cd ~/path 应该切换到 HOME/path", func(t *testing.T) {
		s.Execute(ctx, "cd ~")
		s.Execute(ctx, "cd ~/foo")
		if s.Cwd() != "/root/foo" {
			t.Errorf("cwd = %q, want %q", s.Cwd(), "/root/foo")
		}
	})
}
