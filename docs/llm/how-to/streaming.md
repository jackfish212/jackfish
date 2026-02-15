# 流式响应

本指南展示如何处理 LLM 的流式响应，实现实时输出效果。

## 背景

流式响应（Streaming）允许 LLM 在生成完整回复前逐步返回内容，类似于打字机效果。这对于：
- 实时展示 AI 回复
- 减少用户等待感知时间
- 长文本输出场景

## 基本用法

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

    // 确认客户端支持流式
    streamingClient, ok := client.(llm.StreamingClient)
    if !ok {
        fmt.Println("当前提供商不支持流式响应")
        return
    }

    messages := []llm.Message{
        {Role: llm.RoleUser, Content: "写一首关于春天的诗"},
    }

    req := llm.NewChatRequest("gpt-4o", messages).
        WithStream()  // 启用流式模式

    // 获取流式响应通道
    stream, err := streamingClient.ChatStream(context.Background(), req)
    if err != nil {
        panic(err)
    }

    // 逐个处理流块
    for chunk := range stream {
        if chunk.Message.HasContent() {
            fmt.Print(chunk.Message.Content)
        }

        // 最终块包含使用统计
        if chunk.Done && chunk.Usage != nil {
            fmt.Printf("\n\n[Tokens: %d]\n", chunk.Usage.Total())
        }
    }
}
```

## 流式数据结构

流式响应返回 `ChatStreamChunk`，包含以下字段：

| 字段 | 说明 |
|------|------|
| `ID` | 流标识符 |
| `Message` | 部分消息内容 |
| `Message.Content` | 累积的文本内容 |
| `Message.Delta` | 是否为增量内容 |
| `Message.ToolCalls` | 累积的工具调用 |
| `Usage` | token 使用量（仅最终块） |
| `Done` | 是否为最终块 |

## 处理工具调用的流式响应

```go
func handleStreamingWithTools(client llm.Client) {
    streamingClient := client.(llm.StreamingClient)

    tools := []llm.Tool{
        {
            Name:        "search",
            Description: "搜索信息",
            InputSchema: map[string]any{
                "type": "object",
                "properties": map[string]any{
                    "query": map[string]any{
                        "type":        "string",
                        "description": "搜索关键词",
                    },
                },
                "required": []string{"query"},
            },
        },
    }

    messages := []llm.Message{
        {Role: llm.RoleUser, Content: "搜索 Go 语言的最新版本"},
    }

    req := llm.NewChatRequest("gpt-4o", messages).
        WithTools(tools).
        WithStream()

    stream, err := streamingClient.ChatStream(context.Background(), req)
    if err != nil {
        panic(err)
    }

    var accumulatedContent string
    var toolCalls []llm.ToolCall

    for chunk := range stream {
        // 累积文本内容
        if chunk.Message.HasContent() {
            accumulatedContent += chunk.Message.Content
            fmt.Print(chunk.Message.Content)
        }

        // 累积工具调用
        if chunk.Message.HasToolCalls() {
            toolCalls = append(toolCalls, chunk.Message.ToolCalls...)
        }

        // 处理最终块
        if chunk.Done {
            if len(toolCalls) > 0 {
                fmt.Println("\n\n发现工具调用请求")
                handleToolCalls(toolCalls, messages, client)
            }
        }
    }
}

func handleToolCalls(toolCalls []llm.ToolCall, messages []llm.Message, client llm.Client) {
    // 处理工具调用...
}
```

## 取消流式请求

使用 context 取消流式请求：

```go
ctx, cancel := context.WithCancel(context.Background())

// 在另一个 goroutine 中可以调用 cancel() 取消请求
go func() {
    // 模拟超时或其他取消条件
    time.Sleep(5 * time.Second)
    cancel()
}()

stream, err := streamingClient.ChatStream(ctx, req)
if err != nil {
    // 可能收到 context.Canceled 错误
    return
}

for chunk := range stream {
    // 处理...
}
```

## 注意事项

1. **类型断言**: 使用 `StreamingClient` 接口检查提供商是否支持流式
2. **增量内容**: `Message.Delta` 标识内容是否为增量，部分提供商可能返回完整内容
3. **资源清理**: 确保正确处理通道关闭，避免 goroutine 泄漏
4. **错误处理**: 流可能中途出错，需要妥善处理
