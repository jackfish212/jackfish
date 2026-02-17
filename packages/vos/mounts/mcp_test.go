package mounts

import (
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/jackfish212/jackfish/vos/types"
)

// mockMCPClient implements MCPClient for testing.
type mockMCPClient struct {
	tools     []MCPTool
	resources []MCPResource
	prompts   []MCPPrompt
	callError error
	readError error
}

func (m *mockMCPClient) ListTools(ctx context.Context) ([]MCPTool, error) {
	return m.tools, nil
}

func (m *mockMCPClient) CallTool(ctx context.Context, name string, args map[string]any) (*MCPToolResult, error) {
	if m.callError != nil {
		return nil, m.callError
	}
	return &MCPToolResult{
		Content: []MCPContent{{Type: "text", Text: "result: " + name}},
		IsError: false,
	}, nil
}

func (m *mockMCPClient) ListResources(ctx context.Context) ([]MCPResource, error) {
	return m.resources, nil
}

func (m *mockMCPClient) ReadResource(ctx context.Context, uri string) (string, error) {
	if m.readError != nil {
		return "", m.readError
	}
	return "resource content for " + uri, nil
}

func (m *mockMCPClient) ListPrompts(ctx context.Context) ([]MCPPrompt, error) {
	return m.prompts, nil
}

func (m *mockMCPClient) GetPrompt(ctx context.Context, name string, args map[string]any) (string, error) {
	return "prompt result: " + name, nil
}

// TestNewMCPToolProvider 验证用户创建MCP工具提供者的场景。
// 用户故事：用户想要创建一个工具提供者，用于访问和管理MCP服务器提供的各种工具和提示。
func TestNewMCPToolProvider(t *testing.T) {
	// 用户创建一个工具提供者，连接到MCP客户端
	client := &mockMCPClient{}
	p := NewMCPToolProvider(client)
	if p == nil {
		t.Fatal("NewMCPToolProvider returned nil")
	}
	if p.client != client {
		t.Error("client not set correctly")
	}
}

// TestMCPToolProviderStat 验证用户查询工具或提示信息的场景。
// 用户故事：用户想要查看某个工具或提示的详细信息，比如它的名称、类型、描述等。
func TestMCPToolProviderStat(t *testing.T) {
	ctx := context.Background()
	client := &mockMCPClient{
		tools: []MCPTool{
			{Name: "create_issue", Description: "Create an issue"},
		},
		prompts: []MCPPrompt{
			{Name: "summarize", Description: "Summarize text"},
		},
	}
	p := NewMCPToolProvider(client)

	tests := []struct {
		name       string
		userStory  string
		path       string
		wantErr    error
		checkEntry func(*testing.T, *types.Entry)
	}{
		{
			name:      "查看根目录信息",
			userStory: "用户想要查看工具提供者的根目录信息",
			path:      "",
			checkEntry: func(t *testing.T, e *types.Entry) {
				if !e.IsDir {
					t.Error("root should be a dir")
				}
			},
		},
		{
			name:      "查看已存在的工具信息",
			userStory: "用户想要查看某个工具的详细信息",
			path:      "create-issue",
			checkEntry: func(t *testing.T, e *types.Entry) {
				if e.Meta["kind"] != "tool" {
					t.Errorf("kind = %q, want tool", e.Meta["kind"])
				}
			},
		},
		{
			name:      "查看已存在的提示信息",
			userStory: "用户想要查看某个提示的详细信息",
			path:      "summarize",
			checkEntry: func(t *testing.T, e *types.Entry) {
				if e.Meta["kind"] != "prompt" {
					t.Errorf("kind = %q, want prompt", e.Meta["kind"])
				}
			},
		},
		{
			name:      "查看不存在的工具或提示",
			userStory: "用户尝试查看一个不存在的工具或提示，应该收到错误",
			path:      "nonexistent",
			wantErr:   types.ErrNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entry, err := p.Stat(ctx, tt.path)
			if tt.wantErr != nil {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr.Error()) {
					t.Errorf("%s: got error %v, want %v", tt.userStory, err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("%s: unexpected error: %v", tt.userStory, err)
			}
			if tt.checkEntry != nil {
				tt.checkEntry(t, entry)
			}
		})
	}
}

// TestMCPToolProviderList 验证用户列出所有可用工具和提示的场景。
// 用户故事：用户想要查看MCP服务器提供了哪些工具和提示，以便了解可以使用哪些功能。
func TestMCPToolProviderList(t *testing.T) {
	ctx := context.Background()
	client := &mockMCPClient{
		tools: []MCPTool{
			{Name: "create_issue", Description: "Create an issue"},
			{Name: "list_issues", Description: "List issues"},
		},
		prompts: []MCPPrompt{
			{Name: "summarize", Description: "Summarize text"},
		},
	}
	p := NewMCPToolProvider(client)

	// 用户列出所有可用的工具和提示
	entries, err := p.List(ctx, "", types.ListOpts{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(entries) != 3 {
		t.Errorf("got %d entries, want 3", len(entries))
	}

	// 检查工具和提示的数量
	kinds := make(map[string]int)
	for _, e := range entries {
		kinds[e.Meta["kind"]]++
	}
	if kinds["tool"] != 2 {
		t.Errorf("got %d tools, want 2", kinds["tool"])
	}
	if kinds["prompt"] != 1 {
		t.Errorf("got %d prompts, want 1", kinds["prompt"])
	}
}

// TestMCPToolProviderListNonRoot 验证用户尝试列出子目录的场景。
// 用户故事：用户尝试在工具提供者中列出子目录的内容，但工具提供者不支持子目录，应该收到错误。
func TestMCPToolProviderListNonRoot(t *testing.T) {
	ctx := context.Background()
	client := &mockMCPClient{}
	p := NewMCPToolProvider(client)

	// 用户尝试列出不存在的子目录
	_, err := p.List(ctx, "subdir", types.ListOpts{})
	if err == nil || !strings.Contains(err.Error(), types.ErrNotDir.Error()) {
		t.Errorf("got error %v, want %v", err, types.ErrNotDir)
	}
}

// TestMCPToolProviderOpen 验证用户打开工具查看帮助信息的场景。
// 用户故事：用户想要查看某个工具的使用说明和参数信息，以便知道如何使用这个工具。
func TestMCPToolProviderOpen(t *testing.T) {
	ctx := context.Background()
	client := &mockMCPClient{
		tools: []MCPTool{
			{Name: "create_issue", Description: "Create an issue", InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"title": map[string]any{"type": "string"},
				},
			}},
		},
	}
	p := NewMCPToolProvider(client)

	// 用户打开工具查看帮助信息
	rc, err := p.Open(ctx, "create-issue")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer rc.Close()
	content, _ := io.ReadAll(rc)
	if !strings.Contains(string(content), "create-issue") {
		t.Errorf("help text doesn't contain tool name: %s", string(content))
	}
}

// TestMCPToolProviderExec 验证用户执行工具或提示的场景。
// 用户故事：用户想要调用某个工具或提示来执行具体的操作，比如创建问题、总结文本等。
func TestMCPToolProviderExec(t *testing.T) {
	ctx := context.Background()
	client := &mockMCPClient{
		tools: []MCPTool{
			{Name: "create_issue", Description: "Create an issue", InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"title": map[string]any{"type": "string"},
				},
			}},
		},
		prompts: []MCPPrompt{
			{Name: "summarize", Description: "Summarize", ArgSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"text": map[string]any{"type": "string"},
				},
			}},
		},
	}
	p := NewMCPToolProvider(client)

	t.Run("执行工具", func(t *testing.T) {
		userStory := "用户想要执行一个工具，并传入必要的参数"
		rc, err := p.Exec(ctx, "create-issue", []string{"--title", "bug"}, nil)
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", userStory, err)
		}
		defer rc.Close()
		content, _ := io.ReadAll(rc)
		if !strings.Contains(string(content), "result: create_issue") {
			t.Errorf("%s: unexpected output: %s", userStory, string(content))
		}
	})

	t.Run("执行提示", func(t *testing.T) {
		userStory := "用户想要执行一个提示，并传入必要的参数"
		rc, err := p.Exec(ctx, "summarize", []string{"--text", "hello"}, nil)
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", userStory, err)
		}
		defer rc.Close()
		content, _ := io.ReadAll(rc)
		if !strings.Contains(string(content), "prompt result: summarize") {
			t.Errorf("%s: unexpected output: %s", userStory, string(content))
		}
	})

	t.Run("尝试执行不存在的工具", func(t *testing.T) {
		userStory := "用户尝试执行一个不存在的工具，应该收到错误"
		_, err := p.Exec(ctx, "nonexistent", nil, nil)
		if err == nil || !strings.Contains(err.Error(), types.ErrNotExecutable.Error()) {
			t.Errorf("%s: got error %v, want %v", userStory, err, types.ErrNotExecutable)
		}
	})
}

// TestMCPToolProviderExecWithStdin 验证用户通过标准输入执行工具的场景。
// 用户故事：用户想要通过标准输入传递数据给工具，比如处理来自管道的数据。
func TestMCPToolProviderExecWithStdin(t *testing.T) {
	ctx := context.Background()
	client := &mockMCPClient{
		tools: []MCPTool{
			{Name: "process", Description: "Process data", InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"data": map[string]any{"type": "string"},
				},
			}},
		},
	}
	p := NewMCPToolProvider(client)

	// 用户通过标准输入传递数据给工具
	stdin := strings.NewReader("input data")
	_, err := p.Exec(ctx, "process", nil, stdin)
	if err != nil {
		t.Fatalf("unexpected error with stdin: %v", err)
	}
}

// TestMCPToolProviderSearch 验证用户搜索工具或提示的场景。
// 用户故事：用户想要根据关键词搜索相关的工具或提示，以便快速找到需要的功能。
func TestMCPToolProviderSearch(t *testing.T) {
	ctx := context.Background()
	client := &mockMCPClient{
		tools: []MCPTool{
			{Name: "create_issue", Description: "Create GitHub issue"},
			{Name: "list_issues", Description: "List GitHub issues"},
		},
		prompts: []MCPPrompt{
			{Name: "summarize", Description: "Summarize text"},
		},
	}
	p := NewMCPToolProvider(client)

	tests := []struct {
		name      string
		userStory string
		query     string
		wantCount int
	}{
		{
			name:      "按工具名称搜索",
			userStory: "用户想要根据工具名称搜索相关工具",
			query:     "create",
			wantCount: 1,
		},
		{
			name:      "按描述搜索",
			userStory: "用户想要根据描述文字搜索相关的工具和提示",
			query:     "github",
			wantCount: 2,
		},
		{
			name:      "搜索提示",
			userStory: "用户想要搜索提示",
			query:     "summarize",
			wantCount: 1,
		},
		{
			name:      "搜索无匹配项",
			userStory: "用户搜索一个不存在的关键词，应该返回空结果",
			query:     "nonexistent",
			wantCount: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			results, err := p.Search(ctx, tt.query, types.SearchOpts{})
			if err != nil {
				t.Fatalf("%s: unexpected error: %v", tt.userStory, err)
			}
			if len(results) != tt.wantCount {
				t.Errorf("%s: got %d results, want %d", tt.userStory, len(results), tt.wantCount)
			}
		})
	}
}

// TestNewMCPResourceProvider 验证用户创建MCP资源提供者的场景。
// 用户故事：用户想要创建一个资源提供者，用于访问和管理MCP服务器提供的各种资源文件。
func TestNewMCPResourceProvider(t *testing.T) {
	// 用户创建一个资源提供者，连接到MCP客户端
	client := &mockMCPClient{}
	p := NewMCPResourceProvider(client)
	if p == nil {
		t.Fatal("NewMCPResourceProvider returned nil")
	}
	if p.client != client {
		t.Error("client not set correctly")
	}
}

// TestMCPResourceProviderStat 验证用户查询资源信息的场景。
// 用户故事：用户想要查看某个资源的详细信息，比如它的URI、名称、类型等。
func TestMCPResourceProviderStat(t *testing.T) {
	ctx := context.Background()
	client := &mockMCPClient{
		resources: []MCPResource{
			{URI: "file:///notes.txt", Name: "notes.txt", Description: "My notes", MimeType: "text/plain"},
		},
	}
	p := NewMCPResourceProvider(client)

	t.Run("查看根目录", func(t *testing.T) {
		userStory := "用户想要查看资源提供者的根目录信息"
		entry, err := p.Stat(ctx, "")
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", userStory, err)
		}
		if !entry.IsDir {
			t.Error("root should be a dir")
		}
	})

	t.Run("查看已存在的资源", func(t *testing.T) {
		userStory := "用户想要查看某个资源的详细信息"
		entry, err := p.Stat(ctx, "notes.txt")
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", userStory, err)
		}
		if entry.Meta["kind"] != "resource" {
			t.Errorf("%s: kind = %q, want resource", userStory, entry.Meta["kind"])
		}
		if entry.Meta["uri"] != "file:///notes.txt" {
			t.Errorf("%s: uri = %q, want file:///notes.txt", userStory, entry.Meta["uri"])
		}
	})

	t.Run("查看不存在的资源", func(t *testing.T) {
		userStory := "用户尝试查看一个不存在的资源，应该收到错误"
		_, err := p.Stat(ctx, "nonexistent")
		if err == nil || !strings.Contains(err.Error(), types.ErrNotFound.Error()) {
			t.Errorf("%s: got error %v, want %v", userStory, err, types.ErrNotFound)
		}
	})
}

// TestMCPResourceProviderList 验证用户列出所有可用资源的场景。
// 用户故事：用户想要查看MCP服务器提供了哪些资源文件，以便了解可以访问哪些数据。
func TestMCPResourceProviderList(t *testing.T) {
	ctx := context.Background()
	client := &mockMCPClient{
		resources: []MCPResource{
			{URI: "file:///notes.txt", Name: "notes.txt", MimeType: "text/plain"},
			{URI: "file:///data.json", Name: "data.json", MimeType: "application/json"},
		},
	}
	p := NewMCPResourceProvider(client)

	// 用户列出所有可用的资源文件
	entries, err := p.List(ctx, "", types.ListOpts{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(entries) != 2 {
		t.Errorf("got %d entries, want 2", len(entries))
	}
}

// TestMCPResourceProviderOpen 验证用户打开并读取资源内容的场景。
// 用户故事：用户想要读取某个资源文件的内容，比如查看配置文件或数据文件。
func TestMCPResourceProviderOpen(t *testing.T) {
	ctx := context.Background()
	client := &mockMCPClient{
		resources: []MCPResource{
			{URI: "file:///test.txt", Name: "test.txt"},
		},
	}
	p := NewMCPResourceProvider(client)

	// 用户打开并读取资源文件的内容
	rc, err := p.Open(ctx, "test.txt")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer rc.Close()
	content, _ := io.ReadAll(rc)
	if !strings.Contains(string(content), "file:///test.txt") {
		t.Errorf("content doesn't contain URI: %s", string(content))
	}
}

// TestMCPResourceProviderSearch 验证用户搜索资源的场景。
// 用户故事：用户想要根据关键词搜索相关的资源文件，以便快速找到需要的数据。
func TestMCPResourceProviderSearch(t *testing.T) {
	ctx := context.Background()
	client := &mockMCPClient{
		resources: []MCPResource{
			{URI: "file:///notes.txt", Name: "notes.txt", Description: "My notes"},
			{URI: "file:///data.json", Name: "data.json", Description: "JSON data"},
		},
	}
	p := NewMCPResourceProvider(client)

	// 用户搜索包含"notes"关键词的资源
	results, err := p.Search(ctx, "notes", types.SearchOpts{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 1 {
		t.Errorf("got %d results, want 1", len(results))
	}
}

// TestCliName 验证用户将工具名称转换为CLI友好格式的场景。
// 用户故事：用户在命令行中使用工具时，系统需要将下划线格式的名称转换为短横线格式，以便在CLI中使用。
func TestCliName(t *testing.T) {
	tests := []struct {
		name      string
		userStory string
		input     string
		expected  string
	}{
		{
			name:      "转换下划线为短横线",
			userStory: "用户想要将create_issue转换为create-issue格式",
			input:     "create_issue",
			expected:  "create-issue",
		},
		{
			name:      "转换多个下划线",
			userStory: "用户想要将list_all_files转换为list-all-files格式",
			input:     "list_all_files",
			expected:  "list-all-files",
		},
		{
			name:      "保持已是短横线的格式",
			userStory: "用户提供的名称已经是短横线格式，不需要转换",
			input:     "already-kebab",
			expected:  "already-kebab",
		},
		{
			name:      "单个单词不需要转换",
			userStory: "用户提供的名称只有一个单词，不需要转换",
			input:     "single",
			expected:  "single",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := cliName(tt.input)
			if result != tt.expected {
				t.Errorf("%s: cliName(%q) = %q, want %q", tt.userStory, tt.input, result, tt.expected)
			}
		})
	}
}

// TestResourceFileName 验证用户从资源URI获取文件名的场景。
// 用户故事：用户想要从资源URI中提取文件名，以便在文件系统中显示或使用。
func TestResourceFileName(t *testing.T) {
	tests := []struct {
		name      string
		userStory string
		resource  MCPResource
		expected  string
	}{
		{
			name:      "使用资源的名称",
			userStory: "用户想要使用资源自定义的名称而不是URI中的名称",
			resource:  MCPResource{URI: "file:///a/b.txt", Name: "custom.txt"},
			expected:  "custom.txt",
		},
		{
			name:      "从URI中提取文件名",
			userStory: "用户想要从URI路径中提取文件名",
			resource:  MCPResource{URI: "file:///a/b.txt"},
			expected:  "b.txt",
		},
		{
			name:      "处理目录URI",
			userStory: "用户处理以斜杠结尾的目录URI",
			resource:  MCPResource{URI: "file:///a/b/"},
			expected:  "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := resourceFileName(tt.resource)
			if result != tt.expected {
				t.Errorf("%s: got %q, want %q", tt.userStory, result, tt.expected)
			}
		})
	}
}

// TestParseCLIArgs 验证用户解析命令行参数的场景。
// 用户故事：用户在命令行中执行工具时，需要将命令行参数解析为工具所需的格式。
func TestParseCLIArgs(t *testing.T) {
	tests := []struct {
		name      string
		userStory string
		args      []string
		schema    map[string]any
		want      map[string]any
		wantErr   bool
	}{
		{
			name:      "解析字符串参数",
			userStory: "用户想要传递一个字符串参数给工具",
			args:      []string{"--title", "my title"},
			schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"title": map[string]any{"type": "string"},
				},
			},
			want: map[string]any{"title": "my title"},
		},
		{
			name:      "解析布尔参数",
			userStory: "用户想要传递一个布尔标志给工具",
			args:      []string{"--verbose"},
			schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"verbose": map[string]any{"type": "boolean"},
				},
			},
			want: map[string]any{"verbose": true},
		},
		{
			name:      "解析数字参数",
			userStory: "用户想要传递一个数字参数给工具",
			args:      []string{"--count", "42"},
			schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"count": map[string]any{"type": "number"},
				},
			},
			want: map[string]any{"count": json.Number("42")},
		},
		{
			name:      "解析数组参数",
			userStory: "用户想要传递一个逗号分隔的数组参数给工具",
			args:      []string{"--items", "a,b,c"},
			schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"items": map[string]any{"type": "array"},
				},
			},
			want: map[string]any{"items": []string{"a", "b", "c"}},
		},
		{
			name:      "短横线转换为下划线",
			userStory: "用户使用短横线格式的参数名，系统需要转换为下划线格式",
			args:      []string{"--my-arg", "value"},
			schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"my_arg": map[string]any{"type": "string"},
				},
			},
			want: map[string]any{"my_arg": "value"},
		},
		{
			name:      "缺少必需参数",
			userStory: "用户没有提供必需的参数，应该收到错误",
			args:      []string{},
			schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"title": map[string]any{"type": "string"},
				},
				"required": []any{"title"},
			},
			wantErr: true,
		},
		{
			name:      "非布尔参数缺少值",
			userStory: "用户提供了参数标志但没有提供值，应该收到错误",
			args:      []string{"--title"},
			schema:    map[string]any{"type": "object", "properties": map[string]any{"title": map[string]any{"type": "string"}}},
			wantErr:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := ParseCLIArgs(tt.args, tt.schema)
			if tt.wantErr {
				if err == nil {
					t.Errorf("%s: expected error, got nil", tt.userStory)
				}
				return
			}
			if err != nil {
				t.Fatalf("%s: unexpected error: %v", tt.userStory, err)
			}
			// 比较结果
			for k, wantV := range tt.want {
				gotV := result[k]
				// 根据不同类型进行比较
				switch wantV := wantV.(type) {
				case []string:
					gotSlice, ok := gotV.([]string)
					if !ok || !sliceEqual(gotSlice, wantV) {
						t.Errorf("%s: result[%q] = %v, want %v", tt.userStory, k, gotV, wantV)
					}
				default:
					if gotV != wantV {
						t.Errorf("%s: result[%q] = %v, want %v", tt.userStory, k, gotV, wantV)
					}
				}
			}
		})
	}
}

func sliceEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestFormatToolHelp 验证用户查看工具帮助信息的场景。
// 用户故事：用户想要查看工具的使用说明，包括工具名称、描述、参数等信息。
func TestFormatToolHelp(t *testing.T) {
	tool := MCPTool{
		Name:        "create_issue",
		Description: "Create a GitHub issue",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"title": map[string]any{
					"type":        "string",
					"description": "Issue title",
				},
				"body": map[string]any{
					"type":        "string",
					"description": "Issue body",
				},
			},
			"required": []any{"title"},
		},
	}

	// 用户查看工具的帮助信息
	help := FormatToolHelp(tool)
	if !strings.Contains(help, "create-issue") {
		t.Errorf("help doesn't contain tool name")
	}
	if !strings.Contains(help, "Create a GitHub issue") {
		t.Errorf("help doesn't contain description")
	}
	if !strings.Contains(help, "[required]") {
		t.Errorf("help doesn't mark required parameter")
	}
}

// TestFormatPromptHelp 验证用户查看提示帮助信息的场景。
// 用户故事：用户想要查看提示的使用说明，包括提示名称、描述、参数等信息。
func TestFormatPromptHelp(t *testing.T) {
	prompt := MCPPrompt{
		Name:        "summarize",
		Description: "Summarize text",
		ArgSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"text": map[string]any{
					"type":        "string",
					"description": "Text to summarize",
				},
			},
		},
	}

	// 用户查看提示的帮助信息
	help := FormatPromptHelp(prompt)
	if !strings.Contains(help, "summarize") {
		t.Errorf("help doesn't contain prompt name")
	}
	if !strings.Contains(help, "Summarize text") {
		t.Errorf("help doesn't contain description")
	}
}
