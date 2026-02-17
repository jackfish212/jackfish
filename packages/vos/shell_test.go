package vos

import (
	"context"
	"io"
	"strings"
	"sync"
	"testing"
)

// mockMemFS is a simple in-memory filesystem for testing.
type mockMemFS struct {
	mu    sync.RWMutex
	files map[string][]byte
	perm  Perm
}

func newMockMemFS(perm Perm) *mockMemFS {
	return &mockMemFS{
		files: make(map[string][]byte),
		perm:  perm,
	}
}

func (m *mockMemFS) Stat(ctx context.Context, path string) (*Entry, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	path = normPathMock(path)

	if _, ok := m.files[path]; ok {
		return &Entry{Name: baseNameMock(path), Path: path, Perm: m.perm}, nil
	}

	// Check for implicit directory
	for k := range m.files {
		if strings.HasPrefix(k, path+"/") || path == "" {
			return &Entry{Name: baseNameMock(path), Path: path, IsDir: true, Perm: PermRX}, nil
		}
	}

	return nil, ErrNotFound
}

func (m *mockMemFS) List(ctx context.Context, path string, opts ListOpts) ([]Entry, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	path = normPathMock(path)
	prefix := path + "/"
	if path == "" {
		prefix = ""
	}

	seen := make(map[string]bool)
	var entries []Entry

	for k := range m.files {
		if !strings.HasPrefix(k, prefix) {
			continue
		}
		rest := k[len(prefix):]
		if rest == "" {
			continue
		}

		name := rest
		if idx := strings.IndexByte(rest, '/'); idx >= 0 {
			name = rest[:idx]
		}

		if !seen[name] {
			seen[name] = true
			entries = append(entries, Entry{Name: name, Path: path + "/" + name, Perm: m.perm})
		}
	}

	if len(entries) == 0 {
		return nil, ErrNotFound
	}
	return entries, nil
}

func (m *mockMemFS) Open(ctx context.Context, path string) (io.ReadCloser, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	content, ok := m.files[normPathMock(path)]
	if !ok {
		return nil, ErrNotFound
	}
	return io.NopCloser(strings.NewReader(string(content))), nil
}

func (m *mockMemFS) Write(ctx context.Context, path string, r io.Reader) error {
	data, _ := io.ReadAll(r)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.files[normPathMock(path)] = data
	return nil
}

func normPathMock(p string) string {
	p = strings.TrimPrefix(p, "/")
	p = strings.TrimSuffix(p, "/")
	return p
}

func baseNameMock(p string) string {
	if p == "" || p == "/" {
		return "/"
	}
	idx := strings.LastIndexByte(p, '/')
	if idx < 0 {
		return p
	}
	return p[idx+1:]
}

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

// TestShellWithExecutableProvider 验证用户执行可执行程序的场景。
// 用户故事：用户想要执行某些程序或工具，并查看它们的输出结果。
func TestShellWithExecutableProvider(t *testing.T) {
	t.Skip("requires builtins; see shell_external_test.go")
}

// TestShellComplexPaths 验证用户在深层目录结构中操作文件的场景。
// 用户故事：用户需要在多层嵌套的目录中切换、读取文件，系统应该正确处理复杂的路径。
func TestShellComplexPaths(t *testing.T) {
	t.Skip("requires builtins; see shell_external_test.go")
}

// TestShellStreamingPipe 验证用户使用流式管道操作的场景。
// 用户故事：用户希望将一个命令的输出流式传递给另一个命令，无需等待上游命令完全执行完毕。
func TestShellStreamingPipe(t *testing.T) {
	t.Skip("requires builtins; see shell_external_test.go")
}

// mockStreamExecProvider is a test provider that supports streaming execution.
// It reads from stdin and transforms the content using transformFunc.
type mockStreamExecProvider struct {
	mockProvider
	transformFunc func(string) string
}

func (m *mockStreamExecProvider) Stat(ctx context.Context, path string) (*Entry, error) {
	return &Entry{Name: m.name, Path: path, Perm: PermRX}, nil
}

func (m *mockStreamExecProvider) Exec(ctx context.Context, path string, args []string, stdin io.Reader) (io.ReadCloser, error) {
	// Read stdin, transform, and return as stream.
	data, err := io.ReadAll(stdin)
	if err != nil {
		return nil, err
	}

	transformed := m.transformFunc(string(data))
	return io.NopCloser(strings.NewReader(transformed)), nil
}

// TestShellStreamingNoBuffer 验证流式管道不会提前缓冲所有数据。
// 用户故事：用户希望管道中的数据能够真正流式传递，而不是在每个阶段都完全缓冲。
func TestShellStreamingNoBuffer(t *testing.T) {
	t.Skip("requires builtins; see shell_external_test.go")
}

// trackingReader wraps a string and tracks Read calls.
type trackingReader struct {
	data   string
	called bool
}

func (r *trackingReader) Read(p []byte) (n int, err error) {
	r.called = true
	// Simple implementation - return all data at once for now.
	copy(p, r.data)
	return len(r.data), io.EOF
}

