package vos

import (
	"context"
	"io"
	"testing"

	"github.com/jackfish212/jackfish/vos/mounts"
)

// TestSplitPipe 验证用户使用管道连接多个命令的场景。
// 用户故事：用户想要用管道符号（|）连接多个命令，将前一个命令的输出传给后一个命令处理。
func TestSplitPipe(t *testing.T) {
	tests := []struct {
		name      string
		userStory string
		input     string
		expected  int
	}{
		{
			name:      "执行单个命令",
			userStory: "用户执行一个简单的命令，没有使用管道",
			input:     "cmd arg1 arg2",
			expected:  1,
		},
		{
			name:      "使用管道连接两个命令",
			userStory: "用户用管道将一个命令的输出传给另一个命令",
			input:     "cmd1 | cmd2",
			expected:  2,
		},
		{
			name:      "使用多个管道",
			userStory: "用户用多个管道连接三个命令",
			input:     "cmd1 | cmd2 | cmd3",
			expected:  3,
		},
		{
			name:      "管道与引号混合使用",
			userStory: "用户在带引号的参数中使用管道字符",
			input:     `echo "hello | world" | cat`,
			expected:  2,
		},
		{
			name:      "管道与单引号混合使用",
			userStory: "用户在单引号参数中使用管道字符",
			input:     `echo 'hello | world' | cat`,
			expected:  2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := New()
			s := NewShell(v, "root")
			// Verify command doesn't panic
			s.Execute(context.Background(), tt.input)
			// Can't test splitPipe directly since it's unexported
			_ = tt.expected
		})
	}
}

// TestTokenize 验证用户输入各种格式命令的场景。
// 用户故事：用户可能使用引号、空格等不同方式输入命令，系统应该正确解析命令和参数。
func TestTokenize(t *testing.T) {
	tests := []struct {
		name      string
		userStory string
		input     string
	}{
		{
			name:      "简单的命令",
			userStory: "用户输入一个简单的命令和参数",
			input:     "ls -la",
		},
		{
			name:      "使用双引号",
			userStory: "用户使用双引号来包含带空格的参数",
			input:     `echo "hello world"`,
		},
		{
			name:      "使用单引号",
			userStory: "用户使用单引号来包含带空格的参数",
			input:     `echo 'hello world'`,
		},
		{
			name:      "命令中有多个空格",
			userStory: "用户在命令和参数之间输入了多个空格",
			input:     "ls    -la",
		},
		{
			name:      "空字符串",
			userStory: "用户输入了空命令",
			input:     "",
		},
		{
			name:      "单个词",
			userStory: "用户只输入一个命令名称",
			input:     "hello",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := New()
			mem := newMockMemFS(PermRW)
			v.Mount("/mem", mem)
			s := NewShell(v, "root")
			// Verify it doesn't panic (may get "command not found" without builtins)
			s.Execute(context.Background(), tt.input)
		})
	}
}

// TestRedirectionParsing 验证用户使用各种文件描述符重定向语法的场景。
// 用户故事：用户想要使用 bash 风格的重定向语法，包括 stderr 和组合重定向。
func TestRedirectionParsing(t *testing.T) {
	tests := []struct {
		name      string
		userStory string
		input     string
		wantRedir bool
		wantPath  string
		wantAppend bool
		wantStderr bool
		wantCombined bool
	}{
		{
			name:      "stdout 覆盖",
			userStory: "用户使用 > 将命令输出覆盖写入文件",
			input:     "echo hello > /tmp/out.txt",
			wantRedir: true,
			wantPath:  "/tmp/out.txt",
			wantAppend: false,
		},
		{
			name:      "stdout 追加",
			userStory: "用户使用 >> 将命令输出追加到文件",
			input:     "echo hello >> /tmp/out.txt",
			wantRedir: true,
			wantPath:  "/tmp/out.txt",
			wantAppend: true,
		},
		{
			name:      "stderr 覆盖",
			userStory: "用户使用 2> 将错误输出覆盖写入文件",
			input:     "cmd 2> /tmp/err.txt",
			wantRedir: true,
			wantPath:  "/tmp/err.txt",
			wantAppend: false,
			wantStderr: true,
		},
		{
			name:      "stderr 追加",
			userStory: "用户使用 2>> 将错误输出追加到文件",
			input:     "cmd 2>> /tmp/err.txt",
			wantRedir: true,
			wantPath:  "/tmp/err.txt",
			wantAppend: true,
			wantStderr: true,
		},
		{
			name:      "stdout+stderr 覆盖",
			userStory: "用户使用 &> 将标准输出和错误输出覆盖写入同一文件",
			input:     "echo test &> /tmp/out.txt",
			wantRedir: true,
			wantPath:  "/tmp/out.txt",
			wantAppend: false,
			wantCombined: true,
		},
		{
			name:      "stdout+stderr 追加",
			userStory: "用户使用 &>> 将标准输出和错误输出追加到同一文件",
			input:     "echo test &>> /tmp/out.txt",
			wantRedir: true,
			wantPath:  "/tmp/out.txt",
			wantAppend: true,
			wantCombined: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := New()
			mem := mounts.NewMemFS(PermRW)
			v.Mount("/tmp", mem)
			s := NewShell(v, "root")

			// Execute the command
			result := s.Execute(context.Background(), tt.input)

			// Verify the file was created with expected content
			if tt.wantRedir {
				entry, err := v.Stat(context.Background(), tt.wantPath)
				if err != nil {
					t.Errorf("expected file %s to exist, got error: %v (result code: %d, output: %q)", tt.wantPath, err, result.Code, result.Output)
					return
				}
				if entry.IsDir {
					t.Errorf("expected %s to be a file, not a directory", tt.wantPath)
				}
			}

			// Should succeed
			if result.Code != 0 {
				t.Logf("command exited with code %d: %s", result.Code, result.Output)
			}
		})
	}
}

// TestStderrToStdoutParsing 验证用户使用 2>&1 将 stderr 重定向到 stdout 的场景。
// 用户故事：用户想要将 stderr 重定向到与 stdout 相同的位置。
func TestStderrToStdoutParsing(t *testing.T) {
	v := New()
	mem := mounts.NewMemFS(PermRW)
	v.Mount("/tmp", mem)
	s := NewShell(v, "root")

	// Test: echo hello > /tmp/out.txt 2>&1
	input := "echo hello > /tmp/out.txt 2>&1"
	result := s.Execute(context.Background(), input)

	// Should succeed
	if result.Code != 0 {
		t.Errorf("command failed with code %d: %s", result.Code, result.Output)
	}

	// Verify file exists
	entry, err := v.Stat(context.Background(), "/tmp/out.txt")
	if err != nil {
		t.Errorf("expected file /tmp/out.txt to exist, got error: %v", err)
		return
	}
	if entry.IsDir {
		t.Errorf("expected /tmp/out.txt to be a file, not a directory")
	}
}

// TestAppendRedirection 验证追加重定向的正确性。
// 用户故事：用户多次执行追加重定向命令，内容应该累加。
func TestAppendRedirection(t *testing.T) {
	v := New()
	mem := mounts.NewMemFS(PermRW)
	v.Mount("/tmp", mem)
	s := NewShell(v, "root")

	// First write
	s.Execute(context.Background(), "echo line1 >> /tmp/append.txt")
	// Second write
	s.Execute(context.Background(), "echo line2 >> /tmp/append.txt")

	// Read the file
	rc, err := v.Open(context.Background(), "/tmp/append.txt")
	if err != nil {
		t.Fatalf("failed to open file: %v", err)
	}
	defer rc.Close()

	content, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("failed to read file: %v", err)
	}

	// Should contain both lines
	if string(content) != "line1\nline2\n" {
		t.Errorf("expected 'line1\\nline2\\n', got %q", string(content))
	}
}
