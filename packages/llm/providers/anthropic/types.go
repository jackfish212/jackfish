package anthropic

import "encoding/json"

// Anthropic API types for messages.

// messageRequest represents an Anthropic message request.
type messageRequest struct {
	Model       string              `json:"model"`
	Messages    []anthropicMessage `json:"messages"`
	System      string              `json:"system,omitempty"`
	MaxTokens   int                 `json:"max_tokens"`
	Temperature float64             `json:"temperature,omitempty"`
	TopP        float64             `json:"top_p,omitempty"`
	Stream      bool                `json:"stream,omitempty"`
	Tools       []anthropicTool     `json:"tools,omitempty"`
}

// anthropicMessage represents an Anthropic message.
type anthropicMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// anthropicTool represents an Anthropic tool definition.
type anthropicTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"input_schema"`
}

// messageResponse represents an Anthropic message response.
type messageResponse struct {
	ID          string            `json:"id"`
	Type        string            `json:"type"`
	Role        string            `json:"role"`
	Content     []contentBlock    `json:"content"`
	Model       string            `json:"model"`
	StopReason string            `json:"stop_reason"`
	Usage       messageUsage      `json:"usage"`
}

// contentBlock represents content in the response.
type contentBlock struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

// messageUsage represents token usage.
type messageUsage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

// streamEvent represents a streaming event.
type streamEvent struct {
	Type    string         `json:"type"`
	Message *messageInfo   `json:"message,omitempty"`
	Delta   *contentDelta `json:"delta,omitempty"`
	Usage   *messageUsage `json:"usage,omitempty"`
}

// messageInfo contains message metadata in stream start.
type messageInfo struct {
	ID    string `json:"id"`
	Model string `json:"model"`
	Type  string `json:"type"`
}

// contentDelta represents content delta in streaming.
type contentDelta struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

// errorResponse represents an Anthropic error response.
type errorResponse struct {
	Error anthropicError `json:"error"`
}

// anthropicError represents an Anthropic error.
type anthropicError struct {
	Message string `json:"message"`
	Type    string `json:"type"`
}

// UnmarshalJSON handles custom unmarshaling if needed.
func (e *anthropicError) UnmarshalJSON(b []byte) error {
	type alias anthropicError
	return json.Unmarshal(b, (*alias)(e))
}
