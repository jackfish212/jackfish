package llm

// Role constants for message roles.
const (
	RoleSystem    = "system"
	RoleUser      = "user"
	RoleAssistant = "assistant"
	RoleTool      = "tool"
)

// Message represents a single message in the conversation.
// It supports different roles (system, user, assistant, tool) and can contain
// content, tool calls, or tool results.
type Message struct {
	// Role is the message role: system, user, assistant, or tool.
	Role string

	// Content is the text content of the message.
	Content string

	// Name is an optional identifier for the message sender.
	// For tool messages, this can be the tool name.
	Name string

	// ToolID is the ID of the tool call this message is responding to.
	// Only used for role=tool messages.
	ToolID string

	// ToolCalls are the tool/function calls made by the assistant.
	// Only used for role=assistant messages.
	ToolCalls []ToolCall

	// Extra holds provider-specific parameters.
	Extra map[string]any
}

// ToolCall represents a function/tool call made by the LLM.
type ToolCall struct {
	// ID is the unique identifier for this tool call.
	ID string

	// Name is the function/tool name being called.
	Name string

	// Args are the arguments to pass to the function.
	Args map[string]any

	// Extra holds provider-specific parameters.
	Extra map[string]any
}

// Tool represents a function/tool available to the LLM.
type Tool struct {
	// Name is the function name.
	Name string

	// Description describes what the function does.
	Description string

	// InputSchema is a JSON Schema describing the function parameters.
	InputSchema map[string]any

	// Extra holds provider-specific parameters.
	Extra map[string]any
}

// Clone creates a deep copy of the message.
func (m *Message) Clone() *Message {
	if m == nil {
		return nil
	}
	clone := &Message{
		Role:    m.Role,
		Content: m.Content,
		Name:    m.Name,
		ToolID:  m.ToolID,
		Extra:   cloneMap(m.Extra),
	}
	if len(m.ToolCalls) > 0 {
		clone.ToolCalls = make([]ToolCall, len(m.ToolCalls))
		for i, tc := range m.ToolCalls {
			clone.ToolCalls[i] = ToolCall{
				ID:    tc.ID,
				Name:  tc.Name,
				Args:  cloneMap(tc.Args),
				Extra: cloneMap(tc.Extra),
			}
		}
	}
	return clone
}

// cloneMap creates a shallow copy of a map.
func cloneMap(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	clone := make(map[string]any, len(m))
	for k, v := range m {
		clone[k] = v
	}
	return clone
}
