# 消息与角色

本文档解释 LLM 包中的消息类型和角色系统。

## 消息角色

消息通过 `Role` 字段标识发送者身份：

| 常量 | 值 | 说明 |
|------|-----|------|
| `RoleSystem` | "system" | 系统提示，定义 AI 行为 |
| `RoleUser` | "user" | 用户消息 |
| `RoleAssistant` | "assistant" | AI 回复 |
| `RoleTool` | "tool" | 工具调用结果 |

## 角色详解

### System 消息

系统消息设置 AI 的行为和约束：

```go
messages := []llm.Message{
    {Role: llm.RoleSystem, Content: "你是一个专业的技术作家，用简洁清晰的语言解释概念。"},
    {Role: llm.RoleUser, Content: "什么是 Go 语言？"},
}
```

最佳实践：
- 放在消息数组的第一位
- 清晰、具体地描述 AI 角色
- 避免过长，可能被忽略

### User 消息

用户输入是对话的核心：

```go
{Role: llm.RoleUser, Content: "请解释什么是回调函数"}
```

### Assistant 消息

助手消息用于：
1. 存储历史回复
2. 手动插入预设回复

```go
// 用于多轮对话
messages := []llm.Message{
    {Role: llm.RoleUser, Content: "什么是递归？"},
    {Role: llm.RoleAssistant, Content: "递归是指..."},
    {Role: llm.RoleUser, Content: "能举个例子吗？"},
}
```

### Tool 消息

工具消息返回函数执行结果：

```go
messages = append(messages,
    // 之前的对话...
    llm.Message{
        Role:    llm.RoleTool,
        ToolID:  toolCall.ID,           // 对应工具调用 ID
        Content: `{"temperature": 25}`, // 工具返回的结果
    },
)
```

## 消息结构

```go
type Message struct {
    Role string       // 消息角色

    Content string    // 文本内容

    Name string       // 可选的发送者名称
                      // - 对于 tool 角色：可表示工具名称

    ToolID string     // 工具消息专用
                      // - 指定回复哪个工具调用

    ToolCalls []ToolCall  // 助手消息专用
                         // - LLM 发起的函数调用请求

    Extra map[string]any // 提供商特定参数
}
```

## 工具调用

### ToolCall 结构

```go
type ToolCall struct {
    ID   string         // 唯一标识符
    Name string         // 函数名称
    Args map[string]any // 函数参数
    Extra map[string]any // 提供商特定参数
}
```

### Tool 定义

```go
type Tool struct {
    Name        string            // 函数名称
    Description string            // 函数描述（LLM 据此理解用途）
    InputSchema map[string]any    // JSON Schema 格式的参数定义
    Extra       map[string]any    // 提供商特定参数
}
```

### 工具定义示例

```go
tools := []llm.Tool{
    {
        Name: "get_order_status",
        Description: "查询订单状态",
        InputSchema: map[string]any{
            "type": "object",
            "properties": map[string]any{
                "order_id": map[string]any{
                    "type":        "string",
                    "description": "订单号",
                },
            },
            "required": []string{"order_id"},
        },
    },
}
```

## 消息构建器

包提供了便捷的消息构建方式：

```go
// 基础消息
msg := llm.Message{
    Role:    llm.RoleUser,
    Content: "你好",
}

// 工具结果消息
toolMsg := llm.Message{
    Role:    llm.RoleTool,
    ToolID:  "call_abc123",
    Content: `{"result": "success"}`,
}

// 带工具调用的助手消息
assistantMsg := llm.Message{
    Role: llm.RoleAssistant,
    ToolCalls: []llm.ToolCall{
        {
            ID:   "call_abc123",
            Name: "get_weather",
            Args: map[string]any{
                "city": "北京",
            },
        },
    },
}
```

## 多轮对话示例

```go
func buildConversation() []llm.Message {
    messages := []llm.Message{
        // 1. 系统提示
        {Role: llm.RoleSystem, Content: "你是一个有帮助的助手。"},

        // 2. 第一轮用户提问
        {Role: llm.RoleUser, Content: "Python 和 Go 有什么区别？"},

        // 3. AI 回复
        {Role: llm.RoleAssistant, Content: "Python 和 Go 是两种不同的编程语言..."},

        // 4. 追问
        {Role: llm.RoleUser, Content: "哪个更适合后端开发？"},

        // 5. 如果有工具调用，还需要添加工具结果
        // {Role: llm.RoleTool, ToolID: "...", Content: "..."},
    }
    return messages
}
```

## 注意事项

1. **消息顺序**: 保持消息按时间顺序排列
2. **角色一致性**: 使用常量（如 `llm.RoleUser`）而非硬编码字符串
3. **工具结果**: 工具消息必须在对应工具调用之后
4. **内容格式**: 工具返回内容建议使用 JSON 字符串，方便 LLM 解析
