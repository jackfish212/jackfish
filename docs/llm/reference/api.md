# API 参考

完整的 `packages/llm` API 文档。

## 常量

### 提供商常量

```go
const (
    ProviderOpenAI    = "openai"
    ProviderAnthropic = "anthropic"
)
```

### 默认端点

```go
const (
    DefaultOpenAIBaseURL    = "https://api.openai.com/v1"
    DefaultAnthropicBaseURL = "https://api.anthropic.com/v1"
)
```

### 消息角色常量

```go
const (
    RoleSystem    = "system"
    RoleUser      = "user"
    RoleAssistant = "assistant"
    RoleTool      = "tool"
)
```

## 类型定义

### ProviderConfig

```go
type ProviderConfig struct {
    Provider   string          // 提供商名称 (openai/anthropic)
    APIKey     string          // API 密钥
    BaseURL    string          // 自定义端点（可选）
    HTTPClient *http.Client    // 自定义 HTTP 客户端（可选）
    Model      string          // 模型名称
    Extra      map[string]any  // 额外参数
}
```

### Message

```go
type Message struct {
    Role      string          // 消息角色
    Content   string          // 消息内容
    Name      string          // 可选的发送者名称
    ToolID    string          // 工具消息专用：关联的工具调用 ID
    ToolCalls []ToolCall      // 助手消息专用：工具调用列表
    Extra     map[string]any  // 提供商特定参数
}
```

### Tool

```go
type Tool struct {
    Name        string          // 函数名称
    Description string          // 函数描述
    InputSchema map[string]any  // JSON Schema 格式的参数定义
    Extra       map[string]any  // 提供商特定参数
}
```

### ToolCall

```go
type ToolCall struct {
    ID   string          // 唯一标识符
    Name string          // 函数名称
    Args map[string]any  // 函数参数
    Extra map[string]any // 提供商特定参数
}
```

### ChatRequest

```go
type ChatRequest struct {
    Model       string          // 模型名称
    Messages    []Message       // 消息列表
    MaxTokens   int             // 最大生成 token 数（默认 4096）
    Tools       []Tool          // 可用工具列表
    Stream      bool            // 是否启用流式
    Temperature *float64       // 采样温度 (0.0-2.0)
    TopP        *float64        // 核采样参数
    Extra       map[string]any  // 额外参数
}
```

### ChatResponse

```go
type ChatResponse struct {
    ID      string          // 响应 ID
    Model   string          // 使用的模型
    Message Message         // 助手回复
    Usage   Usage           // Token 使用量
    Extra   map[string]any  // 提供商特定数据
}
```

### ChatStreamChunk

```go
type ChatStreamChunk struct {
    ID      string          // 流 ID
    Message PartialMessage  // 部分消息
    Usage   *Usage          // Token 使用量（仅最终块）
    Done    bool            // 是否为最终块
    Extra   map[string]any  // 提供商特定数据
}
```

### PartialMessage

```go
type PartialMessage struct {
    Role      string          // 消息角色
    Content   string          // 累积的内容
    Delta     bool            // 是否为增量内容
    ToolCalls []ToolCall      // 累积的工具调用
    Extra     map[string]any  // 提供商特定数据
}
```

### Usage

```go
type Usage struct {
    PromptTokens     int             // 输入 token 数
    CompletionTokens int             // 输出 token 数
    TotalTokens      int             // 总 token 数
    Extra            map[string]any  // 额外使用数据
}
```

### ThinkingConfig

```go
type ThinkingConfig struct {
    Type                  string // 思考类型
    ClearHistoryThinking  bool   // 是否清除历史思考
}
```

## 函数

### 配置创建

```go
// 从 JSON 字符串创建配置
func ProviderConfigFromJSON(jsonStr string) (*ProviderConfig, error)

// 创建新配置
func NewProviderConfig(provider, apiKey string) *ProviderConfig
```

### 请求创建

```go
// 从 JSON 创建请求
func ChatRequestFromJSON(jsonStr string) (*ChatRequest, error)

// 创建新请求
func NewChatRequest(model string, messages []Message) *ChatRequest
```

### Provider 注册

```go
// 注册提供商
func RegisterProvider(p Provider)

// 注销提供商
func UnregisterProvider(name string)

// 获取提供商
func GetProvider(name string) Provider

// 列出所有提供商
func ListProviders() []string

// 创建客户端（使用默认注册表）
func CreateClient(config *ProviderConfig) (Client, error)

// 快速创建客户端
func QuickClient(provider, apiKey, model string) (Client, error)

// 安全注册（带验证）
func MustRegister(p Provider)
```

## ProviderConfig 方法

```go
// 设置模型
func (c *ProviderConfig) WithModel(model string) *ProviderConfig

// 设置自定义端点
func (c *ProviderConfig) WithBaseURL(url string) *ProviderConfig

// 设置 HTTP 客户端
func (c *ProviderConfig) WithHTTPClient(client *http.Client) *ProviderConfig

// 设置额外参数
func (c *ProviderConfig) WithExtra(extra map[string]any) *ProviderConfig

// 获取端点
func (c *ProviderConfig) GetBaseURL() string

// 获取 HTTP 客户端
func (c *ProviderConfig) GetHTTPClient() *http.Client
```

## ChatRequest 方法

```go
// 设置温度
func (r *ChatRequest) WithTemperature(temp float64) *ChatRequest

// 设置 TopP
func (r *ChatRequest) WithTopP(topP float64) *ChatRequest

// 设置最大 token 数
func (r *ChatRequest) WithMaxTokens(max int) *ChatRequest

// 设置工具
func (r *ChatRequest) WithTools(tools []Tool) *ChatRequest

// 启用流式
func (r *ChatRequest) WithStream() *ChatRequest

// 设置思考配置
func (r *ChatRequest) WithThinking(cfg ThinkingConfig) *ChatRequest

// 设置额外参数
func (r *ChatRequest) WithExtra(extra map[string]any) *ChatRequest

// 获取温度（默认值 0.7）
func (r *ChatRequest) GetTemperature() float64

// 获取 TopP（默认值 1.0）
func (r *ChatRequest) GetTopP() float64

// 检查是否有工具
func (r *ChatRequest) HasTools() bool

// 克隆请求
func (r *ChatRequest) Clone() *ChatRequest
```

## ChatResponse 方法

```go
// 克隆响应
func (r *ChatResponse) Clone() *ChatResponse
```

## ChatStreamChunk 方法

```go
// 检查是否为最终块
func (c *ChatStreamChunk) IsFinal() bool
```

## PartialMessage 方法

```go
// 检查是否有内容
func (p *PartialMessage) HasContent() bool

// 检查是否有工具调用
func (p *PartialMessage) HasToolCalls() bool
```

## Usage 方法

```go
// 获取总 token 数
func (u *Usage) Total() int
```

## Message 方法

```go
// 克隆消息
func (m *Message) Clone() *Message
```

## 接口

### Client

```go
type Client interface {
    Chat(ctx context.Context, req *ChatRequest) (*ChatResponse, error)
}
```

### StreamingClient

```go
type StreamingClient interface {
    Client
    ChatStream(ctx context.Context, req *ChatRequest) (<-chan ChatStreamChunk, error)
}
```

### Provider

```go
type Provider interface {
    Name() string
    Client(config *ProviderConfig) (Client, error)
    Validate(config *ProviderConfig) error
}
```

### ProviderRegistry

```go
type ProviderRegistry struct {
    // 创建新注册表
    func NewProviderRegistry() *ProviderRegistry

    // 注册提供商
    func (r *ProviderRegistry) Register(p Provider)

    // 注销提供商
    func (r *ProviderRegistry) Unregister(name string)

    // 获取提供商
    func (r *ProviderRegistry) Get(name string) Provider

    // 列出提供商
    func (r *ProviderRegistry) List() []string

    // 创建客户端
    func (r *ProviderRegistry) CreateClient(config *ProviderConfig) (Client, error)
}
```
