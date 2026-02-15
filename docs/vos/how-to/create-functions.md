# 创建可执行函数

本指南展示如何使用 FuncFS 将 Go 函数注册为 VOS 中的可执行命令。

## 基础用法

```go
import (
    "context"
    "fmt"

    vos "jack-fish/vos"
    "jack-fish/vos/mounts"
)

func main() {
    v := vos.New()
    funcfs := mounts.NewFuncFS()

    // 注册简单函数
    funcfs.RegisterFunc("hello", func(ctx context.Context, args []string, stdin string) (string, error) {
        return "Hello, World!", nil
    }, mounts.FuncMeta{
        Description: "简单的问候",
        Usage:       "hello",
    })

    v.Mount("/bin", funcfs)

    // 执行
    shell := v.Shell()
    result := shell.Execute(context.Background(), "/bin/hello")
    fmt.Println(result.Output) // Hello, World!
}
```

## 函数签名

```go
func(context.Context, []string, string) (string, error)
```

| 参数 | 说明 |
|------|------|
| ctx | Context，用于超时控制等 |
| args | 命令行参数（不含命令本身）|
| stdin | 管道输入的内容（可选）|

## 使用参数

```go
// 注册带参数的函数
funcfs.RegisterFunc("greet", func(ctx context.Context, args []string, stdin string) (string, error) {
    // 无参数时使用默认值
    name := "Stranger"
    if len(args) > 0 {
        name = args[0]
    }
    return fmt.Sprintf("Hello, %s!", name), nil
}, mounts.FuncMeta{
    Description: "向指定用户问好",
    Usage:       "greet <name>",
})

// Shell 调用
shell.Execute(ctx, "/bin/greet Alice")
// 输出: Hello, Alice!
```

## 使用管道输入

```go
// 支持从 stdin 读取
funcfs.RegisterFunc("uppercase", func(ctx context.Context, args []string, stdin string) (string, error) {
    return strings.ToUpper(stdin), nil
}, mounts.FuncMeta{
    Description: "将输入转换为大写",
    Usage:       "echo text | uppercase",
})

// 使用管道
result := shell.Execute(ctx, "echo hello | /bin/uppercase")
// 输出: HELLO
```

## 复杂参数解析

### 命名参数

```go
funcfs.RegisterFunc("fetch", func(ctx context.Context, args []string, stdin string) (string, error) {
    url := ""
    format := "text"
    verbose := false

    // 简单解析 --flag 格式
    for i := 0; i < len(args); i++ {
        switch args[i] {
        case "--json":
            format = "json"
        case "-v", "--verbose":
            verbose = true
        default:
            if !strings.HasPrefix(args[i], "-") {
                url = args[i]
            }
        }
    }

    if url == "" {
        return "Error: URL required", fmt.Errorf("url required")
    }

    return fmt.Sprintf("Fetching %s as %s (verbose=%v)", url, format, verbose), nil
}, mounts.FuncMeta{
    Description: "获取远程资源",
    Usage:       "fetch [--json] [-v] <url>",
})

// 调用
result := shell.Execute(ctx, "/bin/fetch --json https://example.com")
```

### 完整示例：天气查询

```go
funcfs.RegisterFunc("weather", func(ctx context.Context, args []string, stdin string) (string, error) {
    city := "Beijing"
    format := "text"

    // 解析参数
    for _, arg := range args {
        switch {
        case strings.HasPrefix(arg, "--city="):
            city = strings.TrimPrefix(arg, "--city=")
        case arg == "--json":
            format = "json"
        }
    }

    // 模拟 API 调用
    weather := map[string]string{
        "Beijing":  " Sunny 25°C",
        "Shanghai": " Cloudy 28°C",
        "Tokyo":    " Rainy 22°C",
    }

    temp, ok := weather[city]
    if !ok {
        temp = " Unknown"
    }

    if format == "json" {
        return fmt.Sprintf(`{"city": "%s", "weather": "%s"}`, city, temp), nil
    }
    return fmt.Sprintf("%s: %s", city, temp), nil
}, mounts.FuncMeta{
    Description: "查询城市天气",
    Usage:       "weather [--city=<city>] [--json]",
})
```

## 错误处理

```go
funcfs.RegisterFunc("div", func(ctx context.Context, args []string, stdin string) (string, error) {
    if len(args) < 2 {
        return "", fmt.Errorf("Usage: div <a> <b>")
    }

    a, err := strconv.Atoi(args[0])
    if err != nil {
        return "", fmt.Errorf("invalid number: %s", args[0])
    }

    b, err := strconv.Atoi(args[1])
    if err != nil {
        return "", fmt.Errorf("invalid number: %s", args[1])
    }

    if b == 0 {
        return "", fmt.Errorf("division by zero")
    }

    return fmt.Sprintf("%d", a/b), nil
}, mounts.FuncMeta{
    Description: "整数除法",
    Usage:       "div <a> <b>",
})
```

## 访问 VOS 上下文

如果函数需要访问 VOS 实例，可以通过闭包实现：

```go
v := vos.New()

// 创建带引用的函数
externalFunc := func(ctx context.Context, args []string, stdin string) (string, error) {
    // 通过闭包访问 v
    entries, err := v.List(ctx, "/", vos.ListOpts{})
    if err != nil {
        return "", err
    }
    return fmt.Sprintf("Mount points: %d", len(entries)), nil
}

funcfs := mounts.NewFuncFS()
funcfs.RegisterFunc("mounts", externalFunc, mounts.FuncMeta{
    Description: "列出所有挂载点",
})

v.Mount("/sys", funcfs)
```

## 异步执行

```go
import "context"

funcfs.RegisterFunc("slow", func(ctx context.Context, args []string, stdin string) (string, error) {
    // 模拟耗时操作
    select {
    case <-time.After(2 * time.Second):
        return "Done after 2 seconds", nil
    case <-ctx.Done():
        return "", ctx.Err()
    }
}, mounts.FuncMeta{
    Description: "模拟耗时操作",
    Usage:       "slow",
})
```

## 查看函数帮助

```go
// 通过 read 命令查看帮助
result := shell.Execute(ctx, "read /bin/greet")
fmt.Println(result.Output)

// 或通过 -h 参数
result = shell.Execute(ctx, "/bin/greet -h")
```

## 完整示例

```go
package main

import (
    "context"
    "fmt"
    "strings"
    "time"

    vos "jack-fish/vos"
    "jack-fish/vos/mounts"
)

func main() {
    v := vos.New()
    funcfs := mounts.NewFuncFS()

    // greet - 问候
    funcfs.RegisterFunc("greet", func(ctx context.Context, args []string, stdin string) (string, error) {
        name := "World"
        if len(args) > 0 {
            name = strings.Join(args, " ")
        }
        return fmt.Sprintf("Hello, %s! 👋", name), nil
    }, mounts.FuncMeta{
        Description: "向某人问好",
        Usage:       "greet [name]",
    })

    // echo - 回显
    funcfs.RegisterFunc("echo", func(ctx context.Context, args []string, stdin string) (string, error) {
        if stdin != "" {
            return stdin + "\n", nil
        }
        return strings.Join(args, " ") + "\n", nil
    }, mounts.FuncMeta{
        Description: "回显输入",
        Usage:       "echo [text...]",
    })

    // timestamp - 当前时间
    funcfs.RegisterFunc("timestamp", func(ctx context.Context, args []string, stdin string) (string, error) {
        now := time.Now()
        format := "2006-01-02 15:04:05"

        for _, arg := range args {
            if arg == "--unix" {
                return fmt.Sprintf("%d", now.Unix()), nil
            }
            if arg == "--iso" {
                return now.Format(time.RFC3339), nil
            }
        }

        return now.Format(format), nil
    }, mounts.FuncMeta{
        Description: "显示当前时间",
        Usage:       "timestamp [--unix|--iso]",
    })

    // date - 日期
    funcfs.RegisterFunc("date", func(ctx context.Context, args []string, stdin string) (string, error) {
        return time.Now().Format("Mon Jan 2 15:04:05 CST 2006"), nil
    }, mounts.FuncMeta{
        Description: "显示当前日期和时间",
        Usage:       "date",
    })

    v.Mount("/bin", funcfs)

    // 测试
    shell := v.Shell()

    tests := []string{
        "greet Alice",
        "echo Hello World",
        "timestamp",
        "timestamp --unix",
        "date",
    }

    for _, cmd := range tests {
        result := shell.Execute(context.Background(), "/bin/"+cmd)
        fmt.Printf("%s → %s", cmd, result.Output)
    }
}
```

## 注意事项

1. **参数解析**: VOS 不自动解析参数，需要在函数内手动处理
2. **错误返回**: 返回 error 时，Shell 会返回非零退出码
3. **上下文**: 使用 ctx 控制超时和取消
4. **管道**: stdin 仅在通过管道调用时才有内容
