# 使用工具调用

本指南展示如何让 LLM 调用你定义的函数（Function Calling），实现更强大的 AI 交互能力。

## 背景

工具调用允许 LLM 在回复中请求执行特定函数，并返回结果供其参考。这常用于：
- 查询数据库
- 调用外部 API
- 执行计算
- 访问文件系统

## 定义工具

首先，定义 LLM 可以调用的工具：

```go
// 定义工具
tools := []llm.Tool{
    {
        Name:        "get_weather",
        Description: "获取指定城市的天气信息",
        InputSchema: map[string]any{
            "type": "object",
            "properties": map[string]any{
                "city": map[string]any{
                    "type":        "string",
                    "description": "城市名称",
                },
            },
            "required": []string{"city"},
        },
    },
    {
        Name:        "calculate",
        Description: "执行数学计算",
        InputSchema: map[string]any{
            "type": "object",
            "properties": map[string]any{
                "expression": map[string]any{
                    "type":        "string",
                    "description": "数学表达式，如 2+3*4",
                },
            },
            "required": []string{"expression"},
        },
    },
}
```

## 实现工具处理函数

```go
func handleToolCall(toolCall llm.ToolCall) string {
    switch toolCall.Name {
    case "get_weather":
        city := toolCall.Args["city"].(string)
        // 实际项目中调用天气 API
        return fmt.Sprintf(`{"city": "%s", "weather": "晴", "temp": 25}`, city)

    case "calculate":
        expr := toolCall.Args["expression"].(string)
        // 实际项目中解析并计算表达式
        result := evalExpression(expr) // 自定义函数
        return fmt.Sprintf(`{"result": %s}`, result)

    default:
        return `{"error": "unknown tool"}`
    }
}

func evalExpression(expr string) string {
    // 简化实现，实际应使用安全的表达式解析库
    return "0"
}
```

## 完整示例：单轮工具调用

```go
package main

import (
    "context"
    "fmt"

    "github.com/jack-fish/packages/llm"
)

func main() {
    client, err := llm.QuickClient(
        llm.ProviderOpenAI,
        "sk-your-api-key",
        "gpt-4o",
    )
    if err != nil {
        panic(err)
    }

    // 1. 定义工具
    tools := []llm.Tool{
        {
            Name:        "get_weather",
            Description: "获取指定城市的天气信息",
            InputSchema: map[string]any{
                "type": "object",
                "properties": map[string]any{
                    "city": map[string]any{
                        "type":        "string",
                        "description": "城市名称",
                    },
                },
                "required": []string{"city"},
            },
        },
    }

    // 2. 发送带工具的请求
    messages := []llm.Message{
        {Role: llm.RoleUser, Content: "北京今天天气怎么样？"},
    }

    req := llm.NewChatRequest("gpt-4o", messages).
        WithTools(tools)

    resp, err := client.Chat(context.Background(), req)
    if err != nil {
        panic(err)
    }

    // 3. 检查是否有工具调用
    if len(resp.Message.ToolCalls) > 0 {
        fmt.Println("LLM 请求调用工具:", resp.Message.ToolCalls[0].Name)

        // 4. 执行工具并返回结果
        toolResult := handleToolCall(resp.Message.ToolCalls[0])

        // 5. 将工具结果添加到对话
        messages = append(messages, resp.Message)
        messages = append(messages, llm.Message{
            Role:    llm.RoleTool,
            ToolID:  resp.Message.ToolCalls[0].ID,
            Content: toolResult,
        })

        // 6. 再次请求，让 LLM 基于工具结果生成最终回复
        req2 := llm.NewChatRequest("gpt-4o", messages).
            WithTools(tools)

        resp2, err := client.Chat(context.Background(), req2)
        if err != nil {
            panic(err)
        }

        fmt.Println("最终回复:", resp2.Message.Content)
    } else {
        fmt.Println("回复:", resp.Message.Content)
    }
}

func handleToolCall(toolCall llm.ToolCall) string {
    if toolCall.Name == "get_weather" {
        city := toolCall.Args["city"].(string)
        return fmt.Sprintf(`{"city": "%s", "weather": "晴", "temperature": 25}`, city)
    }
    return `{"error": "unknown tool"}`
}
```

## 关键点

| 概念 | 说明 |
|------|------|
| `Tool` | 定义函数名称、描述和参数 schema |
| `ToolCall` | LLM 发起的函数调用请求 |
| `RoleTool` | 工具结果消息的角色 |

## 注意事项

1. **Schema 定义**: 使用 JSON Schema 定义工具参数，确保 LLM 正确理解参数格式
2. **工具结果格式**: 返回 JSON 字符串，让 LLM 更容易解析
3. **循环处理**: 对于复杂场景，可能需要多轮工具调用循环
