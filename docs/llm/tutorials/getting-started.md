# 快速开始

本教程将帮助你快速上手 `packages/llm`，在 5 分钟内实现与 LLM 的基本对话。

## 目标

- 创建 LLM 客户端
- 发送简单的对话请求
- 处理响应

## 前置条件

- Go 1.21 或更高版本
- OpenAI 或 Anthropic API Key

## 步骤

### 1. 导入包

```go
import (
    "context"
    "fmt"

    "github.com/jack-fish/packages/llm"
)
```

### 2. 创建客户端

使用 `QuickClient` 函数快速创建客户端：

```go
func main() {
    // 方式一：使用 QuickClient 快速创建
    client, err := llm.QuickClient(
        llm.ProviderOpenAI,    // 提供商: openai 或 anthropic
        "sk-your-api-key",     // 你的 API Key
        "gpt-4o",              // 模型名称
    )
    if err != nil {
        panic(err)
    }

    // 方式二：使用配置构建器（更灵活）
    config := llm.NewProviderConfig(llm.ProviderOpenAI, "sk-your-api-key").
        WithModel("gpt-4o").
        WithBaseURL("") // 使用默认 URL，或指定自定义端点

    client, err := llm.CreateClient(config)
    if err != nil {
        panic(err)
    }
}
```

### 3. 构建请求

```go
// 创建聊天请求
messages := []llm.Message{
    {Role: llm.RoleSystem, Content: "你是一个有帮助的助手。"},
    {Role: llm.RoleUser, Content: "请介绍一下你自己。"},
}

req := llm.NewChatRequest("gpt-4o", messages).
    WithTemperature(0.7)  // 可选：设置温度参数
```

### 4. 发送请求并处理响应

```go
func main() {
    ctx := context.Background()

    resp, err := client.Chat(ctx, req)
    if err != nil {
        panic(err)
    }

    // 打印回复内容
    fmt.Println(resp.Message.Content)

    // 查看 token 使用量
    fmt.Printf("使用 tokens: %d\n", resp.Usage.Total())
}
```

### 5. 完整示例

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

    messages := []llm.Message{
        {Role: llm.RoleUser, Content: "用一句话介绍 Go 语言。"},
    }

    req := llm.NewChatRequest("gpt-4o", messages)

    resp, err := client.Chat(context.Background(), req)
    if err != nil {
        panic(err)
    }

    fmt.Println(resp.Message.Content)
}
```

## 下一步

- [使用工具调用](./chat-with-tools.md) - 让 LLM 调用自定义函数
- [流式响应](./streaming.md) - 处理实时输出
- [架构设计](../explanation/architecture.md) - 深入了解内部设计
