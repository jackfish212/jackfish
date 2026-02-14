# llm

统一的 LLM (大语言模型) 客户端接口，支持多个 Provider（OpenAI、Anthropic 等）。

## 功能特性

- **统一接口**: 通过 `Client` 接口与不同的 LLM Provider 交互
- **多 Provider 支持**: 内置 OpenAI 和 Anthropic 实现，易于扩展
- **流式响应**: 支持 SSE 流式输出
- **工具调用**: 支持 Function/Tool Calling
- **动态参数**: 通过 `Extra` 字段支持 Provider 特定参数
- **TDD 开发**: 完整的测试覆盖

## 安装

```bash
go get jack-fish/llm
go get jack-fish/llm/providers/openai
go get jack-fish/llm/providers/anthropic
```

## 快速开始

### 基础用法

```go
package main

import (
    "context"
    "fmt"
    "jack-fish/llm"
    "jack-fish/llm/providers/openai"
)

func main() {
    // 创建客户端
    config := llm.NewProviderConfig(llm.ProviderOpenAI, "sk-your-api-key").
        WithModel("gpt-4")
    client, err := openai.New(config)
    if err != nil {
        panic(err)
    }

    // 创建请求
    req := llm.NewChatRequest("gpt-4", []llm.Message{
        {Role: llm.RoleUser, Content: "Hello!"},
    })

    // 发送请求
    resp, err := client.Chat(context.Background(), req)
    if err != nil {
        panic(err)
    }

    fmt.Println(resp.Message.Content)
    fmt.Printf("Tokens: %d\n", resp.Usage.TotalTokens)
}
```

### 使用 Anthropic Claude

```go
import "jack-fish/llm/providers/anthropic"

config := llm.NewProviderConfig(llm.ProviderAnthropic, "sk-ant-your-api-key")
client, err := anthropic.New(config)

req := llm.NewChatRequest("claude-3-opus-20240229", []llm.Message{
    {Role: llm.RoleSystem, Content: "You are a helpful assistant."},
    {Role: llm.RoleUser, Content: "Explain quantum computing"},
})

resp, err := client.Chat(context.Background(), req)
```

### 流式响应

```go
// 检查是否支持流式
if streamer, ok := client.(llm.StreamingClient); ok {
    req := llm.NewChatRequest("gpt-4", messages).WithStream()
    chunkCh, err := streamer.ChatStream(ctx, req)
    if err != nil {
        panic(err)
    }

    for chunk := range chunkCh {
        fmt.Print(chunk.Message.Content)
        if chunk.IsFinal() {
            fmt.Printf("\nTotal tokens: %d\n", chunk.Usage.TotalTokens)
        }
    }
}
```

### 工具调用

```go
tools := []llm.Tool{
    {
        Name:        "get_weather",
        Description: "Get current weather",
        InputSchema: map[string]any{
            "type": "object",
            "properties": map[string]any{
                "location": map[string]any{"type": "string"},
            },
        },
    },
}

req := llm.NewChatRequest("gpt-4", messages).WithTools(tools)
resp, err := client.Chat(ctx, req)

if len(resp.Message.ToolCalls) > 0 {
    for _, tc := range resp.Message.ToolCalls {
        fmt.Printf("Tool: %s, Args: %v\n", tc.Name, tc.Args)
    }
}
```

### Provider 特定参数

```go
// OpenAI 特定参数
req := llm.NewChatRequest("gpt-4", messages).
    WithTemperature(0.8).
    WithTopP(0.9).
    WithExtra(map[string]any{
        "presence_penalty":  -0.5,
        "frequency_penalty": 0.5,
        "seed": 42,
    })

// Anthropic 特定参数
config := llm.NewProviderConfig(llm.ProviderAnthropic, apiKey).
    WithExtra(map[string]any{
        "api_version": "2023-06-01",
    })
```

### 使用 Provider Registry

```go
import (
    "jack-fish/llm"
    "jack-fish/llm/providers/openai"
    "jack-fish/llm/providers/anthropic"
)

// 注册 providers
llm.RegisterProvider(&openai.Provider{})
llm.RegisterProvider(&anthropic.Provider{})

// 快速创建客户端
client, err := llm.QuickClient(llm.ProviderOpenAI, apiKey, model)
```

### 不同 Agent 使用不同模型

```go
type Agent struct {
    Name  string
    LLM   llm.Client
    Model string
}

coderAgent := Agent{
    Name:  "coder",
    LLM:   openaiClient,
    Model: "gpt-4",
}

writerAgent := Agent{
    Name:  "writer",
    LLM:   anthropicClient,
    Model: "claude-3-opus-20240229",
}
```

## 接口定义

### Client

```go
type Client interface {
    Chat(ctx context.Context, req *ChatRequest) (*ChatResponse, error)
}

type StreamingClient interface {
    Client
    ChatStream(ctx context.Context, req *ChatRequest) (<-chan ChatStreamChunk, error)
}
```

### Message

```go
type Message struct {
    Role      string         // system, user, assistant, tool
    Content   string
    Name      string
    ToolID    string
    ToolCalls []ToolCall
    Extra     map[string]any
}
```

### Response

```go
type ChatResponse struct {
    ID      string
    Model   string
    Message Message
    Usage   Usage
    Extra   map[string]any
}

type Usage struct {
    PromptTokens     int
    CompletionTokens int
    TotalTokens      int
    Extra           map[string]any
}
```

## 运行测试

```bash
# 运行所有测试
go test ./packages/llm/...

# 运行特定 provider 测试
go test ./packages/llm/providers/openai/...
go test ./packages/llm/providers/anthropic/...
```

## 设计原则

1. **统一接口**: 所有 Provider 实现相同的 `Client` 接口
2. **能力检测**: 通过类型断言检测可选能力（如 StreamingClient）
3. **动态参数**: `Extra map[string]any` 支持 Provider 特定参数
4. **TDD 开发**: 先写测试，再写实现

## 扩展新的 Provider

实现 `llm.Provider` 接口：

```go
type Provider interface {
    Name() string
    Client(config *llm.ProviderConfig) (llm.Client, error)
    Validate(config *llm.ProviderConfig) error
}
```

然后注册到全局 registry：

```go
llm.RegisterProvider(&MyCustomProvider{})
```

## License

MIT
