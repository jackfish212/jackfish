package vos

import (
	"context"
	"io"
	"strings"
	"sync"
)

// ---------------------------------------------------------------------------
// Shared mock providers for tests
// ---------------------------------------------------------------------------

// mockProvider is a simple test implementation of Provider.
// It treats every path as a directory for testing mount point validation.
type mockProvider struct {
	name string
}

func (m *mockProvider) Stat(ctx context.Context, path string) (*Entry, error) {
	// Treat all paths as directories for testing
	return &Entry{Name: m.name, Path: path, IsDir: true, Perm: PermRX}, nil
}

func (m *mockProvider) List(ctx context.Context, path string, opts ListOpts) ([]Entry, error) {
	return []Entry{{Name: "file1", Path: path + "/file1"}}, nil
}

// mockSearchableProvider is a test provider that supports search.
type mockSearchableProvider struct {
	mockProvider
	searchResults []SearchResult
}

func (m *mockSearchableProvider) Search(ctx context.Context, query string, opts SearchOpts) ([]SearchResult, error) {
	return m.searchResults, nil
}

// mockExecutableProvider is a test provider that supports execution.
type mockExecutableProvider struct {
	mockProvider
	execResult string
}

func (m *mockExecutableProvider) Stat(ctx context.Context, path string) (*Entry, error) {
	return &Entry{Name: m.name, Path: path, Perm: PermRX}, nil
}

func (m *mockExecutableProvider) Exec(ctx context.Context, path string, args []string, stdin io.Reader) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader(m.execResult)), nil
}

// mockReadableProvider is a test provider that supports reading.
type mockReadableProvider struct {
	mockProvider
	content string
}

func (m *mockReadableProvider) Stat(ctx context.Context, path string) (*Entry, error) {
	return &Entry{Name: m.name, Path: path, Perm: PermRO}, nil
}

func (m *mockReadableProvider) Open(ctx context.Context, path string) (File, error) {
	return NewFile(path, &Entry{Name: m.name, Path: path, Perm: PermRO}, io.NopCloser(strings.NewReader(m.content))), nil
}

// mockWritableProvider is a test provider that supports writing.
type mockWritableProvider struct {
	mockProvider
	written []string
}

func (m *mockWritableProvider) Stat(ctx context.Context, path string) (*Entry, error) {
	return &Entry{Name: m.name, Path: path, Perm: PermRW}, nil
}

func (m *mockWritableProvider) Write(ctx context.Context, path string, r io.Reader) error {
	data, _ := io.ReadAll(r)
	m.written = append(m.written, path+":"+string(data))
	return nil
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

// ---------------------------------------------------------------------------
// mockMemFS — simple in-memory filesystem for shell tests
// ---------------------------------------------------------------------------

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
