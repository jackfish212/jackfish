package llm

import (
	"context"
	"testing"
)

var _ Client = (*mockClient)(nil)
var _ StreamingClient = (*mockClient)(nil)

type mockClient struct{}

func (m *mockClient) Chat(ctx context.Context, req *ChatRequest) (*ChatResponse, error) {
	return &ChatResponse{}, nil
}

func (m *mockClient) ChatStream(ctx context.Context, req *ChatRequest) (<-chan ChatStreamChunk, error) {
	ch := make(chan ChatStreamChunk, 1)
	close(ch)
	return ch, nil
}

// TestNewChatRequest verifies creating a new chat request.
// 用户故事：开发者需要创建一个基本的聊天请求，包含模型和消息列表。
func TestNewChatRequest(t *testing.T) {
	req := NewChatRequest("gpt-4", []Message{{Role: RoleUser, Content: "Hello"}})
	if req.Model != "gpt-4" {
		t.Errorf("Model = %q, want %q", req.Model, "gpt-4")
	}
}

// TestChatRequestFromJSON verifies creating chat request from JSON.
// 用户故事：用户希望从 JSON 字符串创建聊天请求，以便配置序列化和反序列化。
func TestChatRequestFromJSON(t *testing.T) {
	jsonStr := `{"model":"gpt-4","messages":[{"role":"user","content":"Hello"}],"max_tokens":2048,"temperature":0.8}`
	req, err := ChatRequestFromJSON(jsonStr)
	if err != nil {
		t.Fatalf("ChatRequestFromJSON() error = %v", err)
	}
	if req.Model != "gpt-4" {
		t.Errorf("Model = %q, want %q", req.Model, "gpt-4")
	}
	if req.MaxTokens != 2048 {
		t.Errorf("MaxTokens = %d, want %d", req.MaxTokens, 2048)
	}
	if req.GetTemperature() != 0.8 {
		t.Errorf("Temperature = %f, want %f", req.GetTemperature(), 0.8)
	}
}

// TestChatRequestFromJSONInvalid verifies error handling for invalid JSON.
// 用户故事：当传入无效的 JSON 时，用户希望获得明确的错误提示。
func TestChatRequestFromJSONInvalid(t *testing.T) {
	jsonStr := `{invalid json}`
	_, err := ChatRequestFromJSON(jsonStr)
	if err == nil {
		t.Error("ChatRequestFromJSON() should return error for invalid JSON")
	}
}

// TestWithThinking verifies setting thinking configuration.
// 用户故事：用户需要为模型配置思考模式（thinking），以便模型进行更深入的推理。
func TestWithThinking(t *testing.T) {
	req := NewChatRequest("glm-4.5", []Message{{Role: RoleUser, Content: "Hello"}})
	req = req.WithThinking(ThinkingConfig{
		Type: "default",
	})
	if req.Extra == nil || req.Extra["thinking"] == nil {
		t.Error("WithThinking should set thinking config")
	}
}

// TestWithThinkingClear verifies clearing history thinking.
// 用户故事：用户希望清除历史思考内容，以便开始新的对话上下文。
func TestWithThinkingClear(t *testing.T) {
	req := NewChatRequest("glm-4.5", []Message{})
	req = req.WithThinking(ThinkingConfig{
		ClearHistoryThinking: true,
	})
	thinking := req.Extra["thinking"].(map[string]any)
	if thinking["clear_history_thinking"] != true {
		t.Error("ClearHistoryThinking should be set to true")
	}
}

// TestWithThinkingPreserved verifies preserved thinking setting.
// 用户故事：用户需要保留思考内容，以便模型能够记忆之前的推理过程。
func TestWithThinkingPreserved(t *testing.T) {
	req := NewChatRequest("glm-4.5", []Message{})
	req = req.WithThinking(ThinkingConfig{})
	// Note: preservedThinking is unexported, so we verify the default behavior
	// When preservedThinking is nil, the "preserved" key should be set to false
	thinking := req.Extra["thinking"].(map[string]any)
	if thinking["preserved"] != false {
		t.Error("Default preserved should be false")
	}
}

// TestWithThinkingCombined verifies combined thinking configuration.
// 用户故事：用户需要组合多个思考配置选项，以满足复杂的对话场景需求。
func TestWithThinkingCombined(t *testing.T) {
	req := NewChatRequest("glm-4.5", []Message{})
	req = req.WithThinking(ThinkingConfig{
		Type:                  "enabled",
		ClearHistoryThinking: true,
	})

	thinking := req.Extra["thinking"].(map[string]any)
	if thinking["type"] != "enabled" {
		t.Error("Type should be enabled")
	}
	if thinking["clear_history_thinking"] != true {
		t.Error("ClearHistoryThinking should be true")
	}
}
