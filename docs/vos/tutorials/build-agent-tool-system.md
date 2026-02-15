# 构建 AI Agent 工具系统

本教程展示如何将 VOS 作为 AI Agent 的工具系统，让 LLM 可以通过统一的 shell 接口探索虚拟文件系统。

## 背景

在 AI Agent 开发中，通常需要让 LLM 能够：
1. 访问文件系统
2. 执行特定工具/函数
3. 搜索信息

VOS 提供了一个优雅的解决方案：将所有能力统一为文件系统接口。

## 架构概览

```
┌─────────────────────────────┐
│         LLM (GPT-4)          │
│                             │
│  Tool: shell(command)       │
└─────────────┬───────────────┘
              │
              ▼
┌─────────────────────────────┐
│      VOS Shell              │
│  - ls, read, stat, search  │
│  - /bin/* (内置命令)        │
│  - /tools/* (自定义函数)    │
└─────────────┬───────────────┘
              │
    ┌─────────┼─────────┐
    ▼         ▼         ▼
 /docs     /tools    /data
(MemFS)   (FuncFS)  (MemFS)
```

## 步骤

### 1. 设置 VOS

```go
package main

import (
    "context"
    "fmt"
    "strings"

    vos "jack-fish/vos"
    "jack-fish/vos/mounts"
)

func setupVOS() *vos.VirtualOS {
    v := vos.New()

    // 挂载文档目录
    docs := mounts.NewMemFS(vos.PermRO)
    docs.AddFile("readme.md", []byte("# 系统文档\n\n这是一个示例系统。"), vos.PermRO)
    docs.AddFile("guide.md", []byte("# 用户指南\n\n使用说明..."), vos.PermRO)
    v.Mount("/docs", docs)

    // 挂载工具目录
    tools := mounts.NewFuncFS()

    // 注册自定义函数
    tools.RegisterFunc("greet", func(_ context.Context, args []string, stdin string) (string, error) {
        name := "World"
        if len(args) > 0 {
            name = strings.Join(args, " ")
        }
        return fmt.Sprintf("Hello, %s!", name), nil
    }, mounts.FuncMeta{
        Description: "向某人问好",
        Usage:       "greet [name]",
    })

    tools.RegisterFunc("search", func(_ context.Context, args []string, stdin string) (string, error) {
        // 模拟搜索功能
        return "搜索结果: 找到 3 个匹配项", nil
    }, mounts.FuncMeta{
        Description: "搜索文档",
        Usage:       "search <query>",
    })

    v.Mount("/tools", tools)

    return v
}
```

### 2. 定义 LLM 工具

```go
import "jack-fish/llm"

// 将 VOS Shell 包装为 LLM Tool
func createVOSShellTool() llm.Tool {
    return llm.Tool{
        Name:        "shell",
        Description: "Execute shell commands to explore the virtual filesystem. Available commands: ls, read, cat, stat, search, cd, pwd, mount. Examples: 'ls /', 'read /docs/readme.md', 'search guide'",
        InputSchema: map[string]any{
            "type": "object",
            "properties": map[string]any{
                "command": map[string]any{
                    "type":        "string",
                    "description": "Shell command to execute. Examples: 'ls /', 'read /docs/readme.md', 'stat /tools/greet', 'search readme'",
                },
            },
            "required": []string{"command"},
        },
    }
}
```

### 3. 实现 Agent 循环

```go
type Agent struct {
    v       *vos.VirtualOS
    shell   *vos.Shell
    llm     llm.Client
    tools   []llm.Tool
    messages []llm.Message
}

func (a *Agent) Process(ctx context.Context, userMessage string) (string, error) {
    // 添加用户消息
    a.messages = append(a.messages, llm.Message{
        Role:    llm.RoleUser,
        Content: userMessage,
    })

    // 最多 10 轮对话
    for round := 0; round < 10; round++ {
        // 发送请求
        req := llm.NewChatRequest("gpt-4o", a.messages).WithTools(a.tools)
        resp, err := a.llm.Chat(ctx, req)
        if err != nil {
            return "", err
        }

        // 添加回复到历史
        a.messages = append(a.messages, resp.Message)

        // 检查工具调用
        if len(resp.Message.ToolCalls) == 0 {
            // 完成，返回最终回复
            return resp.Message.Content, nil
        }

        // 执行工具调用
        for _, tc := range resp.Message.ToolCalls {
            command := tc.Args["command"].(string)
            result := a.shell.Execute(ctx, command)

            // 添加工具结果
            a.messages = append(a.messages, llm.Message{
                Role:    llm.RoleTool,
                ToolID:  tc.ID,
                Content: result.Output,
            })
        }
    }

    return "已达到最大对话轮次", nil
}
```

### 4. 完整示例

```go
func main() {
    // 设置 VOS
    v := setupVOS()
    shell := v.Shell()
    shell.SetPath([]string{"/bin", "/tools"})

    // 创建 LLM 客户端（需要配置）
    // client, _ := llm.QuickClient(llm.ProviderOpenAI, "sk-key", "gpt-4o")

    // 创建 Agent
    agent := &Agent{
        v:       v,
        shell:   shell,
        // llm:     client,
        tools:   []llm.Tool{createVOSShellTool()},
        messages: []llm.Message{
            {
                Role: llm.RoleSystem,
                Content: `你是一个文件系统探索助手。使用 shell 工具探索虚拟文件系统并回答用户问题。`,
            },
        },
    }

    // 处理用户请求
    ctx := context.Background()
    response, _ := agent.Process(ctx, "请查看 /docs 目录有什么内容")
    fmt.Println(response)
}
```

## 关键设计点

### 1. Shell 作为统一接口

通过将所有操作封装为 shell 命令，LLM 只需学习一种交互方式：

| 操作 | Shell 命令 |
|------|-----------|
| 列出目录 | `ls /path` |
| 读取文件 | `read /path/file` |
| 查看信息 | `stat /path` |
| 执行工具 | `/tools/greet Alice` |
| 搜索 | `search keyword` |

### 2. PATH 机制

```go
shell.SetPath([]string{"/bin", "/tools"})
```

- `/bin`: 系统内置命令 (ls, read, write, stat, search, mount)
- `/tools`: 自定义工具/函数

### 3. 多轮对话

LLM 通过多轮工具调用来完成复杂任务：
1. LLM 分析用户请求
2. 调用 shell 工具
3. 分析工具返回结果
4. 决定下一步操作或给出最终答案

## 进阶：流式输出

对于需要实时反馈的场景，可以实现流式处理：

```go
func (a *Agent) ProcessStream(ctx context.Context, userMessage string, outputChan chan string) error {
    // ... 初始化 ...

    for round := 0; round < maxRounds; round++ {
        req := llm.NewChatRequest(model, a.messages).WithTools(a.tools)

        // 流式调用
        stream, err := a.llm.(llm.StreamingClient).ChatStream(ctx, req)
        // 处理流...
    }
    close(outputChan)
    return nil
}
```

## 下一步

- [创建可执行函数](../how-to/create-functions.md) - 扩展工具能力
- [跨挂载点搜索](../how-to/search.md) - 实现全文搜索
- [架构设计](../explanation/architecture.md) - 深入了解内部设计
