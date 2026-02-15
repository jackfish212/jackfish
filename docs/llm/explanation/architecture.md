# 架构设计

本文档解释 `packages/llm` 的内部架构和设计理念。

## 整体架构

```
┌─────────────────────────────────────────────────────────┐
│                     应用层                                │
│  (你的代码: 创建请求、处理响应)                            │
└─────────────────────┬───────────────────────────────────┘
                      │
                      ▼
┌─────────────────────────────────────────────────────────┐
│                   Client 接口                            │
│         Chat() / ChatStream()                           │
└─────────────────────┬───────────────────────────────────┘
                      │
          ┌───────────┴───────────┐
          │                       │
          ▼                       ▼
┌─────────────────┐     ┌─────────────────┐
│  OpenAI Client  │     │ Anthropic Client│
│  (实现 Client)  │     │  (实现 Client)  │
└────────┬────────┘     └────────┬────────┘
         │                        │
         └────────┬───────────────┘
                  │
                  ▼
         ┌────────────────┐
         │   HTTP 层      │
         │ (发送请求/接收) │
         └────────────────┘
```

## 核心接口

### Client 接口

```go
type Client interface {
    Chat(ctx context.Context, req *ChatRequest) (*ChatResponse, error)
}

type StreamingClient interface {
    Client
    ChatStream(ctx context.Context, req *ChatRequest) (<-chan ChatStreamChunk, error)
}
```

- **Client**: 基本聊天接口，所有提供商必须实现
- **StreamingClient**: 扩展接口，支持流式响应

### Provider 接口

```go
type Provider interface {
    Name() string              // 提供商名称
    Client(config *ProviderConfig) (Client, error)  // 创建客户端
    Validate(config *ProviderConfig) error            // 验证配置
}
```

Provider 负责创建特定提供商的 Client 实例，并验证配置有效性。

## Provider 注册机制

包内置了提供商注册表，支持运行时注册和获取：

```go
// 全局注册表
var DefaultRegistry = NewProviderRegistry()

// 注册提供商
func RegisterProvider(p Provider)

// 获取提供商
func GetProvider(name string) Provider

// 列出所有已注册的提供商
func ListProviders() []string
```

内置注册：
- OpenAI
- Anthropic

## 配置管理

`ProviderConfig` 结构包含所有连接配置：

```go
type ProviderConfig struct {
    Provider   string       // 提供商名称
    APIKey     string       // API 密钥
    BaseURL    string       // 自定义端点（可选）
    HTTPClient *http.Client // 自定义 HTTP 客户端（可选）
    Model      string       // 模型名称
    Extra      map[string]any  // 额外参数
}
```

配置支持链式调用：
```go
config := llm.NewProviderConfig("openai", "sk-key").
    WithModel("gpt-4o").
    WithBaseURL("custom-url").
    WithHTTPClient(customClient)
```

## 请求处理流程

```
应用代码
    │
    ▼
创建 ChatRequest
    │
    ▼
调用 Client.Chat()
    │
    ▼
[提供商实现]
    │
    ├── 转换请求格式
    │
    ├── 发送 HTTP 请求
    │
    ├── 处理响应
    │
    └── 转换回统一格式
    │
    ▼
返回 ChatResponse
```

## 扩展性设计

### 添加新提供商

1. 实现 `Provider` 接口
2. 实现 `Client` 接口
3. 注册到全局注册表

### 自定义 HTTP 行为

通过 `WithHTTPClient` 注入自定义 HTTP 客户端，可用于：
- 添加代理
- 设置超时
- 添加重试逻辑
- 记录日志

### Provider 特定参数

通过 `Extra` 字段传递提供商特定参数：

```go
req := llm.NewChatRequest("gpt-4o", messages).
    WithExtra(map[string]any{
        "custom_param": "value",
    })
```

## 线程安全性

- `ProviderRegistry` 使用 `sync.RWMutex` 保护，支持并发读写
- `Client` 实现通常也是线程安全的（无共享状态）

## 错误处理策略定义了

包标准错误类型，便于调用方统一处理：

```go
var (
    ErrInvalidProvider   // 无效提供商
    ErrInvalidConfig    // 配置无效
    ErrInvalidRequest   // 请求无效
    ErrAuthentication   // 认证失败
    ErrRateLimited      // 限流
    ErrContextTooLong   // 上下文过长
    ErrNotSupported    // 不支持的操作
)
```

提供商实现可以将底层错误转换为这些标准错误。
