# 构建命令行 Shell

本指南展示如何使用 VOS 提供的 Shell 接口。

## 创建 Shell

```go
import vos "jack-fish/vos"

func main() {
    v := vos.New()
    // ... 设置挂载 ...

    // 创建 Shell
    shell := v.Shell()

    // 执行命令
    result := shell.Execute(context.Background(), "ls /")
    fmt.Println(result.Output)
}
```

## Shell 结构

```go
type Shell struct {
    // Cwd - 当前工作目录
    // Path - 搜索路径 (如 /bin, /tools)
    // Env  - 环境变量
}
```

## 常用操作

### 列出目录

```go
// 使用 ls 命令
result := shell.Execute(ctx, "ls /")
result := shell.Execute(ctx, "ls /docs")
result := shell.Execute(ctx, "ls -l /data")  // 长格式

// 或直接使用 VOS API
entries, err := v.List(ctx, "/docs", vos.ListOpts{})
```

### 读取文件

```go
// 使用 read/cat 命令
result := shell.Execute(ctx, "read /docs/readme.md")
result := shell.Execute(ctx, "cat /data/config.json")

// 或直接使用 VOS API
reader, _ := v.Open(ctx, "/docs/readme.md")
content, _ := io.ReadAll(reader)
```

### 写入文件

```go
// 使用 write 命令
result := shell.Execute(ctx, "write /tmp/output.txt Hello World")

// 或直接使用 VOS API
v.Write(ctx, "/tmp/output.txt", strings.NewReader("Hello World"))
```

### 查看文件信息

```go
result := shell.Execute(ctx, "stat /bin/greet")
// 输出: -r-x [func]  greet

// 或直接使用 VOS API
entry, _ := v.Stat(ctx, "/bin/greet")
fmt.Println(entry.String())
```

### 切换目录

```go
shell.SetCwd("/docs")
result := shell.Execute(ctx, "ls")  // 列出当前目录
result = shell.Execute(ctx, "pwd") // /docs
```

### 搜索

```go
// 使用 search 命令
result := shell.Execute(ctx, "search readme")
result = shell.Execute(ctx, "search .md --scope /docs")
result = shell.Execute(ctx, "grep config --max 10")

// 或直接使用 VOS API
results, _ := v.Search(ctx, "readme", vos.SearchOpts{})
```

### 查看挂载点

```go
result := shell.Execute(ctx, "mount")
// 输出:
// /      → MemFS
// /docs  → MemFS
// /tools → FuncFS
```

## PATH 机制

```go
// 设置搜索路径
shell.SetPath([]string{"/bin", "/usr/bin"})

// 直接调用命令（不在 PATH 中）
result := shell.Execute(ctx, "/bin/greet Alice")
result = shell.Execute(ctx, "/tools/search query")
```

## 管道支持

Shell 支持管道操作：

```go
result := shell.Execute(ctx, "echo hello | /bin/uppercase")
// 输出: HELLO

result = shell.Execute(ctx, "ls /docs | /bin/count")
result = shell.Execute(ctx, "read /data/list.txt | /bin/filter active")
```

### 实现管道

```go
// VOS 不自动实现管道，需要手动处理
func executeWithPipe(ctx context.Context, shell *vos.Shell, cmd1, cmd2 string) string {
    // 执行第一个命令
    r1 := shell.Execute(ctx, cmd1)
    if r1.Code != 0 {
        return r1.Output
    }

    // 将输出作为第二个命令的输入
    r2 := shell.ExecuteWithStdin(ctx, cmd2, r1.Output)
    return r2.Output
}

result := executeWithPipe(ctx, shell, "ls /", "grep .md")
```

## 交互模式

```go
// 设置交互式 Shell
shell.SetCwd("/")
shell.SetPath([]string{"/bin", "/tools"})

// 逐条执行
commands := []string{
    "ls /",
    "cd /docs",
    "ls",
    "pwd",
    "read readme.md",
}

for _, cmd := range commands {
    result := shell.Execute(ctx, cmd)
    fmt.Printf("$ %s\n%s\n", cmd, result.Output)
    if result.Code != 0 {
        fmt.Printf("Error: %s\n", result.Output)
    }
}
```

## 错误处理

```go
result := shell.Execute(ctx, "read /nonexistent")

if result.Code != 0 {
    fmt.Println("执行失败:", result.Output)
} else {
    fmt.Println("输出:", result.Output)
}

// 检查具体错误
if strings.Contains(result.Output, "not found") {
    // 处理文件不存在
}
```

## 自定义内置命令

可以在 Shell 外添加自定义命令：

```go
// 定义命令处理器
type CommandHandler func(ctx context.Context, args []string) string

handlers := map[string]CommandHandler{
    "hello": func(ctx context.Context, args []string) string {
        return "Hello!"
    },
    "version": func(ctx context.Context, args []string) string {
        return "v1.0.0"
    },
}

// 使用 FuncFS 实现
funcfs := mounts.NewFuncFS()
for name, handler := range handlers {
    fn := handler
    funcfs.RegisterFunc(name, func(ctx context.Context, args []string, stdin string) (string, error) {
        return fn(ctx, args), nil
    }, mounts.FuncMeta{})
}

v.Mount("/cmd", funcfs)
shell.SetPath([]string{"/cmd", "/bin"})
```

## 完整示例

```go
package main

import (
    "bufio"
    "context"
    "fmt"
    "os"
    "strings"

    vos "jack-fish/vos"
    "jack-fish/vos/mounts"
)

func main() {
    // 创建 VOS
    v := vos.New()

    // 设置挂载
    setupMounts(v)

    // 创建 Shell
    shell := v.Shell()
    shell.SetPath([]string{"/bin", "/tools"})

    // 交互模式
    fmt.Println("VOS Shell - 输入 'exit' 退出")
    fmt.Println("可用命令: ls, cd, pwd, read, write, stat, search, mount, exit")
    fmt.Println()

    ctx := context.Background()
    scanner := bufio.NewScanner(os.Stdin)

    for {
        fmt.Print(shell.Cwd() + "> ")
        if !scanner.Scan() {
            break
        }

        cmd := strings.TrimSpace(scanner.Text())
        if cmd == "" {
            continue
        }

        if cmd == "exit" || cmd == "quit" {
            fmt.Println("再见!")
            break
        }

        result := shell.Execute(ctx, cmd)

        if result.Output != "" {
            fmt.Print(result.Output)
        }
        if result.Code != 0 {
            fmt.Printf("[Error %d]\n", result.Code)
        }
    }
}

func setupMounts(v *vos.VirtualOS) {
    // 文档
    docs := mounts.NewMemFS(vos.PermRO)
    docs.AddFile("readme.md", []byte("# Hello\n\nWelcome to VOS!"))
    v.Mount("/docs", docs)

    // 工具
    tools := mounts.NewFuncFS()
    tools.RegisterFunc("hello", func(ctx context.Context, args []string, s string) (string, error) {
        return "Hello, World!\n", nil
    }, mounts.FuncMeta{Description: "问候"})
    v.Mount("/tools", tools)

    // 临时目录
    tmp := mounts.NewMemFS(vos.PermRW)
    v.Mount("/tmp", tmp)
}
```

## 注意事项

1. **路径规范化**: Shell 会自动处理路径（.., ., Windows 分隔符）
2. **工作目录**: 使用 cd 命令或 SetCwd() 切换
3. **搜索路径**: PATH 影响非绝对路径命令的解析
4. **退出码**: result.Code 为 0 表示成功
