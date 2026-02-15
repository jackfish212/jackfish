# 多提供商支持

本指南展示如何在应用中切换和使用不同的 LLM 提供商。

## 支持的提供商

| 常量 | 提供商 | 默认模型 |
|------|--------|----------|
| `llm.ProviderOpenAI` | OpenAI | gpt-4o |
| `llm.ProviderAnthropic` | Anthropic | claude-3-5-sonnet-20241022 |

## 基本切换

```go
package main

import (
    "fmt"

    "github.com/jack-fish/packages/llm"
)

func main() {
    // 使用 OpenAI
    openAIClient, _ := llm.QuickClient(
        llm.ProviderOpenAI,
        "sk-openai-key",
        "gpt-4o",
    )

    // 使用 Anthropic
    anthropicClient, _ := llm.QuickClient(
        llm.ProviderAnthropic,
        "sk-ant-api-key",
        "claude-3-5-sonnet-20241022",
    )

    // 两者使用相同的接口
    fmt.Println("OpenAI client:", openAIClient)
    fmt.Println("Anthropic client:", anthropicClient)
}
```

## 使用配置构建器

```go
// OpenAI 配置
openAICfg := llm.NewProviderConfig(llm.ProviderOpenAI, "sk-key").
    WithModel("gpt-4o").
    WithBaseURL("") // 使用默认 URL

// Anthropic 配置
anthropicCfg := llm.NewProviderConfig(llm.ProviderAnthropic, "sk-key").
    WithModel("claude-3-5-sonnet-20241022")

// 自定义端点（用于代理或兼容 API）
customCfg := llm.NewProviderConfig(llm.ProviderOpenAI, "sk-key").
    WithModel("gpt-4o").
    WithBaseURL("https://api.openai.com/v1") // 可自定义

// 创建客户端
client, err := llm.CreateClient(openAICfg)
```

## 添加自定义 HTTP 客户端

```go
// 自定义 HTTP 客户端（添加超时、代理等）
httpClient := &http.Client{
    Timeout: 60 * time.Second,
    Transport: &http.Transport{
        Proxy: http.ProxyFromEnvironment,
    },
}

config := llm.NewProviderConfig(llm.ProviderOpenAI, "sk-key").
    WithModel("gpt-4o").
    WithHTTPClient(httpClient)

client, err := llm.CreateClient(config)
```

## 动态提供商切换

```go
type LLMService struct {
    clients map[string]llm.Client
}

func NewLLMService() *LLMService {
    return &LLMService{
        clients: make(map[string]llm.Client),
    }
}

func (s *LLMService) RegisterClient(provider, apiKey, model string) error {
    config := llm.NewProviderConfig(provider, apiKey).
        WithModel(model)

    client, err := llm.CreateClient(config)
    if err != nil {
        return err
    }

    s.clients[provider] = client
    return nil
}

func (s *LLMService) Chat(provider string, messages []llm.Message) (*llm.ChatResponse, error) {
    client, ok := s.clients[provider]
    if !ok {
        return nil, fmt.Errorf("provider %s not registered", provider)
    }

    req := llm.NewChatRequest("", messages) // 模型在客户端配置中指定
    return client.Chat(context.Background(), req)
}

// 使用示例
func main() {
    svc := NewLLMService()

    svc.RegisterClient(llm.ProviderOpenAI, "sk-openai-key", "gpt-4o")
    svc.RegisterClient(llm.ProviderAnthropic, "sk-ant-key", "claude-3-5-sonnet-20241022")

    // 切换使用不同提供商
    resp1, _ := svc.Chat(llm.ProviderOpenAI, messages)
    resp2, _ := svc.Chat(llm.ProviderAnthropic, messages)
}
```

## 从环境变量或配置文件加载

```go
import (
    "os"
    "encoding/json"
)

func LoadConfigFromEnv() *llm.ProviderConfig {
    provider := os.Getenv("LLM_PROVIDER") // openai 或 anthropic
    apiKey := os.Getenv("LLM_API_KEY")
    model := os.Getenv("LLM_MODEL")

    return llm.NewProviderConfig(provider, apiKey).
        WithModel(model)
}

func LoadConfigFromJSON(jsonStr string) (*llm.ProviderConfig, error) {
    return llm.ProviderConfigFromJSON(jsonStr)
}

// JSON 配置示例:
// {
//   "provider": "openai",
//   "api_key": "sk-xxx",
//   "model": "gpt-4o",
//   "base_url": ""
// }
```

## 注册自定义提供商

如果你需要支持其他 LLM 提供商，可以实现 `llm.Provider` 接口：

```go
type MyProvider struct{}

func (p *MyProvider) Name() string {
    return "my-provider"
}

func (p *MyProvider) Client(config *llm.ProviderConfig) (llm.Client, error) {
    // 实现自定义客户端
    return &MyClient{config: config}, nil
}

func (p *MyProvider) Validate(config *llm.ProviderConfig) error {
    if config.APIKey == "" {
        return llm.ErrInvalidConfig
    }
    return nil
}

// 注册提供商
llm.MustRegister(&MyProvider{})
```

## 注意事项

1. **模型名称**: 不同提供商的模型名称不同，需根据提供商选择正确模型
2. **API 差异**: 部分功能（如工具调用、流式）在不同提供商间可能有细微差异
3. **错误处理**: 某些错误可能是提供商特定的，可通过 `Extra` 字段获取
