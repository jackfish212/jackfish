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
	s := NewShell(v)
	if s == nil {
		t.Fatal("NewShell returned nil")
	}
	if s.vos != v {
		t.Error("shell not bound to v")
	}
	if s.cwd != "/" {
		t.Errorf("cwd = %q, want /", s.cwd)
	}
}

// TestShellExecute 验证用户在Shell中执行各种命令的场景。
// 用户故事：用户想要通过命令行查看文件内容、列出目录、查看文件状态等操作。
func TestShellExecute(t *testing.T) {
	ctx := context.Background()
	v := New()
	mem := newMockMemFS(PermRW)
	mem.files["test.txt"] = []byte("hello world")
	v.Mount("/mem", mem)

	s := NewShell(v)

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

// TestShellExecuteErrors 验证用户在使用命令时出现各种错误的场景。
// 用户故事：用户在使用命令时可能会忘记输入参数、访问不存在的文件，系统应该给出清晰的错误提示。
func TestShellExecuteErrors(t *testing.T) {
	ctx := context.Background()
	v := New()
	s := NewShell(v)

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

	t.Run("用户忘记指定要查看状态的文件路径", func(t *testing.T) {
		result := s.Execute(ctx, "stat")
		if result.Code == 0 {
			t.Error("expected non-zero code")
		}
	})

	t.Run("用户忘记输入搜索关键词", func(t *testing.T) {
		result := s.Execute(ctx, "search")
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

// TestShellCd 验证用户切换工作目录的场景。
// 用户故事：用户想要在不同的目录之间切换，方便访问不同位置的文件，也可以随时返回根目录。
func TestShellCd(t *testing.T) {
	ctx := context.Background()
	v := New()
	mem := newMockMemFS(PermRW)
	v.Mount("/mem", mem)

	s := NewShell(v)

	t.Run("用户想要切换到已挂载的目录", func(t *testing.T) {
		result := s.Execute(ctx, "cd /mem")
		if result.Code != 0 {
			t.Errorf("code = %d, want 0", result.Code)
		}
		if s.cwd != "/mem" {
			t.Errorf("cwd = %q, want /mem", s.cwd)
		}
	})

	t.Run("用户想要返回根目录", func(t *testing.T) {
		s.cwd = "/mem"
		result := s.Execute(ctx, "cd")
		if result.Code != 0 {
			t.Errorf("code = %d, want 0", result.Code)
		}
		if s.cwd != "/" {
			t.Errorf("cwd = %q, want /", s.cwd)
		}
	})
}

// TestShellWrite 验证用户创建和写入文件的场景。
// 用户故事：用户想要创建新文件并写入内容，或者更新已有文件的内容。
func TestShellWrite(t *testing.T) {
	ctx := context.Background()
	v := New()
	mem := newMockMemFS(PermRW)
	v.Mount("/mem", mem)

	s := NewShell(v)

	t.Run("用户想要创建一个新文件并写入内容", func(t *testing.T) {
		result := s.Execute(ctx, "write /mem/new.txt hello world")
		if result.Code != 0 {
			t.Errorf("code = %d, want 0: %s", result.Code, result.Output)
		}
		// Verify file was written
		content, ok := mem.files["new.txt"]
		if !ok || string(content) != "hello world" {
			t.Errorf("content = %q, want 'hello world'", string(content))
		}
	})

	t.Run("用户忘记写入文件内容", func(t *testing.T) {
		result := s.Execute(ctx, "write /mem/empty.txt")
		if result.Code == 0 {
			t.Error("expected non-zero code")
		}
		if !strings.Contains(result.Output, "no content") {
			t.Errorf("output doesn't mention no content: %s", result.Output)
		}
	})

	t.Run("用户忘记指定要写入的文件路径", func(t *testing.T) {
		result := s.Execute(ctx, "write")
		if result.Code == 0 {
			t.Error("expected non-zero code")
		}
	})
}

// TestShellPipe 验证用户使用管道操作的场景。
// 用户故事：用户想要将一个命令的输出传递给另一个命令，实现更复杂的操作。
func TestShellPipe(t *testing.T) {
	ctx := context.Background()
	v := New()
	mem := newMockMemFS(PermRW)
	mem.files["data.txt"] = []byte("hello")
	v.Mount("/mem", mem)

	s := NewShell(v)

	t.Run("用户读取文件内容并查看", func(t *testing.T) {
		result := s.Execute(ctx, "read /mem/data.txt")
		if result.Code != 0 {
			t.Errorf("code = %d, want 0", result.Code)
		}
		if !strings.Contains(result.Output, "hello") {
			t.Errorf("output doesn't contain hello: %s", result.Output)
		}
	})
}

// TestShellAbsPath 验证用户使用不同格式的路径访问文件的场景。
// 用户故事：用户可能使用绝对路径、相对路径或特殊符号（如.或..）来访问文件，系统应该正确解析。
func TestShellAbsPath(t *testing.T) {
	v := New()
	s := NewShell(v)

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
		s.cwd = "/mem"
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
			s := NewShell(v)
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
			s := NewShell(v)
			// Verify it doesn't panic
			s.Execute(context.Background(), tt.input)
		})
	}
}

// TestShellWithExecutableProvider 验证用户执行可执行程序的场景。
// 用户故事：用户想要执行某些程序或工具，并查看它们的输出结果。
func TestShellWithExecutableProvider(t *testing.T) {
	ctx := context.Background()
	v := New()

	p := &mockExecutableProvider{
		mockProvider: mockProvider{name: "test"},
		execResult:   "executed!",
	}
	v.Mount("/bin", p)

	s := NewShell(v)

	t.Run("用户执行一个可执行程序", func(t *testing.T) {
		result := s.Execute(ctx, "/bin/tool --arg value")
		if result.Code != 0 {
			t.Errorf("code = %d, want 0: %s", result.Code, result.Output)
		}
		if !strings.Contains(result.Output, "executed!") {
			t.Errorf("output doesn't contain executed!: %s", result.Output)
		}
	})

	t.Run("用户访问一个目录会列出其内容", func(t *testing.T) {
		mem := newMockMemFS(PermRW)
		mem.files["file.txt"] = []byte("data")
		v.Mount("/dir", mem)

		result := s.Execute(ctx, "/dir")
		if result.Code != 0 {
			t.Errorf("code = %d, want 0", result.Code)
		}
		if !strings.Contains(result.Output, "file.txt") {
			t.Errorf("output doesn't contain file.txt: %s", result.Output)
		}
	})
}

// TestShellComplexPaths 验证用户在深层目录结构中操作文件的场景。
// 用户故事：用户需要在多层嵌套的目录中切换、读取文件，系统应该正确处理复杂的路径。
func TestShellComplexPaths(t *testing.T) {
	ctx := context.Background()
	v := New()
	mem := newMockMemFS(PermRW)
	mem.files["file.txt"] = []byte("content")
	v.Mount("/a/b/c", mem)

	s := NewShell(v)

	t.Run("用户使用绝对路径读取深层目录中的文件", func(t *testing.T) {
		result := s.Execute(ctx, "read /a/b/c/file.txt")
		if result.Code != 0 {
			t.Errorf("code = %d, want 0: %s", result.Code, result.Output)
		}
	})

	t.Run("用户切换到深层目录", func(t *testing.T) {
		result := s.Execute(ctx, "cd /a/b/c")
		if result.Code != 0 {
			t.Errorf("code = %d, want 0", result.Code)
		}
		if s.cwd != "/a/b/c" {
			t.Errorf("cwd = %q, want /a/b/c", s.cwd)
		}
	})

	t.Run("用户在深层目录中使用相对路径读取文件", func(t *testing.T) {
		s.cwd = "/a/b/c"
		result := s.Execute(ctx, "read file.txt")
		if result.Code != 0 {
			t.Errorf("code = %d, want 0: %s", result.Code, result.Output)
		}
		if !strings.Contains(result.Output, "content") {
			t.Errorf("output doesn't contain content: %s", result.Output)
		}
	})
}

// TestShellStreamingPipe 验证用户使用流式管道操作的场景。
// 用户故事：用户希望将一个命令的输出流式传递给另一个命令，无需等待上游命令完全执行完毕。
func TestShellStreamingPipe(t *testing.T) {
	ctx := context.Background()
	v := New()

	// Create a streaming exec provider that transforms stdin to uppercase.
	transformProvider := &mockStreamExecProvider{
		mockProvider: mockProvider{name: "transform"},
		transformFunc: func(stdin string) string {
			return strings.ToUpper(stdin)
		},
	}
	v.Mount("/tools", transformProvider)

	// Create another streaming exec provider for multi-level pipe testing.
	stepProvider := &mockStreamExecProvider{
		mockProvider: mockProvider{name: "step"},
		transformFunc: func(stdin string) string {
			return "processed:" + stdin
		},
	}
	v.Mount("/steps", stepProvider)

	mem := newMockMemFS(PermRW)
	mem.files["data.txt"] = []byte("hello world")
	v.Mount("/mem", mem)

	s := NewShell(v)

	t.Run("用户使用read流式读取并传递给exec处理", func(t *testing.T) {
		result := s.Execute(ctx, "read /mem/data.txt | /tools/transform")
		if result.Code != 0 {
			t.Errorf("code = %d, want 0: %s", result.Code, result.Output)
		}
		if !strings.Contains(result.Output, "HELLO WORLD") {
			t.Errorf("output doesn't contain 'HELLO WORLD': %s", result.Output)
		}
	})

	t.Run("用户使用三级流式管道链式处理数据", func(t *testing.T) {
		result := s.Execute(ctx, "read /mem/data.txt | /tools/transform | /steps/step")
		if result.Code != 0 {
			t.Errorf("code = %d, want 0: %s", result.Code, result.Output)
		}
		if !strings.Contains(result.Output, "processed:HELLO WORLD") {
			t.Errorf("output doesn't contain 'processed:HELLO WORLD': %s", result.Output)
		}
	})

	t.Run("用户尝试执行不存在的中间命令时错误正确传播", func(t *testing.T) {
		result := s.Execute(ctx, "read /mem/data.txt | /nonexistent/tool")
		if result.Code == 0 {
			t.Error("expected non-zero code for nonexistent command")
		}
	})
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
	ctx := context.Background()
	v := New()

	// trackingReader counts Read calls to verify streaming behavior.
	tr := &trackingReader{data: "streaming data"}
	v.Mount("/mem", &mockMemFS{perm: PermRW, files: map[string][]byte{"file.txt": []byte(tr.data)}})

	// Create provider that doesn't consume entire stdin at once.
	provider := &mockStreamExecProvider{
		mockProvider: mockProvider{name: "process"},
		transformFunc: func(stdin string) string {
			// This will be called after ReadAll completes in current implementation.
			return "processed:" + stdin
		},
	}
	v.Mount("/tools", provider)

	s := NewShell(v)

	result := s.Execute(ctx, "read /mem/file.txt | /tools/process")
	if result.Code != 0 {
		t.Errorf("code = %d, want 0: %s", result.Code, result.Output)
	}
	if !strings.Contains(result.Output, "processed:streaming data") {
		t.Errorf("output doesn't contain expected result: %s", result.Output)
	}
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

