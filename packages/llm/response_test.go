package llm

import "testing"

// TestChatResponseCreation verifies chat response can be created.
// 用户故事：用户需要处理 LLM 的完整响应。
func TestChatResponseCreation(t *testing.T) {
	resp := &ChatResponse{
		ID:    "resp-123",
		Model: "gpt-4",
		Message: Message{
			Role:    RoleAssistant,
			Content: "Hello! How can I help you?",
		},
		Usage: Usage{
			PromptTokens:     10,
			CompletionTokens: 20,
			TotalTokens:      30,
		},
		Extra: map[string]any{
			"finish_reason": "stop",
		},
	}

	if resp.ID == "" {
		t.Error("response ID should not be empty")
	}
	if resp.Model == "" {
		t.Error("response model should not be empty")
	}
	if resp.Message.Role != RoleAssistant {
		t.Errorf("message role = %q, want %q", resp.Message.Role, RoleAssistant)
	}
}

// TestChatResponseWithToolCalls verifies response with tool calls.
// 用户故事：LLM 可能调用工具来响应用户请求。
func TestChatResponseWithToolCalls(t *testing.T) {
	resp := &ChatResponse{
		ID:    "resp-456",
		Model: "claude-3-opus",
		Message: Message{
			Role: RoleAssistant,
			Content: "Let me check that for you.",
			ToolCalls: []ToolCall{
				{
					ID:   "call_abc",
					Name: "search_database",
					Args: map[string]any{"query": "SELECT * FROM users"},
				},
			},
		},
		Usage: Usage{
			PromptTokens:     15,
			CompletionTokens: 25,
			TotalTokens:      40,
		},
	}

	if len(resp.Message.ToolCalls) == 0 {
		t.Error("response should contain tool calls")
	}
	if resp.Message.ToolCalls[0].Name != "search_database" {
		t.Errorf("tool call name = %q, want %q", resp.Message.ToolCalls[0].Name, "search_database")
	}
}

// TestChatResponseExtra verifies provider-specific extra data.
// 用户故事：不同 Provider 可能有额外的响应数据。
func TestChatResponseExtra(t *testing.T) {
	resp := &ChatResponse{
		ID:    "resp-789",
		Model: "gpt-4",
		Message: Message{
			Role:    RoleAssistant,
			Content: "Done!",
		},
		Extra: map[string]any{
			"finish_reason":  "stop",
			"system_fingerprint": "fp_123",
			"logprobs":     true,
		},
	}

	if resp.Extra == nil {
		t.Error("Extra map should not be nil")
	}
	if resp.Extra["finish_reason"] != "stop" {
		t.Errorf("finish_reason = %v, want %v", resp.Extra["finish_reason"], "stop")
	}
}

// TestUsageTotal verifies usage calculation.
// 用户故事：用户需要知道使用的 token 总数。
func TestUsageTotal(t *testing.T) {
	tests := []struct {
		name     string
		usage    *Usage
		expected int
	}{
		{
			name: "normal usage",
			usage: &Usage{
				PromptTokens:     10,
				CompletionTokens: 20,
				TotalTokens:      30,
			},
			expected: 30,
		},
		{
			name:     "nil usage",
			usage:    nil,
			expected: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			total := tt.usage.Total()
			if total != tt.expected {
				t.Errorf("Total() = %d, want %d", total, tt.expected)
			}
		})
	}
}

// TestUsageExtra verifies provider-specific usage data.
// 用户故事：某些 Provider（如 Claude）有缓存相关 token 信息。
func TestUsageExtra(t *testing.T) {
	usage := &Usage{
		PromptTokens:     100,
		CompletionTokens: 50,
		TotalTokens:      150,
		Extra: map[string]any{
			"cache_read_tokens":   10,
			"cache_write_tokens":  5,
		},
	}

	if usage.Extra == nil {
		t.Error("Extra map should not be nil")
	}
	if usage.Extra["cache_read_tokens"] != 10 {
		t.Errorf("cache_read_tokens = %v, want %v", usage.Extra["cache_read_tokens"], 10)
	}
}

// TestChatStreamChunk verifies streaming chunk structure.
// 用户故事：用户需要处理流式响应的分块数据。
func TestChatStreamChunk(t *testing.T) {
	chunk := &ChatStreamChunk{
		ID: "chunk-001",
		Message: PartialMessage{
			Role:    RoleAssistant,
			Content: "Hello",
			Delta:   true,
		},
		Done: false,
	}

	if chunk.ID == "" {
		t.Error("chunk ID should not be empty")
	}
	if chunk.Message.Role == "" {
		t.Error("message role should not be empty")
	}
	if chunk.IsFinal() {
		t.Error("chunk should not be final")
	}
}

// TestChatStreamChunkFinal verifies final chunk detection.
// 用户故事：用户需要知道流式响应何时结束。
func TestChatStreamChunkFinal(t *testing.T) {
	chunk := &ChatStreamChunk{
		ID:   "chunk-final",
		Done: true,
		Usage: &Usage{
			PromptTokens:     10,
			CompletionTokens: 20,
			TotalTokens:      30,
		},
	}

	if !chunk.IsFinal() {
		t.Error("chunk should be final")
	}
	if chunk.Usage == nil {
		t.Error("final chunk should include usage")
	}
}

// TestPartialMessageHasContent verifies content detection.
// 用户故事：用户需要判断分块是否包含内容。
func TestPartialMessageHasContent(t *testing.T) {
	tests := []struct {
		name     string
		msg      *PartialMessage
		expected bool
	}{
		{
			name: "has content",
			msg: &PartialMessage{
				Content: "Hello",
			},
			expected: true,
		},
		{
			name:     "no content",
			msg:      &PartialMessage{Content: ""},
			expected: false,
		},
		{
			name:     "nil message",
			msg:      nil,
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.msg.HasContent() != tt.expected {
				t.Errorf("HasContent() = %v, want %v", tt.msg.HasContent(), tt.expected)
			}
		})
	}
}

// TestPartialMessageHasToolCalls verifies tool call detection.
// 用户故事：用户需要判断分块是否包含工具调用。
func TestPartialMessageHasToolCalls(t *testing.T) {
	tests := []struct {
		name     string
		msg      *PartialMessage
		expected bool
	}{
		{
			name: "has tool calls",
			msg: &PartialMessage{
				ToolCalls: []ToolCall{
					{ID: "call_1", Name: "func1"},
				},
			},
			expected: true,
		},
		{
			name:     "no tool calls",
			msg:      &PartialMessage{},
			expected: false,
		},
		{
			name:     "nil message",
			msg:      nil,
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.msg.HasToolCalls() != tt.expected {
				t.Errorf("HasToolCalls() = %v, want %v", tt.msg.HasToolCalls(), tt.expected)
			}
		})
	}
}

// TestChatResponseClone verifies response cloning.
// 用户故事：用户需要复制响应而不影响原始数据。
func TestChatResponseClone(t *testing.T) {
	original := &ChatResponse{
		ID:    "resp-123",
		Model: "gpt-4",
		Message: Message{
			Role:    RoleAssistant,
			Content: "Hello",
			Extra:   map[string]any{"key": "val"},
		},
		Usage: Usage{
			PromptTokens:     10,
			CompletionTokens: 20,
			TotalTokens:      30,
			Extra:            map[string]any{"usage_key": "usage_val"},
		},
		Extra: map[string]any{"resp_key": "resp_val"},
	}

	cloned := original.Clone()

	// Verify clone values match
	if cloned.ID != original.ID {
		t.Errorf("cloned ID = %q, want %q", cloned.ID, original.ID)
	}
	if cloned.Model != original.Model {
		t.Errorf("cloned Model = %q, want %q", cloned.Model, original.Model)
	}
	if cloned.Message.Content != original.Message.Content {
		t.Errorf("cloned Content = %q, want %q", cloned.Message.Content, original.Message.Content)
	}
	if cloned.Usage.PromptTokens != original.Usage.PromptTokens {
		t.Errorf("cloned PromptTokens = %d, want %d", cloned.Usage.PromptTokens, original.Usage.PromptTokens)
	}

	// Modify original and verify clone is unaffected
	original.Message.Content = "Modified"
	if cloned.Message.Content == "Modified" {
		t.Error("modifying original should not affect clone")
	}
	original.Extra["resp_key"] = "modified"
	if cloned.Extra["resp_key"] == "modified" {
		t.Error("modifying original Extra should not affect clone")
	}
}

// TestChatResponseCloneNil verifies cloning nil returns nil.
func TestChatResponseCloneNil(t *testing.T) {
	var resp *ChatResponse
	if cloned := resp.Clone(); cloned != nil {
		t.Error("cloning nil should return nil")
	}
}

// TestChatStreamChunkClone verifies chunk cloning.
func TestChatStreamChunkClone(t *testing.T) {
	original := &ChatStreamChunk{
		ID:   "chunk-123",
		Done: true,
		Message: PartialMessage{
			Role:    RoleAssistant,
			Content: "Partial",
			ToolCalls: []ToolCall{
				{ID: "tc1", Name: "func1", Args: map[string]any{"a": 1}},
			},
		},
		Usage: &Usage{
			PromptTokens:     5,
			CompletionTokens: 10,
			TotalTokens:      15,
		},
		Extra: map[string]any{"chunk_key": "chunk_val"},
	}

	cloned := original.Clone()

	if cloned.ID != original.ID {
		t.Errorf("cloned ID = %q, want %q", cloned.ID, original.ID)
	}
	if cloned.Message.Content != original.Message.Content {
		t.Errorf("cloned Content = %q, want %q", cloned.Message.Content, original.Message.Content)
	}
	if len(cloned.Message.ToolCalls) != len(original.Message.ToolCalls) {
		t.Errorf("cloned ToolCalls length mismatch")
	}
}
