package vos

import (
	"context"
	"strings"
	"testing"
)

// mockProvider is a simple test implementation of Provider.
type mockProvider struct {
	name string
}

func (m *mockProvider) Stat(ctx context.Context, path string) (*Entry, error) {
	return &Entry{Name: m.name, Path: path, IsDir: path == "", Perm: PermRX}, nil
}

func (m *mockProvider) List(ctx context.Context, path string, opts ListOpts) ([]Entry, error) {
	return []Entry{{Name: "file1", Path: path + "/file1"}}, nil
}

// TestNewMountTable 验证用户创建挂载表的场景。
// 用户故事：用户需要在程序中管理多个文件系统挂载点，首先需要创建一个空的挂载表来组织这些挂载点。
func TestNewMountTable(t *testing.T) {
	// 用户创建一个新的挂载表
	mt := NewMountTable()
	if mt == nil {
		t.Fatal("NewMountTable returned nil")
	}
}

// TestMountTableMount 验证用户挂载文件系统的场景。
// 用户故事：用户想要将一个文件系统挂载到指定路径，同时系统需要防止在同一位置重复挂载。
func TestMountTableMount(t *testing.T) {
	mt := NewMountTable()
	p1 := &mockProvider{name: "p1"}

	// 用户首次挂载一个文件系统到 /fs 路径
	err := mt.Mount("/fs", p1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// 用户尝试在同一位置再次挂载另一个文件系统，应该被拒绝
	err = mt.Mount("/fs", &mockProvider{name: "p2"})
	if err == nil || !strings.Contains(err.Error(), ErrAlreadyMounted.Error()) {
		t.Errorf("got error %v, want %v", err, ErrAlreadyMounted)
	}
}

// TestMountTableUnmount 验证用户卸载文件系统的场景。
// 用户故事：用户想要移除不再需要的文件系统挂载，同时系统需要防止卸载不存在的挂载点。
func TestMountTableUnmount(t *testing.T) {
	mt := NewMountTable()
	p := &mockProvider{name: "test"}

	// 用户先挂载一个文件系统，然后卸载它
	mt.Mount("/fs", p)
	err := mt.Unmount("/fs")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// 用户尝试卸载一个已经不存在的挂载点，应该收到错误
	err = mt.Unmount("/fs")
	if err == nil || !strings.Contains(err.Error(), ErrNotFound.Error()) {
		t.Errorf("got error %v, want %v", err, ErrNotFound)
	}
}

// TestMountTableResolve 验证用户解析文件路径的场景。
// 用户故事：用户访问一个文件路径时，系统需要找到对应的文件系统提供者，并确定相对于该文件系统的内部路径。
func TestMountTableResolve(t *testing.T) {
	mt := NewMountTable()
	p1 := &mockProvider{name: "local"}
	p2 := &mockProvider{name: "mcp"}

	// 用户挂载了两个文件系统到不同路径
	mt.Mount("/local", p1)
	mt.Mount("/tools/github", p2)

	tests := []struct {
		name        string
		userStory   string // 用户故事
		path        string
		wantProvider string
		wantInner   string
		wantErr     error
	}{
		{
			name:         "精确匹配挂载点",
			userStory:    "用户直接访问挂载点的根路径",
			path:         "/local",
			wantProvider: "local",
			wantInner:    "",
		},
		{
			name:         "访问挂载点下的嵌套路径",
			userStory:    "用户访问挂载点下的子目录和文件",
			path:         "/local/subdir/file.txt",
			wantProvider: "local",
			wantInner:    "subdir/file.txt",
		},
		{
			name:         "访问另一个挂载点的嵌套路径",
			userStory:    "用户访问深层嵌套的挂载点路径",
			path:         "/tools/github/create-issue",
			wantProvider: "mcp",
			wantInner:    "create-issue",
		},
		{
			name:      "找不到匹配的挂载点",
			userStory: "用户访问一个没有挂载任何文件系统的路径",
			path:      "/nonexistent/path",
			wantErr:   ErrNotFound,
		},
		{
			name:         "访问挂载点的根目录",
			userStory:    "用户直接访问嵌套挂载点的根",
			path:         "/tools/github",
			wantProvider: "mcp",
			wantInner:    "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			provider, inner, err := mt.Resolve(tt.path)
			if tt.wantErr != nil {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr.Error()) {
					t.Errorf("%s: got error %v, want %v", tt.userStory, err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("%s: unexpected error: %v", tt.userStory, err)
			}
			mp := provider.(*mockProvider)
			if mp.name != tt.wantProvider {
				t.Errorf("%s: provider = %v, want %v", tt.userStory, mp.name, tt.wantProvider)
			}
			if inner != tt.wantInner {
				t.Errorf("%s: inner = %q, want %q", tt.userStory, inner, tt.wantInner)
			}
		})
	}
}

// TestMountTableLongestPrefixMatch 验证最长前缀匹配的场景。
// 用户故事：用户在多个嵌套路径上挂载了不同的文件系统，访问路径时应该匹配到最具体的挂载点。
func TestMountTableLongestPrefixMatch(t *testing.T) {
	mt := NewMountTable()
	p1 := &mockProvider{name: "short"}
	p2 := &mockProvider{name: "long"}
	p3 := &mockProvider{name: "longest"}

	// 用户在不同层级挂载了三个文件系统
	mt.Mount("/a/b", p1)
	mt.Mount("/a", p2)
	mt.Mount("/a/b/c", p3)

	// 用户访问最深层路径，应该匹配到最长前缀的挂载点
	provider, inner, _ := mt.Resolve("/a/b/c/file.txt")
	mp := provider.(*mockProvider)
	if mp.name != "longest" {
		t.Errorf("provider = %v, want longest", mp.name)
	}
	if inner != "file.txt" {
		t.Errorf("inner = %q, want file.txt", inner)
	}

	// 用户访问中间层路径，应该匹配到对应的挂载点
	provider, inner, _ = mt.Resolve("/a/b/file.txt")
	mp = provider.(*mockProvider)
	if mp.name != "short" {
		t.Errorf("provider = %v, want short", mp.name)
	}

	// 用户访问浅层路径，应该匹配到较短的挂载点
	provider, inner, _ = mt.Resolve("/a/file.txt")
	mp = provider.(*mockProvider)
	if mp.name != "long" {
		t.Errorf("provider = %v, want long", mp.name)
	}
}

// TestMountTableChildMounts 验证用户查看子挂载点的场景。
// 用户故事：用户想要浏览挂载表，查看某个路径下有哪些子挂载点。
func TestMountTableChildMounts(t *testing.T) {
	mt := NewMountTable()

	// 用户挂载了多个文件系统，形成层级结构
	mt.Mount("/local/fs", &mockProvider{})
	mt.Mount("/local/mcp", &mockProvider{})
	mt.Mount("/tools/github", &mockProvider{})
	mt.Mount("/tmp", &mockProvider{})

	tests := []struct {
		name      string
		userStory string // 用户故事
		dirPath   string
		wantNames []string
	}{
		{
			name:      "查看根目录下的挂载点",
			userStory: "用户查看根路径下有哪些顶层挂载点",
			dirPath:   "/",
			wantNames: []string{"local", "tools", "tmp"},
		},
		{
			name:      "查看中间虚拟目录的子挂载点",
			userStory: "用户进入中间目录，查看里面的挂载点",
			dirPath:   "/local",
			wantNames: []string{"fs", "mcp"},
		},
		{
			name:      "查看不存在的路径",
			userStory: "用户查看一个没有任何子挂载点的路径",
			dirPath:   "/nonexistent",
			wantNames: nil,
		},
		{
			name:      "查看实际挂载点本身",
			userStory: "用户查看一个实际的挂载点，它下面没有子挂载点",
			dirPath:   "/tools/github",
			wantNames: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entries := mt.ChildMounts(tt.dirPath)
			if len(entries) != len(tt.wantNames) {
				t.Errorf("%s: got %d entries, want %d", tt.userStory, len(entries), len(tt.wantNames))
			}
			if len(tt.wantNames) > 0 {
				gotNames := make([]string, len(entries))
				for i, e := range entries {
					gotNames[i] = e.Name
				}
				for _, want := range tt.wantNames {
					found := false
					for _, got := range gotNames {
						if got == want {
							found = true
							break
						}
					}
					if !found {
						t.Errorf("%s: expected entry %q not found", tt.userStory, want)
					}
				}
			}
		})
	}
}

// TestMountTableAll 验证用户获取所有挂载点的场景。
// 用户故事：用户想要查看系统中所有的挂载点，并且按照路径长度排序（最长优先）以便正确匹配。
func TestMountTableAll(t *testing.T) {
	mt := NewMountTable()

	// 用户挂载了多个文件系统
	mt.Mount("/a", &mockProvider{})
	mt.Mount("/b/c", &mockProvider{})
	mt.Mount("/b", &mockProvider{})

	// 用户获取所有挂载点列表
	paths := mt.All()
	if len(paths) != 3 {
		t.Errorf("got %d paths, want 3", len(paths))
	}

	// 用户期望挂载点按路径长度降序排列，这样最长路径优先匹配
	if len(paths) >= 2 && len(paths[0]) < len(paths[1]) {
		t.Error("paths not sorted by length descending")
	}
}

// TestCleanPath 验证用户规范化文件路径的场景。
// 用户故事：用户输入的路径格式可能各不相同（带/不带前导斜杠、包含..或.、Windows风格等），系统需要统一处理。
func TestCleanPath(t *testing.T) {
	tests := []struct {
		name      string
		userStory string // 用户故事
		input     string
		expected  string
	}{
		{
			name:      "空路径",
			userStory: "用户输入了一个空字符串，应该被处理为根路径",
			input:     "",
			expected:  "/",
		},
		{
			name:      "当前目录",
			userStory: "用户使用.表示当前目录，应该被处理为根路径",
			input:     ".",
			expected:  "/",
		},
		{
			name:      "不带前导斜杠的简单路径",
			userStory: "用户输入了没有前导斜杠的路径",
			input:     "foo",
			expected:  "/foo",
		},
		{
			name:      "带前导斜杠的简单路径",
			userStory: "用户输入了有前导斜杠的标准路径",
			input:     "/foo",
			expected:  "/foo",
		},
		{
			name:      "带尾部斜杠的路径",
			userStory: "用户输入的路径末尾有斜杠，应该被去除",
			input:     "/foo/",
			expected:  "/foo",
		},
		{
			name:      "不带前导斜杠的嵌套路径",
			userStory: "用户输入了没有前导斜杠的嵌套路径",
			input:     "foo/bar",
			expected:  "/foo/bar",
		},
		{
			name:      "标准嵌套路径",
			userStory: "用户输入了标准的嵌套路径",
			input:     "/foo/bar",
			expected:  "/foo/bar",
		},
		{
			name:      "带尾部斜杠的嵌套路径",
			userStory: "用户输入的嵌套路径末尾有斜杠",
			input:     "/foo/bar/",
			expected:  "/foo/bar",
		},
		{
			name:      "包含连续斜杠",
			userStory: "用户输入的路径中包含连续的斜杠，应该被合并",
			input:     "foo//bar",
			expected:  "/foo/bar",
		},
		{
			name:      "包含父目录引用",
			userStory: "用户使用..表示父目录，应该被正确解析",
			input:     "/foo/../bar",
			expected:  "/bar",
		},
		{
			name:      "包含当前目录引用",
			userStory: "用户使用.表示当前目录，应该被正确处理",
			input:     "foo/./bar",
			expected:  "/foo/bar",
		},
		{
			name:      "Windows风格的反斜杠路径",
			userStory: "Windows用户使用反斜杠作为路径分隔符",
			input:     "\\foo\\bar",
			expected:  "/foo/bar",
		},
		{
			name:      "Windows风格的带盘符路径",
			userStory: "Windows用户输入了带盘符的路径",
			input:     "C:/foo/bar",
			expected:  "/C:/foo/bar",
		},
		{
			name:      "Windows风格的混合路径",
			userStory: "Windows用户混合使用反斜杠和盘符",
			input:     "C:\\foo\\bar",
			expected:  "/C:/foo/bar",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := CleanPath(tt.input)
			if result != tt.expected {
				t.Errorf("%s: CleanPath(%q) = %q, want %q", tt.userStory, tt.input, result, tt.expected)
			}
		})
	}
}

// TestMountTableConcurrentOperations 验证多线程并发操作的场景。
// 用户故事：用户的程序有多个线程同时挂载文件系统，需要确保操作不会发生冲突。
func TestMountTableConcurrentOperations(t *testing.T) {
	mt := NewMountTable()

	// 用户启动多个线程同时挂载文件系统
	done := make(chan bool)
	for i := 0; i < 10; i++ {
		go func(n int) {
			mt.Mount("/mount"+string(rune('a'+n)), &mockProvider{})
			done <- true
		}(i)
	}
	for i := 0; i < 10; i++ {
		<-done
	}

	// 用户验证所有挂载都成功了
	paths := mt.All()
	if len(paths) != 10 {
		t.Errorf("got %d mounts, want 10", len(paths))
	}
}
