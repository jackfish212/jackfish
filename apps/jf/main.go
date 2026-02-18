package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackfish212/jackfish/bus"
	"github.com/jackfish212/jackfish/channels"
	"github.com/jackfish212/jackfish/config"
)

var (
	appID             = flag.String("app-id", "", "Feishu App ID (or use FEISHU_APP_ID env)")
	appSecret         = flag.String("app-secret", "", "Feishu App Secret (or use FEISHU_APP_SECRET env)")
	verificationToken = flag.String("verify-token", "", "Feishu Verification Token (or use FEISHU_VERIFY_TOKEN env)")
	encryptKey        = flag.String("encrypt-key", "", "Feishu Encrypt Key (optional, for encrypted events)")
	configPath        = flag.String("config", "", "Config file path")
	interactive       = flag.Bool("i", false, "Run in interactive mode")
	terminalMode      = flag.Bool("terminal", false, "Run in terminal channel mode (local CLI)")
	dataDir           = flag.String("data_dir", "", "Data directory (default: ~/.jf)")
	logLevel          = flag.String("log-level", "", "Log level: debug, info, warn, error (default: info)")
)

// initLogger 初始化全局日志器
// 支持通过 level 参数控制日志级别
// debug 级别会显示源码位置（文件名:行号）
func initLogger(level string) {
	var lvl slog.Level
	switch strings.ToLower(level) {
	case "debug":
		lvl = slog.LevelDebug
	case "info":
		lvl = slog.LevelInfo
	case "warn":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}

	// debug 级别显示源码位置
	opts := &slog.HandlerOptions{
		Level:     lvl,
		AddSource: lvl == slog.LevelDebug, // debug 模式显示源码位置
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			// 格式化时间
			if a.Key == slog.TimeKey {
				if t, ok := a.Value.Any().(time.Time); ok {
					a.Value = slog.StringValue(t.Format("2006-01-02T15:04:05.000"))
				}
			}
			// 简化源码路径，只显示相对于项目根目录的路径
			if a.Key == slog.SourceKey {
				if src, ok := a.Value.Any().(*slog.Source); ok {
					// 提取关键路径部分
					shortPath := src.File
					// 尝试提取 apps/jf 或 packages/xxx 部分
					if idx := strings.Index(shortPath, "apps/"); idx != -1 {
						shortPath = shortPath[idx:]
					} else if idx := strings.Index(shortPath, "packages/"); idx != -1 {
						shortPath = shortPath[idx:]
					}
					a.Value = slog.StringValue(fmt.Sprintf("%s:%d", shortPath, src.Line))
				}
			}
			return a
		},
	}
	handler := slog.NewTextHandler(os.Stderr, opts)
	logger := slog.New(handler)

	// 设置为默认 logger
	slog.SetDefault(logger)

	// 同时设置标准 log 的输出，保持兼容性
	log.SetOutput(os.Stderr)
}

func main() {
	flag.Parse()

	// 初始化日志
	logLevelEnv := os.Getenv("LOG_LEVEL")
	effectiveLogLevel := *logLevel
	if effectiveLogLevel == "" {
		effectiveLogLevel = logLevelEnv
	}
	initLogger(effectiveLogLevel)

	slog.Info("=== JF - Jack Fish ===")
	slog.Info("一个整合消息通道、VOS 和 LLM Agent 的常驻程序")

	// 设置 data_dir
	config.SetDataDir(*dataDir)
	slog.Info("Using data_dir", "path", config.GetDataDir())

	// 加载配置
	cfg, err := config.LoadConfig()
	if err != nil {
		slog.Warn("Failed to load config, using default", "error", err)
		cfg = config.DefaultConfig()
	}

	// 检查是否有协议配置
	if !cfg.HasModels() {
		slog.Info("首次启动，未找到协议配置，进入交互式配置...")
		reader := bufio.NewReader(os.Stdin)
		cfg, err = InteractiveConfig(cfg, reader)
		if err != nil {
			log.Fatalf("交互式配置失败: %v", err)
		}
	}

	// 检查 agent name 是否有重复
	if err := checkDuplicateAgentNames(cfg); err != nil {
		log.Fatalf("Config error: %v", err)
	}

	// ============================================================================
	// 创建 MessageBus（消息总线）
	// ============================================================================
	msgBus := bus.New()
	defer msgBus.Close()
	slog.Info("MessageBus 创建完成")

	// ============================================================================
	// Phase 1: VOS 初始化
	// ============================================================================
	v, rootFS, err := initVOS()
	if err != nil {
		log.Fatalf("Failed to init VOS: %v", err)
	}

	// ============================================================================
	// Phase 1.5: Cron 初始化（传入 msgBus，Cron 可通过 bus 推送执行结果）
	// ============================================================================
	cronEngine, err := initCron(v, msgBus, rootFS)
	if err != nil {
		log.Fatalf("Failed to init Cron: %v", err)
	}

	// ============================================================================
	// Phase 2: Agent 初始化
	// ============================================================================
	providerMgr := NewProviderManager()

	agentMgr, err := initAgents(v, cfg, providerMgr)
	if err != nil {
		log.Fatalf("Failed to init Agents: %v", err)
	}

	// ============================================================================
	// Phase 3: Channel 初始化
	// ============================================================================
	clients, err := initChannels(cfg, *terminalMode)
	if err != nil {
		log.Fatalf("Failed to init Channels: %v", err)
	}

	// ============================================================================
	// 启动服务
	// ============================================================================

	// 全局 context，用于协调 graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 启动 Cron 调度循环
	cronEngine.Start(ctx)
	defer cronEngine.Stop()

	// 获取默认用户目录（用于设置 Shell 工作目录）
	vosHomePath := ""
	user := ""
	agents := agentMgr.ListAgents()
	if len(agents) > 0 {
		user = agents[0].Name
		vosHomePath = "/home/" + user
	}

	// 创建 Shell 命令封装
	shellCmds := NewShellCommands(v, user, vosHomePath, agentMgr, providerMgr, cfg)

	// 构建 channelKey → Channel 的映射，供 outbound dispatcher 使用
	clientMap := make(map[string]channels.Channel)

	// 确定当前通道类型和 key 前缀
	var channelType string
	var channelPrefix string
	if *terminalMode {
		channelType = "terminal"
		channelPrefix = "terminal"
	} else {
		channelType = "feishu"
		channelPrefix = "feishu"
	}

	// 为每个客户端设置消息处理器并启动监听
	var interactiveFeishuClient *channels.FeishuClient
	for _, client := range clients {
		// 根据通道类型设置消息处理器
		currentChannelType := channelType
		currentChannelPrefix := channelPrefix

		// 检查是否是 FeishuClient（用于交互模式）
		if feishuClient, ok := client.(*channels.FeishuClient); ok {
			interactiveFeishuClient = feishuClient
			currentChannelType = "feishu"
			currentChannelPrefix = "feishu"
		}

		// 客户端收到消息后发布到 bus inbound
		client.SetMessageHandler(func(msg *channels.InboundMessage) {
			msgBus.PublishInbound(bus.InboundMessage{
				Channel:    currentChannelType,
				ChatID:     msg.ChatID,
				ChatType:   msg.ChatType,
				SenderID:   msg.SenderID,
				SenderName: msg.SenderName,
				Content:    msg.Content,
				MessageID:  msg.MessageID,
				ChannelKey: currentChannelPrefix + ":" + msg.ChatID,
				Metadata:   msg.Metadata,
			})
		})

		// 将 client 注册到 map
		clientMap[currentChannelPrefix] = client

		// 启动客户端（后台运行）
		go func(c channels.Channel) {
			if err := c.Start(ctx); err != nil {
				slog.Warn("Failed to start client", "error", err)
			}
		}(client)
	}

	// 启动 inbound 消费循环：从 bus 取入站消息，交给 Router 处理
	// 每个 Router 只处理属于自己 client 的消息
	go func() {
		// 目前只有一个 router（对应第一个 client）
		router := NewMessageRouter(agentMgr, shellCmds, clients[0], channelPrefix, msgBus)
		for {
			msg, ok := msgBus.ConsumeInbound(ctx)
			if !ok {
				return
			}
			router.HandleBusMessage(&msg)
		}
	}()

	// 启动 outbound dispatcher：从 bus 取出站消息，通过对应 Channel 发送
	go runOutboundDispatcher(ctx, msgBus, clientMap)

	// 终端模式
	if *terminalMode {
		runTerminalMode(ctx, clients)
		return
	}

	// 如果是交互模式
	if *interactive || os.Getenv("FEISHU_OPEN_ID") != "" {
		runInteractiveMode(interactiveFeishuClient)
		return
	}

	// 运行 WebSocket 监听模式（等待所有客户端）
	runWebSocketMode(clients)
}

// ============================================================================
// 运行模式函数
// ============================================================================

// runInteractiveMode 运行交互模式
func runInteractiveMode(client *channels.FeishuClient) {
	if client == nil {
		log.Fatal("Feishu client is required for interactive mode")
	}

	openID := os.Getenv("FEISHU_OPEN_ID")
	if openID == "" {
		log.Fatal("FEISHU_OPEN_ID is required for interactive mode")
	}

	slog.Info("Interactive Mode: Sending messages to Open ID", "open_id", openID)
	slog.Info("Type your message and press Enter to send")
	slog.Info("Type 'quit' or 'exit' to stop")

	ctx := context.Background()
	reader := bufio.NewReader(os.Stdin)

	// 尝试启动 WebSocket 监听
	if err := client.Start(ctx); err != nil {
		slog.Warn("Failed to start WebSocket", "error", err)
	} else {
		slog.Info("WebSocket listener started")
	}

	// 消息发送循环
	for {
		fmt.Print("> ")
		text, err := reader.ReadString('\n')
		if err != nil {
			slog.Error("Failed to read input", "error", err)
			continue
		}

		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}

		if text == "quit" || text == "exit" {
			slog.Info("Exiting: Goodbye!")
			break
		}

		// 发送消息
		if err := client.Send(ctx, openID, channels.ReceiveIDTypeOpenID, channels.MsgTypeText, text); err != nil {
			slog.Error("Failed to send message", "error", err)
		} else {
			slog.Info("Sent message", "to", openID, "content", text)
		}
	}

	client.Stop()
}

// runTerminalMode 运行终端模式
func runTerminalMode(ctx context.Context, clients []channels.Channel) {
	slog.Info("Terminal Mode: Start chatting with the Agent")
	slog.Info("Type your message and press Enter to send")
	slog.Info("Type 'quit' or 'exit' to stop, Ctrl+C to interrupt")

	// 等待中断信号或客户端停止
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)

	// 等待客户端停止（TerminalClient 会在收到 exit/quit 或 EOF 时停止）
	stopped := make(chan struct{})
	go func() {
		// 等待 context 取消或所有客户端停止
		<-ctx.Done()
		close(stopped)
	}()

	select {
	case <-sigCh:
		slog.Info("Received interrupt signal")
	case <-stopped:
		slog.Debug("Context cancelled")
	}

	slog.Info("Stopping: Shutting down...")
	for _, client := range clients {
		client.Stop()
	}
	slog.Info("Stopped: Bye!")
}

// runWebSocketMode 运行 WebSocket 监听模式
func runWebSocketMode(clients []channels.Channel) {
	slog.Info("Starting WebSocket connections to Feishu", "count", len(clients))
	slog.Info("Send a message to the bot to start chatting")
	slog.Info("Press Ctrl+C to stop")

	// 等待中断信号
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	<-sigCh

	slog.Info("Stopping: Shutting down...")
	for _, client := range clients {
		client.Stop()
	}
	slog.Info("Stopped: Bye!")
}
