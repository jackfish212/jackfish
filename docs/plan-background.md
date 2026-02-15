# jackfish-background 设计方案

> 设计原则：VOS 和 Agent 是同级的独立模块，由上层应用协调它们之间的关系。

## 1. 架构概览

### 1.1 模块层级关系

```
packages/
├── vos/           # 虚拟操作系统（独立，无外部依赖）
├── llm/           # LLM 客户端（独立）
├── audit/         # 审计日志（独立）
├── gateway/       # IM 网关（独立）
│
├── agent/         # Agent 核心（独立，依赖 llm）
│   └── 只负责：接收消息 + 工具列表 → 调用 LLM → 返回响应
│
└── mounts/        # VOS 挂载点（依赖 vos + 其他包）
    ├── localfs/   # 本地文件系统
    ├── sessionfs/ # 会话存储
    ├── memoryfs/  # 记忆存储
    └── ...
```

### 1.2 核心原则

- **VOS** - 独立，不知道 Agent 的存在
- **Agent** - 独立，不知道 VOS 的存在，只知道 `llm.Client` 和 `tools`
- **上层应用** - 负责协调两者
  - 创建 VOS
  - 创建 Agent
  - 把 VOS 的 Shell 作为 Agent 的 tool
  - 把 Agent 的输出写入 VOS

### 1.3 完整架构图

```
┌─────────────────────────────────────────────────────────────┐
│                jackfish-background (协调层)                  │
├─────────────────────────────────────────────────────────────┤
│                                                              │
│  ┌─────────────────────────────────────────────────────┐    │
│  │              ConversationHandler                     │    │
│  │                                                      │    │
│  │  HandleMessage(agent, session, msg)                  │    │
│  │      │                                               │    │
│  │      ├─► VOS.ReadFile(config)      ──┐              │    │
│  │      ├─► VOS.ReadFile(skills)        │              │    │
│  │      ├─► VOS.ReadFile(memory)        │              │    │
│  │      ├─► VOS.ReadFile(sessions)     ──┼── 读数据    │    │
│  │      │                               │              │    │
│  │      ├─► Agent.Execute(prompt,       │              │    │
│  │      │         history, msg)         │              │    │
│  │      │         │                     │              │    │
│  │      │         └─► LLM.Chat()        │              │    │
│  │      │                               │              │    │
│  │      ├─► VOS.Shell.Execute(cmd)     ──┼── 执行工具  │    │
│  │      │                               │              │    │
│  │      └─► VOS.WriteFile(session)     ──┴── 写数据    │    │
│  │                                                      │    │
│  └──────────────────┬─────────────────┬─────────────────┘    │
│                     │                 │                       │
│                     ▼                 ▼                       │
│  ┌──────────────────────┐   ┌──────────────────────┐         │
│  │         VOS          │   │        Agent         │         │
│  │                      │   │                      │         │
│  │  - VirtualOS         │   │  - llm.Client        │         │
│  │  - Shell             │   │  - []llm.Tool        │         │
│  │  - Mount Providers   │   │                      │         │
│  │                      │   │  Execute()           │         │
│  └──────────────────────┘   └──────────────────────┘         │
│                                                              │
│  ┌─────────────┐  ┌─────────────┐  ┌─────────────────────┐   │
│  │ API Server  │  │  Scheduler  │  │   Gateway Manager   │   │
│  └─────────────┘  └─────────────┘  └─────────────────────┘   │
│                                                              │
└─────────────────────────────────────────────────────────────┘
```

---

## 2. VOS 文件系统布局

### 2.1 目录结构

```
/
├── home/                          # Agent 个人空间
│   ├── assistant/                 # Agent: assistant
│   │   ├── identity.md            # 身份定义
│   │   ├── config.yaml            # 配置（LLM provider 等）
│   │   ├── sessions/              # 会话历史
│   │   │   └── 2026-02-15/
│   │   │       ├── sess-abc123.json
│   │   │       └── sess-def456.json
│   │   ├── memory/                # 长期记忆
│   │   │   ├── facts.md
│   │   │   └── preferences.md
│   │   └── skills/                # 技能库
│   │       ├── summarize.md
│   │       └── code-review.md
│   │
│   └── finance/                   # Agent: finance
│       └── ...
│
├── mnt/                           # 数据挂载点
│   ├── local/                     # 本地文件系统
│   ├── notes/                     # 笔记系统（如 docmost）
│   ├── photos/                    # 图片库（如 immich）
│   └── github/                    # GitHub
│
├── bin/                           # 可执行工具
│   ├── search                     # 全局搜索
│   └── ...
│
├── etc/                           # 系统配置
│   ├── agents.yaml                # Agent 配置汇总
│   └── mounts.yaml                # 挂载配置
│
└── var/
    ├── log/                       # 审计日志
    └── tmp/                       # 临时文件
```

### 2.2 会话文件格式

```json
// /home/assistant/sessions/2026-02-15/sess-abc123.json
{
  "session_id": "abc123",
  "channel": "feishu:chat_xxx",
  "created_at": "2026-02-15T10:30:00Z",
  "updated_at": "2026-02-15T10:35:00Z",
  "messages": [
    {
      "role": "user",
      "content": "帮我查一下今天的日程",
      "timestamp": "2026-02-15T10:30:00Z"
    },
    {
      "role": "assistant",
      "content": "",
      "tool_calls": [
        {
          "id": "call_1",
          "name": "shell",
          "args": {"command": "ls /mnt/calendar/2026-02-15"}
        }
      ],
      "timestamp": "2026-02-15T10:30:01Z"
    },
    {
      "role": "tool",
      "tool_call_id": "call_1",
      "content": "09:00-晨会.md\n14:00-代码评审.md",
      "timestamp": "2026-02-15T10:30:02Z"
    },
    {
      "role": "assistant",
      "content": "你今天有两个日程：\n1. 09:00 晨会\n2. 14:00 代码评审",
      "timestamp": "2026-02-15T10:30:03Z"
    }
  ],
  "metadata": {
    "model": "gpt-4o",
    "total_tokens": 1234,
    "tool_calls_count": 1
  }
}
```

---

## 3. Package 设计

### 3.1 `packages/agent/` - 无状态 Agent

Agent 是纯粹的 LLM 执行器，不持有任何状态。

```go
// agent/agent.go

// Agent 是无状态的 LLM 执行器
type Agent struct {
    llm   llm.Client
    tools []llm.Tool
}

// Execute 执行一轮对话
// 输入：系统提示词 + 消息历史 + 用户新消息
// 输出：助手响应（可能是文本或工具调用）
func (a *Agent) Execute(
    ctx context.Context,
    systemPrompt string,
    messages []llm.Message,
    newUserMessage string,
) (*Result, error) {
    // 1. 添加新消息
    allMessages := append(messages, llm.Message{
        Role:    "user",
        Content: newUserMessage,
    })

    // 2. 调用 LLM
    response, err := a.llm.Chat(ctx, llm.ChatRequest{
        SystemPrompt: systemPrompt,
        Messages:     allMessages,
        Tools:        a.tools,
    })
    if err != nil {
        return nil, err
    }

    // 3. 返回结果
    return &Result{
        Message:     response.Message,
        ToolCalls:   response.ToolCalls,
        Usage:       response.Usage,
    }, nil
}

// ExecuteToolCall 执行工具调用
func (a *Agent) ExecuteToolCall(ctx context.Context, call llm.ToolCall) (string, error) {
    for _, tool := range a.tools {
        if tool.Name == call.Name {
            return tool.Execute(ctx, call.Arguments)
        }
    }
    return "", fmt.Errorf("tool not found: %s", call.Name)
}

type Result struct {
    Message   string
    ToolCalls []llm.ToolCall
    Usage     llm.Usage
}
```

**Agent 只知道：**
- `llm.Client` - 如何调用 LLM
- `[]llm.Tool` - 可用的工具列表

**Agent 不知道：**
- VOS 的存在
- 会话如何存储
- 消息来自哪个渠道

### 3.2 `packages/vos/` - 保持不变

VOS 完全独立，不知道 Agent 的存在，只提供文件系统操作。

---

## 4. jackfish-background 协调层

### 4.1 核心组件

```go
// apps/jackfish-background/app/conversation.go

type ConversationHandler struct {
    vos       *vos.VirtualOS
    agents    map[string]*agent.Agent    // agentName -> Agent
    sessions  *SessionManager            // 会话管理（基于 VOS）
}

// HandleMessage 处理一条消息
func (h *ConversationHandler) HandleMessage(
    ctx context.Context,
    agentName string,
    sessionID string,
    channelType string,
    userMessage string,
) (string, error) {

    // 1. 从 VOS 读取 agent 配置
    config := h.loadAgentConfig(ctx, agentName)

    // 2. 获取或创建 agent 实例
    ag := h.getOrCreateAgent(ctx, agentName, config)

    // 3. 从 VOS 构建系统提示词
    systemPrompt := h.buildSystemPrompt(ctx, agentName)

    // 4. 从 VOS 读取会话历史
    history := h.loadSessionHistory(ctx, agentName, sessionID)

    // 5. 调用 Agent 执行
    result, err := ag.Execute(ctx, systemPrompt, history, userMessage)
    if err != nil {
        return "", err
    }

    // 6. 如果有工具调用，循环执行
    for len(result.ToolCalls) > 0 {
        toolResults := h.executeToolCalls(ctx, result.ToolCalls)

        // 把工具结果加回历史，继续调用
        history = append(history, llm.Message{Role: "user", Content: userMessage})
        history = append(history, llm.Message{Role: "assistant", ToolCalls: result.ToolCalls})
        for _, tr := range toolResults {
            history = append(history, llm.Message{Role: "tool", ToolCallID: tr.ID, Content: tr.Result})
        }

        result, err = ag.Execute(ctx, systemPrompt, history, "")
        if err != nil {
            return "", err
        }
    }

    // 7. 保存会话到 VOS
    h.saveSession(ctx, agentName, sessionID, history, result)

    return result.Message, nil
}

// buildSystemPrompt 从 VOS 读取各种文件构建提示词
func (h *ConversationHandler) buildSystemPrompt(ctx context.Context, agentName string) string {
    var sb strings.Builder

    // 读取身份定义
    identity, _ := h.vos.ReadFile(ctx, fmt.Sprintf("/home/%s/identity.md", agentName))
    sb.WriteString(string(identity) + "\n\n")

    // 读取技能
    skills, _ := h.vos.List(ctx, fmt.Sprintf("/home/%s/skills/", agentName), nil)
    for _, skill := range skills {
        content, _ := h.vos.ReadFile(ctx, skill.Path())
        sb.WriteString(fmt.Sprintf("## 技能: %s\n%s\n\n", skill.Name(), string(content)))
    }

    // 提示可用的文件路径
    sb.WriteString(fmt.Sprintf(`
## 你的工作空间
- 会话历史: /home/%s/sessions/<日期>/<会话ID>.json
- 长期记忆: /home/%s/memory/
- 数据挂载: /mnt/

当前会话ID: {{session_id}}
`, agentName, agentName))

    return sb.String()
}

// executeToolCalls 执行工具调用（通过 VOS Shell）
func (h *ConversationHandler) executeToolCalls(ctx context.Context, calls []llm.ToolCall) []ToolResult {
    var results []ToolResult

    for _, call := range calls {
        var result string
        var err error

        switch call.Name {
        case "shell":
            cmd := call.Arguments["command"].(string)
            result, err = h.executeShellCommand(ctx, cmd)

        case "read":
            path := call.Arguments["path"].(string)
            data, err := h.vos.ReadFile(ctx, path)
            result = string(data)

        case "write":
            path := call.Arguments["path"].(string)
            content := call.Arguments["content"].(string)
            err = h.vos.WriteFile(ctx, path, []byte(content))
            result = "ok"
        }

        if err != nil {
            result = fmt.Sprintf("error: %v", err)
        }

        results = append(results, ToolResult{ID: call.ID, Result: result})
    }

    return results
}
```

### 4.2 系统提示词模板

```markdown
## 你的身份

{{identity}}

## 你的技能

{{#each skills}}
### {{name}}
{{content}}
{{/each}}

## 你的记忆

{{#each memories}}
### {{name}}
{{content}}
{{/each}}

## 你的工作空间

你可以在以下路径操作：

- `/home/{{agent_name}}/sessions/` - 你的会话历史（按日期组织）
- `/home/{{agent_name}}/memory/` - 你的长期记忆（重要信息写这里）
- `/home/{{agent_name}}/skills/` - 你的技能库
- `/mnt/` - 用户挂载的数据源
- `/bin/` - 可执行工具

## 会话管理

当前会话 ID: {{session_id}}
当前日期: {{date}}

如果需要回顾历史对话：
  read /home/{{agent_name}}/sessions/{{date}}/{{session_id}}.json

如果需要记录重要信息：
  write /home/{{agent_name}}/memory/<主题>.md
```

---

## 5. 调用栈

### 5.1 消息处理流程

```
飞书消息: "帮我总结今天的日程"
    │
    ▼
GatewayManager.OnMessage()
    │
    ▼
ConversationHandler.HandleMessage("assistant", "sess-123", msg)
    │
    ├─────────────────────────────────────────────────┐
    │                                                 │
    │  【从 VOS 读取数据】                            │
    │                                                 │
    ├─► vos.ReadFile("/home/assistant/identity.md")
    ├─► vos.List("/home/assistant/skills/")
    ├─► vos.ReadFile("/home/assistant/sessions/2026-02-15/sess-123.json")
    │                                                 │
    ├─────────────────────────────────────────────────┘
    │
    ├─► 构建 systemPrompt + history
    │
    ▼
Agent.Execute(systemPrompt, history, "帮我总结今天的日程")
    │
    ├─► llm.Chat() → 返回 tool_call: shell("ls /mnt/calendar/2026-02-15")
    │
    ▼
返回给 ConversationHandler
    │
    ├─────────────────────────────────────────────────┐
    │                                                 │
    │  【执行工具，通过 VOS】                         │
    │                                                 │
    ├─► shell.Execute("ls /mnt/calendar/2026-02-15")
    │       │
    │       └─► vos.Resolve("/mnt/calendar")
    │               │
    │               └─► LocalFS.List()
    │                       │
    │                       └─► 返回: "09:00-晨会.md, 14:00-评审.md"
    │                                                 │
    ├─────────────────────────────────────────────────┘
    │
    ▼
再次调用 Agent.Execute(..., "工具结果: 09:00-晨会.md, ...")
    │
    ├─► llm.Chat() → 返回文本: "你今天有两个日程..."
    │
    ▼
返回给 ConversationHandler
    │
    ├─────────────────────────────────────────────────┐
    │                                                 │
    │  【保存到 VOS】                                 │
    │                                                 │
    ├─► vos.WriteFile("/home/assistant/sessions/2026-02-15/sess-123.json",
    │       更新后的会话内容)
    │                                                 │
    ├─────────────────────────────────────────────────┘
    │
    ▼
返回 "你今天有两个日程..." → Gateway 发送回复
```

### 5.2 API 请求流程

```
HTTP POST /api/v1/agents/assistant/chat
    │  {"message": "你好", "session_id": "sess-123"}
    ▼
APIHandler.Chat()
    │
    ├─► 验证 session_id
    │
    ▼
ConversationHandler.HandleMessage("assistant", "sess-123", "你好")
    │
    └─► ... (同上)
```

---

## 6. 目录结构

### 6.1 apps/jackfish-background/

```
apps/jackfish-background/
├── main.go                     # 入口
├── config/
│   └── config.go               # 配置加载
├── app/
│   ├── conversation.go         # 对话处理（协调 VOS + Agent）
│   ├── session.go              # 会话管理
│   ├── prompt.go               # prompt 构建
│   └── agent_factory.go        # Agent 实例创建
├── api/
│   ├── server.go               # HTTP server
│   ├── handlers.go             # API handlers
│   └── middleware.go           # 认证、日志等中间件
├── gateway/
│   ├── manager.go              # 网关管理器
│   ├── feishu.go               # 飞书网关
│   └── telegram.go             # Telegram 网关
├── scheduler/
│   ├── scheduler.go            # 定时任务调度
│   └── tasks.go                # 预定义任务
└── infra/
    ├── audit.go                # 审计日志集成
    ├── health.go               # 健康检查
    └── shutdown.go             # 优雅关闭
```

### 6.2 packages/

```
packages/
├── vos/                        # 虚拟操作系统（独立）
│   ├── vos.go
│   ├── mount.go
│   ├── shell.go
│   ├── builtins/
│   └── mounts/
│
├── llm/                        # LLM 客户端（独立）
│   ├── client.go
│   ├── provider.go
│   └── providers/
│
├── agent/                      # Agent 核心（独立，只依赖 llm）
│   ├── agent.go
│   ├── tools.go
│   └── result.go
│
├── gateway/                    # IM 网关（独立）
│   ├── feishu/
│   └── telegram/
│
├── audit/                      # 审计日志（独立）
│
└── mounts/                     # VOS 挂载点（依赖 vos + 其他）
    ├── localfs/
    ├── sessionfs/
    ├── memoryfs/
    └── ...
```

---

## 7. API 设计

### 7.1 REST API

```
POST /api/v1/agents/:name/chat          # 发送消息给 Agent
GET  /api/v1/agents/:name/sessions      # 列出会话
GET  /api/v1/agents/:name/sessions/:id  # 获取会话详情

GET  /api/v1/mounts                     # 列出挂载点
POST /api/v1/mounts                     # 添加挂载点
DELETE /api/v1/mounts/:path             # 卸载

GET  /api/v1/health                     # 健康检查
```

### 7.2 配置文件

```yaml
# ~/.jackfish/background.yaml
server:
  http_addr: ":8080"
  grpc_addr: ":9090"

vos:
  root: "~/.jackfish/workspace"

defaults:
  llm:
    provider: "openai"
    model: "gpt-4o"

mounts:
  - path: "/mnt/local"
    type: "localfs"
    root: "~/documents"

  - path: "/mnt/notes"
    type: "mcp"
    command: "npx @docmost/mcp-server"
```

---

## 8. 关键设计决策

| 问题 | 决策 |
|------|------|
| Agent 状态 | 无状态，所有状态通过 VOS 文件持久化 |
| Agent 隔离 | 不同 Agent 的数据在各自 `/home/<name>` 下 |
| 工具执行 | 通过 VOS Shell，统一接口 |
| 会话管理 | 由上层应用负责，基于 VOS 文件存储 |
| 水平扩展 | Agent 无状态，可以多实例运行 |
| 调试 | 所有状态都是文件，直接 `ls`/`cat` 查看 |
| 自省 | LLM 可以自己读取历史、写入记忆 |

---

## 9. 与其他 App 的关系

```
                    ┌─────────────────┐
                    │ jackfish-desktop │
                    │ (桌面管理界面)    │
                    └────────┬────────┘
                             │ HTTP API
                             ▼
┌────────────────────────────────────────────────────────┐
│                jackfish-background                      │
│                (后台服务进程)                           │
└────────────────────────────────────────────────────────┘
                             ▲
         ┌───────────────────┼───────────────────┐
         │                   │                   │
         │ HTTP API          │ HTTP API          │ WebSocket
         │                   │                   │
┌────────┴────────┐ ┌────────┴────────┐ ┌────────┴────────┐
│  jackfish-cli   │ │  jackfish-tui   │ │  飞书/Telegram  │
│  (命令行客户端)  │ │  (TUI 客户端)   │ │  (外部渠道)     │
└─────────────────┘ └─────────────────┘ └─────────────────┘
```

---

## 10. 后续规划

1. **Phase 1**: 实现 `packages/agent/`
2. **Phase 2**: 实现 `apps/jackfish-background/` 核心协调逻辑
3. **Phase 3**: 实现 API Server
4. **Phase 4**: 实现 Gateway（飞书）
5. **Phase 5**: 实现 Scheduler（定时任务）
