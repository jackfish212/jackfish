// Command vos-demo demonstrates the VOS virtual operating system.
//
// It creates a VOS instance with several mounts and runs shell commands
// to showcase the unified Provider model: filesystem entries (r/rw) and
// executable tools/prompts (r-x) coexist in the same namespace.
package main

import (
	"context"
	"fmt"

	"jack-fish/vos"
	"jack-fish/vos/mounts"
)

func main() {
	ctx := context.Background()
	v := vos.New()

	// --- Mount local filesystem (current directory, read-only) ---
	localFS := mounts.NewLocalFS(".", vos.PermRO)
	must(v.Mount("/mnt/local", localFS))

	// --- Mount in-memory FS for /tmp ---
	tmpFS := mounts.NewMemFS(vos.PermRW)
	must(v.Mount("/tmp", tmpFS))

	// --- Mount mock MCP server via convenience function ---
	// This creates:
	//   /demo/tools  → MCPToolProvider  (tools + prompts, r-x)
	//   /demo/data   → MCPResourceProvider (resources, r--)
	mock := &MockMCPClient{}
	must(mounts.MountMCP(v, "/demo", mock))

	// --- Create a shell and run commands ---
	sh := v.Shell()

	commands := []string{
		// Navigate the virtual directory tree.
		"ls /",
		"ls /demo",
		"ls /demo/tools",
		"ls /demo/data",

		// Read a tool's help text.
		"/demo/tools/greet -h",

		// Execute a tool.
		"/demo/tools/greet --name World",

		// Execute a prompt.
		"/demo/tools/code-review --code 'func main() {}'",

		// Read a resource.
		"read /demo/data/readme.md",

		// Write and read from /tmp (in-memory).
		"write /tmp/hello.txt Hello from VOS!",
		"read /tmp/hello.txt",

		// Pipe: read a file and pipe into a tool.
		"read /tmp/hello.txt | /demo/tools/echo",

		// Show all mounts.
		"mount",

		// Cross-mount search.
		"search demo",
	}

	for _, cmd := range commands {
		fmt.Printf("\033[1;36m$ %s\033[0m\n", cmd)
		result := sh.Execute(ctx, cmd)
		if result.Output != "" {
			fmt.Print(result.Output)
		}
		if result.Code != 0 {
			fmt.Printf("  (exit code: %d)\n", result.Code)
		}
		fmt.Println()
	}
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

// ---------------------------------------------------------------------------
// Mock MCP Client — simulates an MCP server for demonstration
// ---------------------------------------------------------------------------

type MockMCPClient struct{}

func (m *MockMCPClient) ListTools(_ context.Context) ([]mounts.MCPTool, error) {
	return []mounts.MCPTool{
		{
			Name:        "greet",
			Description: "Greet someone by name",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name": map[string]any{
						"type":        "string",
						"description": "The name to greet",
					},
				},
				"required": []any{"name"},
			},
		},
		{
			Name:        "echo",
			Description: "Echo back the piped input",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			Name:        "add_numbers",
			Description: "Add two numbers together",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"a": map[string]any{
						"type":        "number",
						"description": "First number",
					},
					"b": map[string]any{
						"type":        "number",
						"description": "Second number",
					},
				},
				"required": []any{"a", "b"},
			},
		},
	}, nil
}

func (m *MockMCPClient) CallTool(_ context.Context, name string, args map[string]any) (*mounts.MCPToolResult, error) {
	switch name {
	case "greet":
		n, _ := args["name"].(string)
		return &mounts.MCPToolResult{
			Content: []mounts.MCPContent{{Type: "text", Text: fmt.Sprintf("Hello, %s!", n)}},
		}, nil
	case "echo":
		input, _ := args["_stdin"].(string)
		if input == "" {
			input = "(no input)"
		}
		return &mounts.MCPToolResult{
			Content: []mounts.MCPContent{{Type: "text", Text: fmt.Sprintf("echo: %s", input)}},
		}, nil
	case "add_numbers":
		a, _ := args["a"].(fmt.Stringer)
		b, _ := args["b"].(fmt.Stringer)
		return &mounts.MCPToolResult{
			Content: []mounts.MCPContent{{Type: "text", Text: fmt.Sprintf("Result: %v + %v = (calculated)", a, b)}},
		}, nil
	default:
		return nil, fmt.Errorf("unknown tool: %s", name)
	}  
}

func (m *MockMCPClient) ListResources(_ context.Context) ([]mounts.MCPResource, error) {
	return []mounts.MCPResource{
		{URI: "demo://docs/readme", Name: "readme.md", Description: "Project README", MimeType: "text/markdown"},
		{URI: "demo://docs/guide", Name: "guide.md", Description: "User Guide", MimeType: "text/markdown"},
	}, nil
}

func (m *MockMCPClient) ReadResource(_ context.Context, uri string) (string, error) {
	switch uri {
	case "demo://docs/readme":
		return "# Demo Project\n\nThis is a demo VOS mount backed by a mock MCP server.\n", nil
	case "demo://docs/guide":
		return "# User Guide\n\nUse `ls` to browse, `read` to view, and execute tools from any path.\n", nil
	default:
		return "", fmt.Errorf("resource not found: %s", uri)
	}
}

func (m *MockMCPClient) ListPrompts(_ context.Context) ([]mounts.MCPPrompt, error) {
	return []mounts.MCPPrompt{
		{
			Name:        "code_review",
			Description: "Generate a code review prompt",
			ArgSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"code": map[string]any{
						"type":        "string",
						"description": "The code to review",
					},
				},
				"required": []any{"code"},
			},
		},
	}, nil
}

func (m *MockMCPClient) GetPrompt(_ context.Context, name string, args map[string]any) (string, error) {
	switch name {
	case "code_review":
		code, _ := args["code"].(string)
		return fmt.Sprintf("Please review the following code:\n\n```\n%s\n```\n\nFocus on correctness, readability, and performance.", code), nil
	default:
		return "", fmt.Errorf("unknown prompt: %s", name)
	}
}
