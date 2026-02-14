package llm

import "testing"

// TestMessageRoles verifies that role constants are properly defined.
// 用户故事：开发者需要使用预定义的角色常量来创建消息。
func TestMessageRoles(t *testing.T) {
	tests := []struct {
		name string
		role string
	}{
		{"RoleSystem", RoleSystem},
		{"RoleUser", RoleUser},
		{"RoleAssistant", RoleAssistant},
		{"RoleTool", RoleTool},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.role == "" {
				t.Error("role constant should not be empty")
			}
		})
	}
}

// TestMessageCreation verifies messages can be created with different roles.
// 用户故事：用户需要创建不同类型的消息来构建对话历史。
func TestMessageCreation(t *testing.T) {
	tests := []struct {
		name string
		msg  *Message
	}{
		{
			name: "system message",
			msg: &Message{
				Role:    RoleSystem,
				Content: "You are a helpful assistant.",
			},
		},
		{
			name: "user message",
			msg: &Message{
				Role:    RoleUser,
				Content: "Hello, how are you?",
			},
		},
		{
			name: "assistant message with tool calls",
			msg: &Message{
				Role:    RoleAssistant,
				Content: "Let me check the weather for you.",
				ToolCalls: []ToolCall{
					{
						ID:   "call_123",
						Name: "get_weather",
						Args: map[string]any{"location": "Tokyo"},
					},
				},
			},
		},
		{
			name: "tool response message",
			msg: &Message{
				Role:    RoleTool,
				Content: "The weather in Tokyo is sunny.",
				Name:    "get_weather",
				ToolID:  "call_123",
			},
		},
		{
			name: "message with extra parameters",
			msg: &Message{
				Role:    RoleUser,
				Content: "Hello",
				Extra: map[string]any{
					"provider_specific": "value",
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.msg.Role == "" {
				t.Error("message role should not be empty")
			}
		})
	}
}

// TestMessageClone verifies that message cloning creates a deep copy.
// 用户故事：用户需要复制消息以修改而不影响原始消息。
func TestMessageClone(t *testing.T) {
	original := &Message{
		Role:    RoleUser,
		Content: "Hello",
		Name:    "user1",
		ToolID:  "tool123",
		Extra: map[string]any{
			"key1": "value1",
		},
		ToolCalls: []ToolCall{
			{
				ID:   "call_123",
				Name: "my_function",
				Args: map[string]any{"arg1": "val1"},
				Extra: map[string]any{"x": 1},
			},
		},
	}

	cloned := original.Clone()

	// Verify cloned values match
	if cloned.Role != original.Role {
		t.Errorf("cloned role = %q, want %q", cloned.Role, original.Role)
	}
	if cloned.Content != original.Content {
		t.Errorf("cloned content = %q, want %q", cloned.Content, original.Content)
	}
	if cloned.Name != original.Name {
		t.Errorf("cloned name = %q, want %q", cloned.Name, original.Name)
	}
	if cloned.ToolID != original.ToolID {
		t.Errorf("cloned toolID = %q, want %q", cloned.ToolID, original.ToolID)
	}

	// Verify Extra is cloned (not same reference)
	if cloned.Extra == nil {
		t.Error("cloned Extra should not be nil")
	} else if cloned.Extra["key1"] != original.Extra["key1"] {
		t.Errorf("cloned Extra value mismatch")
	}

	// Verify ToolCalls is cloned
	if len(cloned.ToolCalls) != len(original.ToolCalls) {
		t.Errorf("cloned ToolCalls length = %d, want %d", len(cloned.ToolCalls), len(original.ToolCalls))
	} else if len(cloned.ToolCalls) > 0 {
		tc := cloned.ToolCalls[0]
		otc := original.ToolCalls[0]
		if tc.ID != otc.ID {
			t.Errorf("cloned ToolCall ID = %q, want %q", tc.ID, otc.ID)
		}
		if tc.Name != otc.Name {
			t.Errorf("cloned ToolCall Name = %q, want %q", tc.Name, otc.Name)
		}
	}

	// Modify original and verify clone is unaffected
	original.Content = "Changed"
	if cloned.Content == "Changed" {
		t.Error("modifying original should not affect clone")
	}

	original.Extra["key1"] = "changed"
	if cloned.Extra["key1"] == "changed" {
		t.Error("modifying original Extra should not affect clone")
	}
}

// TestMessageCloneNil verifies cloning nil returns nil.
func TestMessageCloneNil(t *testing.T) {
	var msg *Message
	if cloned := msg.Clone(); cloned != nil {
		t.Error("cloning nil should return nil")
	}
}

// TestTool verifies tool structure.
// 用户故事：开发者需要定义工具供 LLM 调用。
func TestTool(t *testing.T) {
	tool := Tool{
		Name:        "get_weather",
		Description: "Get the current weather for a location",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"location": map[string]any{
					"type":        "string",
					"description": "The city name",
				},
			},
			"required": []string{"location"},
		},
		Extra: map[string]any{
			"provider_specific": true,
		},
	}

	if tool.Name == "" {
		t.Error("tool name should not be empty")
	}
	if tool.Description == "" {
		t.Error("tool description should not be empty")
	}
	if tool.InputSchema == nil {
		t.Error("tool input schema should not be nil")
	}
}

// TestToolCall verifies tool call structure.
func TestToolCall(t *testing.T) {
	call := ToolCall{
		ID:   "call_abc123",
		Name: "calculate_sum",
		Args: map[string]any{
			"a": 1,
			"b": 2,
		},
		Extra: map[string]any{
			"timeout": 30,
		},
	}

	if call.ID == "" {
		t.Error("tool call ID should not be empty")
	}
	if call.Name == "" {
		t.Error("tool call name should not be empty")
	}
	if call.Args == nil {
		t.Error("tool call args should not be nil")
	}
}
