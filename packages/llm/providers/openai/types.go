package openai

import (
	"encoding/json"
)

// OpenAI API types for chat completions.

// chatCompletionRequest represents an OpenAI chat completion request.
type chatCompletionRequest struct {
	Model       string          `json:"model"`
	Messages    []openAIMessage `json:"messages"`
	MaxTokens   int             `json:"max_tokens,omitempty"`
	Temperature float64          `json:"temperature,omitempty"`
	TopP        float64          `json:"top_p,omitempty"`
	Tools       []openAITool     `json:"tools,omitempty"`
	Stream      bool             `json:"stream,omitempty"`
}

// openAIMessage represents an OpenAI message.
type openAIMessage struct {
	Role       string             `json:"role"`
	Content    string             `json:"content,omitempty"`
	Name       *string            `json:"name,omitempty"`
	ToolCalls  []openAIToolCall   `json:"tool_calls,omitempty"`
	ToolCallID *string            `json:"tool_call_id,omitempty"`
}

// openAITool represents an OpenAI tool/function definition.
type openAITool struct {
	Type     string        `json:"type"`
	Function openAIFunction `json:"function"`
}

// openAIFunction represents an OpenAI function.
// Arguments can be either a map[string]any (OpenAI standard) or a JSON string (GLM format).
type openAIFunction struct {
	Name       string         `json:"name"`
	Arguments  map[string]any `json:"-"` // Custom unmarshal
	Parameters map[string]any `json:"parameters,omitempty"`
	Description string        `json:"description,omitempty"`
}

// UnmarshalJSON implements custom JSON unmarshaling for openAIFunction.
// This handles both OpenAI standard format (arguments as object) and GLM format (arguments as string).
func (f *openAIFunction) UnmarshalJSON(data []byte) error {
	// Define the raw JSON structure
	type Alias openAIFunction
	aux := &struct {
		Arguments interface{} `json:"arguments"`
		*Alias
	}{
		Alias: (*Alias)(f),
	}

	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}

	// Initialize Arguments if nil
	if f.Arguments == nil {
		f.Arguments = make(map[string]any)
	}

	// Handle arguments based on its type
	switch v := aux.Arguments.(type) {
	case map[string]any:
		f.Arguments = v
	case string:
		// GLM returns arguments as a JSON string
		if v == "" {
			f.Arguments = make(map[string]any)
		} else if err := json.Unmarshal([]byte(v), &f.Arguments); err != nil {
			// If parsing fails, create an empty map
			f.Arguments = make(map[string]any)
		}
	case nil:
		f.Arguments = make(map[string]any)
	default:
		f.Arguments = make(map[string]any)
	}

	return nil
}

// MarshalJSON implements custom JSON marshaling for openAIFunction.
// Marshals arguments as a JSON string (required by OpenAI/GLM API for tool calls).
func (f *openAIFunction) MarshalJSON() ([]byte, error) {
	type Alias openAIFunction

	// Serialize Arguments as a JSON string (API requirement for tool calls)
	var argsStr string
	if len(f.Arguments) > 0 {
		argsBytes, err := json.Marshal(f.Arguments)
		if err != nil {
			return nil, err
		}
		argsStr = string(argsBytes)
	}

	return json.Marshal(&struct {
		Arguments string `json:"arguments,omitempty"`
		*Alias
	}{
		Arguments: argsStr,
		Alias:     (*Alias)(f),
	})
}

// openAIToolCall represents an OpenAI tool call.
type openAIToolCall struct {
	ID       string        `json:"id"`
	Type     string        `json:"type"`
	Function openAIFunction `json:"function"`
}

// chatCompletionResponse represents an OpenAI chat completion response.
type chatCompletionResponse struct {
	ID                string                       `json:"id"`
	Object             string                       `json:"object"`
	Created            int64                        `json:"created"`
	Model              string                       `json:"model"`
	Choices            []chatCompletionChoice      `json:"choices"`
	Usage              chatCompletionUsage         `json:"usage"`
	SystemFingerprint  string                       `json:"system_fingerprint,omitempty"`
}

// chatCompletionChoice represents a choice in the response.
type chatCompletionChoice struct {
	Index        int              `json:"index"`
	Message      openAIMessage    `json:"message"`
	FinishReason string           `json:"finish_reason"`
	Delta        *openAIMessage `json:"delta,omitempty"`
}

// chatCompletionUsage represents token usage.
type chatCompletionUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// streamChunk represents a streaming response chunk.
type streamChunk struct {
	ID      string                `json:"id"`
	Object  string                `json:"object"`
	Created int64                 `json:"created"`
	Model   string                `json:"model"`
	Choices []streamChunkChoice   `json:"choices"`
	Usage   chatCompletionUsage `json:"usage,omitempty"`
}

// streamChunkChoice represents a choice in a streaming chunk.
type streamChunkChoice struct {
	Index        int              `json:"index"`
	Delta        openAIMessage    `json:"delta"`
	FinishReason string           `json:"finish_reason,omitempty"`
}

// errorResponse represents an OpenAI error response.
type errorResponse struct {
	Error openAIError `json:"error"`
}

// openAIError represents an OpenAI error.
type openAIError struct {
	Message string `json:"message"`
	Type    string `json:"type"`
	Code    string `json:"code"`
}
