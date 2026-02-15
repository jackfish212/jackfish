# 错误处理

VOS 定义了标准化的错误类型，便于调用方统一处理。

## 预定义错误

```go
var (
    ErrNotFound        = errors.New("vos: not found")
    ErrNotExecutable   = errors.New("vos: not executable")
    ErrNotReadable     = errors.New("vos: permission denied: not readable")
    ErrNotWritable     = errors.New("vos: permission denied: not writable")
    ErrIsDir           = errors.New("vos: is a directory")
    ErrNotDir          = errors.New("vos: not a directory")
    ErrAlreadyMounted  = errors.New("vos: path already mounted")
    ErrNotSupported    = errors.New("vos: operation not supported")
)
```

## 错误说明

| 错误 | 场景 |
|------|------|
| ErrNotFound | 路径或挂载点不存在 |
| ErrNotReadable | Provider 不实现 Readable 或无读权限 |
| ErrNotWritable | Provider 不实现 Writable 或无写权限 |
| ErrNotExecutable | Provider 不实现 Executable 或无执行权限 |
| ErrIsDir | 期望文件但路径是目录 |
| ErrNotDir | 期望目录但路径是文件 |
| ErrAlreadyMounted | 挂载点已存在 |
| ErrNotSupported | 操作不支持 |

## 错误处理示例

### 基本错误处理

```go
entry, err := v.Stat(ctx, "/path")
if err != nil {
    if errors.Is(err, vos.ErrNotFound) {
        fmt.Println("文件不存在")
    } else if errors.Is(err, vos.ErrNotReadable) {
        fmt.Println("无读权限")
    } else {
        fmt.Printf("其他错误: %v\n", err)
    }
    return
}
```

### Provider 特定错误

某些错误会包含更多上下文：

```go
reader, err := v.Open(ctx, "/path")
if err != nil {
    // 错误信息包含路径
    if strings.Contains(err.Error(), "not readable") {
        // 检查权限
        entry, statErr := v.Stat(ctx, "/path")
        if statErr == nil {
            fmt.Printf("权限: %s\n", entry.Perm)
        }
    }
}
```

## Shell 错误处理

```go
result := shell.Execute(ctx, "read /nonexistent")

// 检查退出码
if result.Code != 0 {
    fmt.Printf("执行失败 (code %d): %s\n", result.Code, result.Output)
} else {
    fmt.Println("输出:", result.Output)
}
```

### 常见 Shell 错误

| 退出码 | 含义 |
|--------|------|
| 0 | 成功 |
| 1 | 一般错误 |
| 2 | 参数错误 |
| 127 | 命令未找到 |

## 错误来源层级

### 1. VOS 层

```go
// 路径不存在
v.Stat(ctx, "/nonexistent")
// ErrNotFound

// 虚拟目录操作
v.Open(ctx, "/docs")
// ErrNotReadable (docs 是虚拟目录，无 Provider)
```

### 2. Provider 层

```go
// Provider 不支持的操作
memfs.Open(ctx, "file")
// ErrNotReadable (MemFS 支持 Open)

localfs, _ := mounts.NewLocalFS("/path", mounts.RO)
localfs.Write(ctx, "file", strings.NewReader("data"))
// ErrNotWritable (只读模式)
```

### 3. 底层错误

```go
// 文件系统错误
fs, _ := mounts.NewLocalFS("/nonexistent", mounts.RO)
fs.Stat(ctx, "file")
// os.ErrNotExist

// 网络错误 (MCP)
mcpClient.Search(ctx, "query")
// 网络超时、断连等
```

## 错误包装

建议使用 fmt.Errorf 包装错误：

```go
func (p *MyProvider) Open(ctx context.Context, path string) (io.ReadCloser, error) {
    reader, err := p.openFile(path)
    if err != nil {
        return nil, fmt.Errorf("%w: %s", vos.ErrNotFound, path)
    }
    return reader, nil
}
```

使用 errors.Is 检查：

```go
if errors.Is(err, vos.ErrNotFound) {
    // 处理文件不存在
}
```

## 重试策略

对于可能临时失败的操作（如 MCP）：

```go
func withRetry(ctx context.Context, fn func() error) error {
    maxRetries := 3
    delay := time.Second

    for i := 0; i < maxRetries; i++ {
        err := fn()
        if err == nil {
            return nil
        }

        // 检查是否可重试
        if !isRetryable(err) {
            return err
        }

        time.Sleep(delay)
        delay *= 2
    }

    return fmt.Errorf("重试 %d 次后失败", maxRetries)
}

func isRetryable(err error) bool {
    // 网络错误、超时等可重试
    return strings.Contains(err.Error(), "timeout") ||
           strings.Contains(err.Error(), "connection")
}
```

## 调试技巧

### 启用详细日志

```go
// 包装 Provider 添加日志
type LoggingProvider struct {
    Provider
}

func (p *LoggingProvider) Stat(ctx context.Context, path string) (*vos.Entry, error) {
    fmt.Printf("[Stat] path=%s\n", path)
    entry, err := p.Provider.Stat(ctx, path)
    if err != nil {
        fmt.Printf("[Stat] error=%v\n", err)
    }
    return entry, err
}
```

### 检查 Provider 类型

```go
func diagnose(path string, v *vos.VirtualOS) {
    provider, inner, err := v.MountTable().Resolve(path)
    fmt.Printf("Provider: %T\n", provider)
    fmt.Printf("Inner path: %s\n", inner)
    fmt.Printf("Error: %v\n", err)

    // 检查能力
    if r, ok := provider.(vos.Readable); ok {
        fmt.Println("✓ Readable")
        _ = r
    }
    if w, ok := provider.(vos.Writable); ok {
        fmt.Println("✓ Writable")
        _ = w
    }
    if e, ok := provider.(vos.Executable); ok {
        fmt.Println("✓ Executable")
        _ = e
    }
}
```

## 注意事项

1. **使用 errors.Is**: 推荐使用 `errors.Is()` 而非字符串比较
2. **错误包装**: 使用 `%w` 保留错误链
3. **权限检查**: 某些操作会先检查权限再执行
4. **上下文**: 使用 ctx 进行超时控制和取消
