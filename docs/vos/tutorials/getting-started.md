# 快速开始

本教程将帮助你在 5 分钟内上手 VOS，构建一个简单的虚拟文件系统。

## 目标

- 创建 VOS 实例
- 挂载内存文件系统
- 执行基本文件操作

## 前置条件

- Go 1.21 或更高版本

## 步骤

### 1. 安装

```go
import (
    vos "jack-fish/vos"
    "jack-fish/vos/mounts"
)
```

### 2. 创建 VOS 实例

```go
v := vos.New()
```

### 3. 挂载内存文件系统

```go
// 创建内存文件系统
memfs := mounts.NewMemFS(vos.PermRW)

// 添加文件
memfs.AddFile("readme.md", []byte("# Hello VOS"), vos.PermRO)
memfs.AddFile("data.json", []byte(`{"name": "test"}`), vos.PermRW)

// 添加目录
memfs.AddDir("logs", vos.PermRWX)

// 挂载到 /data 路径
v.Mount("/data", memfs)
```

### 4. 基本操作

```go
ctx := context.Background()

// 列出目录
entries, err := v.List(ctx, "/data", vos.ListOpts{})
// entries: [readme.md, data.json, logs/]

// 读取文件
reader, err := v.Open(ctx, "/data/readme.md")
defer reader.Close()
content, _ := io.ReadAll(reader)
// content: "# Hello VOS"

// 查看文件信息
entry, err := v.Stat(ctx, "/data/readme.md")
// entry.Name: "readme.md", entry.IsDir: false
```

### 5. 使用 Shell

```go
// 创建 Shell
shell := v.Shell()
shell.SetPath([]string{"/data"})

// 执行命令
result := shell.Execute(ctx, "ls /data")
fmt.Println(result.Output)
// 输出: data.json  logs/  readme.md

result = shell.Execute(ctx, "read /data/readme.md")
fmt.Println(result.Output)
// 输出: # Hello VOS
```

### 6. 完整示例

```go
package main

import (
    "context"
    "fmt"
    "io"

    vos "jack-fish/vos"
    "jack-fish/vos/mounts"
)

func main() {
    // 1. 创建 VOS
    v := vos.New()

    // 2. 挂载内存文件系统
    memfs := mounts.NewMemFS(vos.PermRW)
    memfs.AddFile("hello.txt", []byte("Hello, VOS!"), vos.PermRO)
    v.Mount("/files", memfs)

    ctx := context.Background()

    // 3. 列出文件
    entries, _ := v.List(ctx, "/files", vos.ListOpts{})
    fmt.Println("Files in /files:")
    for _, e := range entries {
        fmt.Println(" -", e.Name)
    }

    // 4. 读取文件
    reader, _ := v.Open(ctx, "/files/hello.txt")
    content, _ := io.ReadAll(reader)
    reader.Close()
    fmt.Printf("Content: %s\n", content)

    // 5. 使用 Shell
    shell := v.Shell()
    result := shell.Execute(ctx, "ls /files")
    fmt.Println("Shell output:", result.Output)
}
```

## 下一步

- [挂载文件系统](./mount-filesystems.md) - 了解更多存储后端
- [创建可执行函数](./create-functions.md) - 将 Go 函数注册为命令
- [构建 AI Agent 工具系统](./build-agent-tool-system.md) - 集成 LLM
