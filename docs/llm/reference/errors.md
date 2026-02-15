# 错误处理

`packages/llm` 定义了标准化的错误类型，便于调用方统一处理。

## 预定义错误

```go
var (
    // ErrInvalidProvider - 无效的提供商名称
    // 当使用未注册或不存在的提供商时返回
    ErrInvalidProvider = errors.New("llm: invalid provider")

    // ErrInvalidConfig - 配置无效
    // 当 ProviderConfig 缺少必要字段（如 API Key）时返回
    ErrInvalidConfig = errors.New("llm: invalid configuration")

    // ErrInvalidRequest - 请求无效
    // 当 ChatRequest 格式不正确或缺少必要字段时返回
    ErrInvalidRequest = errors.New("llm: invalid request")

    // ErrAuthentication - 认证失败
    // 当 API Key 无效或过期时返回
    ErrAuthentication = errors.New("llm: authentication failed")

    // ErrRateLimited - 请求限流
    // 当 API 调用超出速率限制时返回
    ErrRateLimited = errors.New("llm: rate limited")

    // ErrContextTooLong - 上下文过长
    // 当消息总长度超过模型上下文窗口限制时返回
    ErrContextTooLong = errors.New("llm: context too long")

    // ErrNotSupported - 操作不支持
    // 当使用提供商不支持的功能时返回
    ErrNotSupported = errors.New("llm: operation not supported")

    // ErrStreamNotSupported - 流式不支持
    // 当提供商不支持流式响应时返回
    ErrStreamNotSupported = errors.New("llm: streaming not supported")
)
```

## 错误处理示例

### 基本错误处理

```go
resp, err := client.Chat(ctx, req)
if err != nil {
    switch {
    case errors.Is(err, llm.ErrInvalidProvider):
        fmt.Println("无效的提供商")
    case errors.Is(err, llm.ErrInvalidConfig):
        fmt.Println("请检查 API Key 和配置")
    case errors.Is(err, llm.ErrAuthentication):
        fmt.Println("认证失败，请检查 API Key")
    case errors.Is(err, llm.ErrRateLimited):
        fmt.Println("请求过于频繁，请稍后重试")
    case errors.Is(err, llm.ErrContextTooLong):
        fmt.Println("消息过长，请缩短对话或使用更大的模型")
    default:
        fmt.Printf("未知错误: %v\n", err)
    }
    return
}
```

### 详细错误信息

某些错误可能包含更多上下文信息：

```go
resp, err := client.Chat(ctx, req)
if err != nil {
    // 检查错误链
    var target *llm.Error
    if errors.As(err, &target) {
        fmt.Printf("错误码: %d\n", target.Code)
        fmt.Printf("错误信息: %s\n", target.Msg)
    }
}
```

## 错误来源

错误可能来自两个层面：

### 1. 包级别错误

在创建客户端或请求时验证失败：

```go
// 提供商未注册
client, err := llm.CreateClient(config)
// err: ErrInvalidProvider

// 配置无效
config := llm.NewProviderConfig(llm.ProviderOpenAI, "")
// Validate() 可能返回 ErrInvalidConfig
```

### 2. 提供商级别错误

API 调用返回的错误：

```go
resp, err := client.Chat(ctx, req)
// 可能返回:
// - ErrAuthentication (401)
// - ErrRateLimited (429)
// - ErrContextTooLong (400, context too long)
// - 其他 HTTP 错误
```

## 流式错误处理

```go
stream, err := streamingClient.ChatStream(ctx, req)
if err != nil {
    // 可能在开始流式时失败
    handleError(err)
    return
}

for chunk := range stream {
    // 流过程中也可能出错
    if chunk.Extra != nil {
        if errMsg, ok := chunk.Extra["error"].(string); ok && errMsg != "" {
            fmt.Printf("流错误: %s\n", errMsg)
            break
        }
    }
    // 处理正常内容...
}
```

## 重试策略

对于可重试的错误（如限流、网络问题），可以实现重试逻辑：

```go
func withRetry(ctx context.Context, fn func() error) error {
    maxRetries := 3
    delay := time.Second

    var lastErr error
    for i := 0; i < maxRetries; i++ {
        lastErr = fn()
        if lastErr == nil {
            return nil
        }

        if !isRetryable(lastErr) {
            return lastErr
        }

        fmt.Printf("重试 %d/%d: %v\n", i+1, maxRetries, lastErr)
        time.Sleep(delay)
        delay *= 2 // 指数退避
    }

    return lastErr
}

func isRetryable(err error) bool {
    return errors.Is(err, llm.ErrRateLimited) ||
           errors.Is(err, context.DeadlineExceeded) ||
           errors.Is(err, context.Canceled)
}

// 使用
err := withRetry(ctx, func() error {
    _, err := client.Chat(ctx, req)
    return err
})
```

## 注意事项

1. **使用 errors.Is**: 推荐使用 `errors.Is()` 而非直接比较
2. **错误链**: 某些错误可能包装其他错误，使用 `errors.As()` 获取详细信息
3. **超时处理**: 设置合适的 context 超时，避免长时间等待
4. **日志记录**: 生产环境应记录错误以便调试
