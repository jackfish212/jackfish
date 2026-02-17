package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/jackfish212/jackfish/channels"
	"github.com/jackfish212/jackfish/llm"
	"github.com/jackfish212/jackfish/llm/providers/openai"
	vos "github.com/jackfish212/jackfish/vos"
	"github.com/jackfish212/jackfish/vlinux"
	"github.com/jackfish212/jackfish/vos/mounts"
)

var (
	appID            = flag.String("app-id", "", "Feishu App ID (or use FEISHU_APP_ID env)")
	appSecret        = flag.String("app-secret", "", "Feishu App Secret (or use FEISHU_APP_SECRET env)")
	verificationToken = flag.String("verify-token", "", "Feishu Verification Token (or use FEISHU_VERIFY_TOKEN env)")
	encryptKey       = flag.String("encrypt-key", "", "Feishu Encrypt Key (optional, for encrypted events)")
	openID           = flag.String("open-id", "", "Feishu Open ID for interactive mode (send messages to this user)")
)

// StreamBuffer 管理流式输出，带缓冲和定时刷新
// 逻辑：
// - Agent 非流式输出，每次 Write 写入 buffer
// - 5 秒内如果 buffer 有内容就批量发送
// - 5 秒内如果没有新消息就发送"执行中..."
// - Close 时发送所有剩余内容
type StreamBuffer struct {
	mu              sync.Mutex
	buffer          string        // 累积的内容
	client          *channels.FeishuClient
	msg             *channels.InboundMessage
	ctx             context.Context
	flushInterval   time.Duration
	lastWriteTime   time.Time
	flushTimer      *time.Timer
	done            chan struct{}
	sentExecuting   bool          // 是否已发送过"执行中..."
	hasUnflushed    bool          // 是否有未刷新的内容
}

// NewStreamBuffer 创建新的流缓冲区
func NewStreamBuffer(ctx context.Context, client *channels.FeishuClient, msg *channels.InboundMessage) *StreamBuffer {
	sb := &StreamBuffer{
		client:        client,
		msg:           msg,
		ctx:           ctx,
		flushInterval: 5 * time.Second,
		done:          make(chan struct{}),
	}
	// 启动定时刷新 goroutine
	go sb.flushLoop()
	return sb
}

// Write 写入内容到缓冲区
func (sb *StreamBuffer) Write(data string) {
	sb.mu.Lock()
	defer sb.mu.Unlock()

	sb.buffer += data
	sb.lastWriteTime = time.Now()
	sb.hasUnflushed = true
}

// flushLoop 定时刷新循环
func (sb *StreamBuffer) flushLoop() {
	ticker := time.NewTicker(sb.flushInterval)
	defer ticker.Stop()

	for {
		select {
		case <-sb.done:
			return
		case <-ticker.C:
			sb.tickFlush()
		}
	}
}

// tickFlush 定时器触发的刷新
func (sb *StreamBuffer) tickFlush() {
	sb.mu.Lock()

	// 检查是否已关闭
	select {
	case <-sb.done:
		sb.mu.Unlock()
		return
	default:
	}

	// 如果有未刷新的内容
	if sb.hasUnflushed {
		content := sb.buffer
		sb.buffer = ""
		sb.hasUnflushed = false
		sb.sentExecuting = false // 有新内容后，重置执行中状态
		sb.mu.Unlock()

		if err := sb.client.ReplyText(sb.ctx, sb.msg, content); err != nil {
			log.Printf("[Error] Failed to send buffered message: %v", err)
		} else {
			log.Printf("[Sent] Buffered message to %s: %s", sb.msg.GetReceiveID(), truncateString(content, 50))
		}
		return
	}

	// 没有新内容，检查是否需要发送"执行中..."
	if !sb.sentExecuting {
		sb.sentExecuting = true
		sb.mu.Unlock()

		if err := sb.client.ReplyText(sb.ctx, sb.msg, "执行中..."); err != nil {
			log.Printf("[Error] Failed to send 'executing' message: %v", err)
		} else {
			log.Printf("[Sent] Executing message to %s", sb.msg.GetReceiveID())
		}
		return
	}

	sb.mu.Unlock()
}

// Close 关闭缓冲区，刷新剩余内容
func (sb *StreamBuffer) Close() {
	close(sb.done)

	sb.mu.Lock()
	content := sb.buffer
	sb.buffer = ""
	sb.mu.Unlock()

	// 发送剩余内容
	if content != "" {
		if err := sb.client.ReplyText(sb.ctx, sb.msg, content); err != nil {
			log.Printf("[Error] Failed to send final buffered message: %v", err)
		} else {
			log.Printf("[Sent] Final buffered message to %s: %s", sb.msg.GetReceiveID(), truncateString(content, 50))
		}
	}
}

// Agent LLM Agent，使用 VOS 工具探索并回复
type Agent struct {
	v         *vos.VirtualOS
	shell     *vos.Shell
	llm       llm.Client
	config    *llm.ProviderConfig
	tools     []llm.Tool
	messages  []llm.Message
	msgMu     sync.Mutex
}

// NewAgent 创建新的 Agent
func NewAgent(v *vos.VirtualOS, llmClient llm.Client, config *llm.ProviderConfig) *Agent {
	shell := v.Shell("main")
	shell.Env.Set("PATH", "/bin:/tools")

	return &Agent{
		v:      v,
		shell:  shell,
		llm:    llmClient,
		config: config,
		tools:  []llm.Tool{createVOSShellTool()},
	}
}

// Process 处理用户消息并写入输出通道
// 使用非流式模式，每轮对话完成后批量写入 outputChan
func (a *Agent) Process(ctx context.Context, userMessage string, outputChan chan<- string) error {
	// 添加用户消息到历史
	a.msgMu.Lock()
	a.messages = append(a.messages, llm.Message{
		Role:    llm.RoleUser,
		Content: userMessage,
	})
	a.msgMu.Unlock()

	maxRounds := 10 // 最多 10 轮对话

	for round := 1; round <= maxRounds; round++ {
		// 发送请求到 LLM
		a.msgMu.Lock()
		messages := make([]llm.Message, len(a.messages))
		copy(messages, a.messages)
		a.msgMu.Unlock()

		req := llm.NewChatRequest(a.config.Model, messages).WithTools(a.tools)

		// 使用非流式输出（参考 llm-with-vos 示例）
		resp, err := a.llm.Chat(ctx, req)
		if err != nil {
			fmt.Printf("[Agent] LLM chat error: %v\n", err)
			return fmt.Errorf("chat failed: %w", err)
		}

		// 发送文本响应
		if resp.Message.Content != "" {
			outputChan <- resp.Message.Content
		}

		// 保存响应
		a.msgMu.Lock()
		a.messages = append(a.messages, resp.Message)
		a.msgMu.Unlock()

		// 检查是否有工具调用
		if len(resp.Message.ToolCalls) == 0 {
			// 没有工具调用，完成
			close(outputChan)
			return nil
		}

		// 执行工具调用
		var toolResults strings.Builder
		toolResults.WriteString(fmt.Sprintf("\n[工具调用，共 %d 个]\n", len(resp.Message.ToolCalls)))
		for i, tc := range resp.Message.ToolCalls {
			toolResults.WriteString(fmt.Sprintf("%d. %s\n", i+1, tc.Name))

			commandArg, ok := tc.Args["command"].(string)
			if !ok {
				toolResults.WriteString("   错误: 无效的命令参数\n")
				continue
			}

			toolResults.WriteString(fmt.Sprintf("   命令: %s\n", commandArg))

			// 执行命令
			result := a.executeShellCommand(ctx, commandArg)
			toolResults.WriteString(fmt.Sprintf("   结果:\n%s\n", indentText(result, "   ")))

			// 将工具执行结果添加到消息历史
			a.msgMu.Lock()
			a.messages = append(a.messages, llm.Message{
				Role:    llm.RoleTool,
				ToolID:  tc.ID,
				Content: result,
			})
			a.msgMu.Unlock()
		}

		// 批量发送工具调用结果
		outputChan <- toolResults.String()
	}

	close(outputChan)
	return nil
}

// Reset 重置对话历史
func (a *Agent) Reset() {
	a.msgMu.Lock()
	defer a.msgMu.Unlock()

	a.messages = []llm.Message{
		{
			Role: llm.RoleSystem,
			Content: `你是一个虚拟文件系统的探索助手。你可以使用 shell 工具来执行命令并探索文件系统。

你的任务是：
1. 理解用户的问题
2. 使用 shell 工具探索虚拟文件系统
3. 根据探索结果回答用户的问题
4. 如果无法找到答案，诚实地告知用户

可用的命令：
- ls [path]: 列出目录内容
- read/cat <path>: 读取文件内容
- stat <path>: 查看文件/目录信息
- search/grep <query>: 搜索文件
- cd [path]: 切换目录
- pwd: 显示当前目录
- mount: 列出挂载点

请用简洁、清晰的方式回答用户的问题。在探索过程中，简要报告你执行的操作和发现。`,
		},
	}
}

// executeShellCommand 执行 VOS Shell 命令
func (a *Agent) executeShellCommand(ctx context.Context, command string) string {
	result := a.shell.Execute(ctx, command)
	if result.Code != 0 {
		return fmt.Sprintf("Error (exit code %d): %s", result.Code, result.Output)
	}
	return result.Output
}

// createVOSShellTool 将 VOS Shell 命令包装为 LLM Tool
func createVOSShellTool() llm.Tool {
	return llm.Tool{
		Name:        "shell",
		Description: "Execute VOS shell commands to explore the virtual filesystem. Available commands: ls, read, cat, stat, search, grep, cd, pwd, mount. Examples: 'ls /', 'read /docs/readme.md', 'search .md', 'stat /tools/greet'",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"command": map[string]any{
					"type":        "string",
					"description": "The shell command to execute. Examples: 'ls /', 'read /docs/readme.md', 'stat /tools/greet', 'search .md', 'cd /docs', 'pwd'",
				},
			},
			"required": []string{"command"},
		},
	}
}

// setupDemoVOS 创建一个包含示例内容的 VOS 实例
func setupDemoVOS() *vos.VirtualOS {
	v := vos.New()
	vlinux.Configure(v)

	// 1. 挂载文档目录（内存文件系统）
	docs := mounts.NewMemFS(vos.PermRW)
	docs.AddFile("readme.md", []byte(`# VOS 虚拟操作系统

VOS (Virtual Operating System) 是一个统一的虚拟文件系统接口。

## 核心特性

- **统一的挂载点管理**: 将不同的存储后端挂载到统一的路径树
- **多种存储后端支持**: 本地文件系统、内存文件系统、远程存储等
- **权限控制**: 支持读、写、执行权限
- **可执行函数支持**: 将 Go 函数注册为可执行的"二进制文件"
- **Shell 命令行界面**: 提供类 Unix 的命令行操作体验
- **搜索功能**: 跨挂载点的文件搜索

## 使用场景

- 构建 AI Agent 的工具系统
- 统一管理多种数据源
- 创建虚拟的可执行环境
- 实现类似容器的隔离环境
`), vos.PermRO)

	docs.AddFile("architecture.md", []byte(`# VOS 架构设计

## 核心组件

### 1. VirtualOS
顶层协调器，提供统一的操作接口：
- Mount/Unmount: 挂载点管理
- Stat/List: 文件元数据和列表查询
- Open/Write: 文件读写
- Exec: 执行可执行文件
- Search: 跨挂载点搜索

### 2. MountTable
挂载表管理，负责：
- 路径解析和最长前缀匹配
- 虚拟目录生成
- 并发安全

### 3. Provider 接口
存储提供者的最小接口：
- Stat(path) - 获取文件元数据
- List(path) - 列出目录内容

### 4. 可选能力接口
通过类型断言动态检测：
- Readable: 支持读取文件内容
- Writable: 支持写入文件
- Executable: 支持执行
- Searchable: 支持搜索

### 5. Shell
命令行界面，提供：
- 内置命令 (ls, cd, pwd, read, write, stat, search, mount)
- 路径执行 (直接执行 /bin/xxx)
- 管道支持 (cmd1 | cmd2)

## 设计哲学

1. **Unix 哲学**: Everything is a file
2. **能力检测**: 运行时类型断言，而非编译时接口约束
3. **最小接口**: Provider 只需实现 Stat 和 List
4. **路径为王**: 通过路径统一访问所有资源
`), vos.PermRO)

	v.Mount("/docs", docs)

	// 2. 挂载示例数据目录
	data := mounts.NewMemFS(vos.PermRW)
	data.AddFile("users.json", []byte(`[
  {
    "id": 1,
    "name": "Alice",
    "role": "admin",
    "email": "alice@example.com"
  },
  {
    "id": 2,
    "name": "Bob",
    "role": "developer",
    "email": "bob@example.com"
  },
  {
    "id": 3,
    "name": "Charlie",
    "role": "designer",
    "email": "charlie@example.com"
  }
]`), vos.PermRO)

	data.AddFile("config.yaml", []byte(`server:
  host: localhost
  port: 8080
  debug: true

database:
  driver: postgres
  host: localhost
  port: 5432
  name: mydb
  username: admin

features:
  - authentication
  - logging
  - monitoring
`), vos.PermRO)

	v.Mount("/data", data)

	// 3. 挂载可执行函数目录（FuncFS）
	funcFS := mounts.NewFuncFS()

	funcFS.RegisterFunc("greet", func(_ context.Context, args []string, stdin string) (string, error) {
		name := "World"
		if len(args) > 0 {
			name = strings.Join(args, " ")
		}
		return fmt.Sprintf("Hello, %s! Welcome to VOS!", name), nil
	}, mounts.FuncMeta{
		Description: "向某人问好",
		Usage:       "greet [name]",
	})

	funcFS.RegisterFunc("echo", func(_ context.Context, args []string, stdin string) (string, error) {
		result := strings.Join(args, " ")
		if stdin != "" {
			result = stdin
		}
		return result, nil
	}, mounts.FuncMeta{
		Description: "回显输入的参数或标准输入",
		Usage:       "echo [text...]",
	})

	v.Mount("/tools", funcFS)

	// 4. 挂载系统信息目录
	system := mounts.NewMemFS(vos.PermRO)
	system.AddFile("version.txt", []byte(`VOS Version 1.0.0
Build: 2024-02-15
Go Version: 1.24.0
`), vos.PermRO)

	v.Mount("/system", system)

	// 5. 挂载临时目录（可写）
	tmp := mounts.NewMemFS(vos.PermRW)
	v.Mount("/tmp", tmp)

	return v
}

// loadConfig 从项目根目录加载配置文件
func loadConfig() (*llm.ProviderConfig, error) {
	configPaths := []string{
		"config.json",
		filepath.Join(filepath.Dir(os.Args[0]), "config.json"),
		filepath.Join(filepath.Dir(os.Args[0]), "..", "config.json"),
		"../../config.json",
	}

	var configData []byte
	var err error
	for _, p := range configPaths {
		configData, err = os.ReadFile(p)
		if err == nil {
			break
		}
	}
	if err != nil {
		return nil, fmt.Errorf("读取配置文件失败（尝试了 %v）: %w", configPaths, err)
	}

	var cfg struct {
		DefaultProvider string                         `json:"default_provider"`
		Providers       map[string]*llm.ProviderConfig `json:"providers"`
	}

	if err := json.Unmarshal(configData, &cfg); err != nil {
		return nil, fmt.Errorf("解析配置文件失败: %w", err)
	}

	providerConfig, ok := cfg.Providers[cfg.DefaultProvider]
	if !ok {
		return nil, fmt.Errorf("配置中未找到默认提供商 '%s'", cfg.DefaultProvider)
	}

	return providerConfig, nil
}

func main() {
	flag.Parse()

	// 从环境变量读取配置
	appID := getEnv(*appID, "FEISHU_APP_ID")
	appSecret := getEnv(*appSecret, "FEISHU_APP_SECRET")
	verificationToken := getEnv(*verificationToken, "FEISHU_VERIFY_TOKEN")
	encryptKey := getEnv(*encryptKey, "FEISHU_ENCRYPT_KEY")
	openID := getEnv(*openID, "FEISHU_OPEN_ID")

	// 验证必需参数
	if appID == "" || appSecret == "" {
		log.Fatal("Error: app-id and app-secret are required")
	}

	// 创建飞书客户端
	client, err := channels.NewFeishuClient(appID, appSecret, verificationToken, encryptKey)
	if err != nil {
		log.Fatalf("Failed to create Feishu client: %v", err)
	}

	// 加载 LLM 配置
	log.Printf("[Info] Loading LLM config...")
	config, err := loadConfig()
	if err != nil {
		log.Printf("[Warning] Failed to load LLM config: %v", err)
		log.Printf("[Info] Agent features will be disabled")
	}

	// 创建 LLM 客户端
	var llmClient llm.Client
	var agent *Agent

	if config != nil {
		log.Printf("[Info] Creating LLM client with provider=%s, model=%s", config.Provider, config.Model)
		llmClient, err = openai.New(config)
		if err != nil {
			log.Printf("[Warning] Failed to create LLM client: %v", err)
			log.Printf("[Info] Agent features will be disabled")
		} else {
			// 设置 VOS
			log.Printf("[Info] Setting up VOS...")
			v := setupDemoVOS()
			agent = NewAgent(v, llmClient, config)
			agent.Reset()
			log.Printf("[Info] Agent initialized with VOS successfully")
		}
	} else {
		log.Printf("[Info] LLM config is nil, Agent features disabled")
	}

	// 如果提供了 open_id，进入交互模式
	if openID != "" {
		runInteractiveMode(client, agent, openID)
		return
	}

	// 否则运行 WebSocket 监听模式
	runWebSocketMode(client, agent)
}

// runInteractiveMode 运行交互模式
func runInteractiveMode(client *channels.FeishuClient, agent *Agent, openID string) {
	log.Printf("[Interactive Mode] Sending messages to Open ID: %s", openID)
	if agent == nil {
		log.Printf("[Warning] Agent is not initialized in interactive mode")
	} else {
		log.Printf("[Info] Agent is available in interactive mode")
	}
	log.Printf("[Info] Type your message and press Enter to send")
	log.Printf("[Info] Type 'quit' or 'exit' to stop")
	log.Printf("[Info] Press Ctrl+C to stop")

	ctx := context.Background()
	reader := bufio.NewReader(os.Stdin)

	// 设置消息处理器
	client.SetMessageHandler(func(msg *channels.InboundMessage) {
		log.Printf("[Received] Sender: %s | Chat: %s | ChatType: %s | Content: %s",
			msg.SenderID, msg.ChatID, msg.ChatType, msg.Content)

		if agent == nil {
			// 没有配置 Agent，简单回复
			log.Printf("[Warning] Agent is not initialized, falling back to simple reply")
			response := "收到: " + msg.Content
			if err := client.ReplyText(context.Background(), msg, response); err != nil {
				log.Printf("[Error] Failed to send reply: %v", err)
			} else {
				log.Printf("[Sent] Simple reply: %s", response)
			}
			return
		}

		log.Printf("[Info] Agent processing message: %s", msg.Content)
		// 使用 Agent 处理消息
		go handleAgentMessage(ctx, client, msg, agent)
	})

	// 尝试启动 WebSocket 监听
	if err := client.Start(ctx); err != nil {
		log.Printf("[Warning] Failed to start WebSocket: %v", err)
		log.Printf("[Info] Continuing in send-only mode")
	} else {
		log.Printf("[Info] WebSocket listener started")
	}

	// 消息发送循环
	for {
		fmt.Print("> ")
		text, err := reader.ReadString('\n')
		if err != nil {
			log.Printf("[Error] Failed to read input: %v", err)
			continue
		}

		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}

		if text == "quit" || text == "exit" {
			log.Println("[Exiting] Goodbye!")
			break
		}

		// 发送消息
		if err := client.Send(ctx, openID, channels.ReceiveIDTypeOpenID, channels.MsgTypeText, text); err != nil {
			log.Printf("[Error] Failed to send message: %v", err)
		} else {
			log.Printf("[Sent] To %s: %s", openID, text)
		}
	}

	client.Stop()
}

// runWebSocketMode 运行 WebSocket 监听模式
func runWebSocketMode(client *channels.FeishuClient, agent *Agent) {
	// 设置消息处理器
	client.SetMessageHandler(func(msg *channels.InboundMessage) {
		log.Printf("[Received] Sender: %s | Chat: %s | ChatType: %s | Content: %s",
			msg.SenderID, msg.ChatID, msg.ChatType, msg.Content)

		if agent == nil {
			// 没有配置 Agent，简单回复
			log.Printf("[Warning] Agent is not initialized, falling back to simple reply")
			response := "收到: " + msg.Content
			if err := client.ReplyText(context.Background(), msg, response); err != nil {
				log.Printf("[Error] Failed to send reply: %v", err)
			} else {
				log.Printf("[Sent] Simple reply: %s", response)
			}
			return
		}

		log.Printf("[Info] Agent processing message: %s", msg.Content)
		// 使用 Agent 处理消息
		go handleAgentMessage(context.Background(), client, msg, agent)
	})

	// 启动 WebSocket 连接
	ctx := context.Background()
	log.Printf("[Starting] WebSocket connection to Feishu...")
	log.Printf("[Info] Send a message to the bot in Feishu, and the agent will explore VOS and reply")
	log.Printf("[Info] Press Ctrl+C to stop")

	if err := client.Start(ctx); err != nil {
		log.Fatalf("Failed to start WebSocket: %v", err)
	}

	// 等待中断信号
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	<-sigCh

	log.Println("[Stopping] Shutting down...")
	client.Stop()
	log.Println("[Stopped] Bye!")
}

// handleAgentMessage 使用 Agent 处理消息
func handleAgentMessage(ctx context.Context, client *channels.FeishuClient, msg *channels.InboundMessage, agent *Agent) {
	log.Printf("[Agent] Starting to process message from %s", msg.SenderID)

	// 创建流缓冲区
	buffer := NewStreamBuffer(ctx, client, msg)
	defer buffer.Close()

	// 创建输出通道
	outputChan := make(chan string)

	// 使用 WaitGroup 等待 goroutine 完成
	var wg sync.WaitGroup
	wg.Add(1)

	// 启动发送 goroutine
	go func() {
		defer wg.Done()
		log.Printf("[Agent] Output writer started")
		for content := range outputChan {
			log.Printf("[Agent] Writing to buffer: %s", truncateString(content, 30))
			buffer.Write(content)
		}
		log.Printf("[Agent] Output writer finished")
	}()

	// 处理消息
	log.Printf("[Agent] Calling agent.Process()")
	if err := agent.Process(ctx, msg.Content, outputChan); err != nil {
		log.Printf("[Error] Agent processing failed: %v", err)
		buffer.Write(fmt.Sprintf("\n[处理错误: %v]", err))
	}
	log.Printf("[Agent] Finished processing message")

	// 等待 goroutine 完全消费完 outputChan
	wg.Wait()
	log.Printf("[Agent] Output writer goroutine exited")
}

// getEnv 从标志值或环境变量获取配置
func getEnv(flagValue, envKey string) string {
	if flagValue != "" {
		return flagValue
	}
	return os.Getenv(envKey)
}

// indentText 为文本添加缩进
func indentText(text string, indent string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = indent + line
	}
	return strings.Join(lines, "\n")
}

// truncateString 截断字符串
func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
