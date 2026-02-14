package llm

import (
	"context"
	"encoding/json"
)

type Client interface {
	Chat(ctx context.Context, req *ChatRequest) (*ChatResponse, error)
}

type StreamingClient interface {
	Client
	ChatStream(ctx context.Context, req *ChatRequest) (<-chan ChatStreamChunk, error)
}

type ThinkingConfig struct {
	Type               string `json:"thinking_type,omitempty"`
	ClearHistoryThinking bool `json:"thinking_clear_history_thinking,omitempty"`
	preservedThinking    *bool `json:"thinking_preserved,omitempty"`
}

type ChatRequest struct {
	Model       string           `json:"model"`
	Messages    []Message         `json:"messages"`
	MaxTokens   int               `json:"max_tokens,omitempty"`
	Tools       []Tool            `json:"tools,omitempty"`
	Stream      bool              `json:"stream,omitempty"`
	Temperature *float64          `json:"temperature,omitempty"`
	TopP        *float64          `json:"top_p,omitempty"`
	Extra       map[string]any      `json:"-,omitempty"`
}

func NewChatRequest(model string, messages []Message) *ChatRequest {
	return &ChatRequest{
		Model:    model,
		Messages: messages,
		MaxTokens: 4096,
	}
}

func ChatRequestFromJSON(jsonStr string) (*ChatRequest, error) {
	var req ChatRequest
	if err := json.Unmarshal([]byte(jsonStr), &req); err != nil {
		return nil, err
	}
	if req.MaxTokens == 0 {
		req.MaxTokens = 4096
	}
	return &req, nil
}

func (r *ChatRequest) WithTemperature(temp float64) *ChatRequest {
	r.Temperature = &temp
	return r
}

func (r *ChatRequest) WithTopP(topP float64) *ChatRequest {
	r.TopP = &topP
	return r
}

func (r *ChatRequest) WithMaxTokens(max int) *ChatRequest {
	r.MaxTokens = max
	return r
}

func (r *ChatRequest) WithTools(tools []Tool) *ChatRequest {
	r.Tools = tools
	return r
}

func (r *ChatRequest) WithStream() *ChatRequest {
	r.Stream = true
	return r
}

func (r *ChatRequest) WithThinking(cfg ThinkingConfig) *ChatRequest {
	if r.Extra == nil {
		r.Extra = make(map[string]any)
	}
	thinking := map[string]any{}
	if cfg.Type != "" {
		thinking["type"] = cfg.Type
	}
	if cfg.ClearHistoryThinking {
		thinking["clear_history_thinking"] = true
	}
	if cfg.preservedThinking != nil {
		thinking["preserved"] = *cfg.preservedThinking
	} else {
		thinking["preserved"] = false
	}
	r.Extra["thinking"] = thinking
	return r
}

func (r *ChatRequest) WithExtra(extra map[string]any) *ChatRequest {
	r.Extra = extra
	return r
}

func (r *ChatRequest) GetTemperature() float64 {
	if r.Temperature != nil {
		return *r.Temperature
	}
	return 0.7
}

func (r *ChatRequest) GetTopP() float64 {
	if r.TopP != nil {
		return *r.TopP
	}
	return 1.0
}

func (r *ChatRequest) HasTools() bool {
	return len(r.Tools) > 0
}

func (r *ChatRequest) Clone() *ChatRequest {
	if r == nil {
		return nil
	}
	clone := &ChatRequest{
		Model:      r.Model,
		MaxTokens:  r.MaxTokens,
		Stream:     r.Stream,
		Extra:      cloneMap(r.Extra),
	}
	if len(r.Messages) > 0 {
		clone.Messages = make([]Message, len(r.Messages))
		for i, msg := range r.Messages {
			clone.Messages[i] = *msg.Clone()
		}
	}
	if len(r.Tools) > 0 {
		clone.Tools = make([]Tool, len(r.Tools))
		for i, tool := range r.Tools {
			clone.Tools[i] = Tool{
				Name:        tool.Name,
				Description: tool.Description,
				InputSchema: cloneMap(tool.InputSchema),
				Extra:       cloneMap(tool.Extra),
			}
		}
	}
	if r.Temperature != nil {
		temp := *r.Temperature
		clone.Temperature = &temp
	}
	if r.TopP != nil {
		topP := *r.TopP
		clone.TopP = &topP
	}
	return clone
}
