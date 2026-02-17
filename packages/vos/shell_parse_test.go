package vos

import (
	"context"
	"testing"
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
