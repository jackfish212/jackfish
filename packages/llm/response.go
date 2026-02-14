package llm

// ChatResponse represents a complete chat completion response from LLM.
type ChatResponse struct {
	// ID is the unique identifier for this response.
	ID string

	// Model is the model that generated the response.
	Model string

	// Message is the assistant's response message.
	Message Message

	// Usage contains token usage information.
	Usage Usage

	// Extra holds provider-specific data.
	Extra map[string]any
}

// ChatStreamChunk represents a single chunk in streaming response.
type ChatStreamChunk struct {
	// ID is the unique identifier for this response stream.
	ID string

	// Message contains partial or complete message content.
	Message PartialMessage

	// Usage contains token usage information (only in final chunk).
	Usage *Usage

	// Done indicates this is the final chunk.
	Done bool

	// Extra holds provider-specific data.
	Extra map[string]any
}

// PartialMessage represents a message during streaming.
type PartialMessage struct {
	// Role is the message role (typically "assistant").
	Role string

	// Content is the accumulated message content so far.
	Content string

	// Delta is true if this is incremental content.
	Delta bool

	// ToolCalls are the accumulated tool calls so far.
	ToolCalls []ToolCall

	// Extra holds provider-specific data.
	Extra map[string]any
}

// Usage contains token usage information from the LLM.
type Usage struct {
	// PromptTokens is the number of tokens in the prompt.
	PromptTokens int

	// CompletionTokens is the number of tokens generated.
	CompletionTokens int

	// TotalTokens is the total tokens used (prompt + completion).
	TotalTokens int

	// Extra holds provider-specific usage data (e.g., cache read/write tokens).
	Extra map[string]any
}

// Total returns the total tokens used.
func (u *Usage) Total() int {
	if u == nil {
		return 0
	}
	return u.PromptTokens + u.CompletionTokens
}

// Clone creates a deep copy of the response.
func (r *ChatResponse) Clone() *ChatResponse {
	if r == nil {
		return nil
	}
	return &ChatResponse{
		ID:      r.ID,
		Model:   r.Model,
		Message: *r.Message.Clone(),
		Usage: Usage{
			PromptTokens:     r.Usage.PromptTokens,
			CompletionTokens: r.Usage.CompletionTokens,
			TotalTokens:      r.Usage.TotalTokens,
			Extra:            cloneMap(r.Usage.Extra),
		},
		Extra: cloneMap(r.Extra),
	}
}

// Clone creates a deep copy of the stream chunk.
func (c *ChatStreamChunk) Clone() *ChatStreamChunk {
	if c == nil {
		return nil
	}
	clone := &ChatStreamChunk{
		ID:    c.ID,
		Done:  c.Done,
		Extra: cloneMap(c.Extra),
	}
	// Clone PartialMessage
	clone.Message = PartialMessage{
		Role:    c.Message.Role,
		Content: c.Message.Content,
		Delta:   c.Message.Delta,
		Extra:   cloneMap(c.Message.Extra),
	}
	if len(c.Message.ToolCalls) > 0 {
		clone.Message.ToolCalls = make([]ToolCall, len(c.Message.ToolCalls))
		for i, tc := range c.Message.ToolCalls {
			clone.Message.ToolCalls[i] = ToolCall{
				ID:    tc.ID,
				Name:  tc.Name,
				Args:  cloneMap(tc.Args),
				Extra: cloneMap(tc.Extra),
			}
		}
	}
	// Clone Usage if present
	if c.Usage != nil {
		clone.Usage = &Usage{
			PromptTokens:     c.Usage.PromptTokens,
			CompletionTokens: c.Usage.CompletionTokens,
			TotalTokens:      c.Usage.TotalTokens,
			Extra:            cloneMap(c.Usage.Extra),
		}
	}
	return clone
}

// IsFinal returns true if this is the final chunk in the stream.
func (c *ChatStreamChunk) IsFinal() bool {
	if c == nil {
		return false
	}
	return c.Done
}

// HasContent returns true if this chunk contains message content.
func (p *PartialMessage) HasContent() bool {
	if p == nil {
		return false
	}
	return p.Content != ""
}

// HasToolCalls returns true if this chunk contains tool calls.
func (p *PartialMessage) HasToolCalls() bool {
	if p == nil {
		return false
	}
	return len(p.ToolCalls) > 0
}
