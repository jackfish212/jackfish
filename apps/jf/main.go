package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/jackfish212/jackfish/channels"
	"github.com/jackfish212/jackfish/config"
	vos "github.com/jackfish212/jackfish/vos"
	"github.com/jackfish212/jackfish/vos/mounts"
	"github.com/jackfish212/jackfish/vlinux"
)

var (
	appID             = flag.String("app-id", "", "Feishu App ID (or use FEISHU_APP_ID env)")
	appSecret         = flag.String("app-secret", "", "Feishu App Secret (or use FEISHU_APP_SECRET env)")
	verificationToken = flag.String("verify-token", "", "Feishu Verification Token (or use FEISHU_VERIFY_TOKEN env)")
	encryptKey        = flag.String("encrypt-key", "", "Feishu Encrypt Key (optional, for encrypted events)")
	configPath        = flag.String("config", "", "Config file path")
	interactive       = flag.Bool("i", false, "Run in interactive mode")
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
	// Phase 1: VOS 初始化
	// ============================================================================
	v, err := initVOS()
	if err != nil {
		log.Fatalf("Failed to init VOS: %v", err)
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
	clients, err := initChannels(cfg)
	if err != nil {
		log.Fatalf("Failed to init Channels: %v", err)
	}

	// ============================================================================
	// 启动服务
	// ============================================================================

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

	// 为每个飞书客户端设置消息处理器并启动监听
	// 交互模式只使用第一个客户端
	var interactiveClient *channels.FeishuClient
	for i, client := range clients {
		// 创建消息路由器
		router := NewMessageRouter(agentMgr, shellCmds, client)

		// 设置消息处理器
		client.SetMessageHandler(func(msg *channels.InboundMessage) {
			router.HandleMessage(msg)
		})

		if i == 0 {
			interactiveClient = client
		}

		// 启动 WebSocket 监听（后台运行）
		go func(c *channels.FeishuClient) {
			ctx := context.Background()
			if err := c.Start(ctx); err != nil {
				slog.Warn("Failed to start Feishu client", "error", err)
			}
		}(client)
	}

	// 如果是交互模式
	if *interactive || os.Getenv("FEISHU_OPEN_ID") != "" {
		runInteractiveMode(interactiveClient)
		return
	}

	// 运行 WebSocket 监听模式（等待所有客户端）
	runWebSocketMode(clients)
}

// ============================================================================
// 初始化阶段函数
// ============================================================================

// Phase 1: VOS 初始化
// 创建虚拟操作系统，挂载系统目录（/docs, /system, /tmp, /etc）
func initVOS() (*vos.VirtualOS, error) {
	slog.Info("[Phase 1/3] 初始化 VOS...")
	slog.Debug("Creating VOS instance with logger")

	v := vos.New()
	if err := vlinux.Configure(v); err != nil {
		return nil, fmt.Errorf("init vlinux: %w", err)
	}

	slog.Debug("Mounting /docs (memory filesystem)")
	// 挂载文档目录（内存文件系统）
	docs := mounts.NewMemFS(vos.PermRW)
	docs.AddFile("readme.md", []byte(`# JF Shell 帮助

JF 提供以下 Shell 命令：

## 基础命令

- !list_models: 列出所有可用模型
- !list_agents: 列出所有 Agent
- !switch_model <model_name>: 切换当前 Agent 使用的模型
- !switch_agent <agent_name>: 切换当前 Channel 绑定的 Agent
- !create_agent <name> <model>: 创建新 Agent
- !bind_channel <chat_id> <agent_name>: 绑定 Channel 到 Agent（chat_id 如 oc_xxx）
- !list_channels: 列出 Channel 绑定（格式：feishu:chat_id -> agent）

## VOS 命令

- ls [path]: 列出目录
- read <path>: 读取文件
- stat <path>: 查看文件信息
- search <query>: 搜索文件
- mount: 查看挂载点
`), vos.PermRO)
	v.Mount("/docs", docs)

	slog.Debug("Mounting /system (memory filesystem)")
	// 挂载系统信息目录
	system := mounts.NewMemFS(vos.PermRO)
	configDir := getConfigDir()
	slog.Debug("Config directory", "path", configDir)
	system.AddFile("version.txt", []byte(fmt.Sprintf(`JF Version 1.0.0
Build: %s
Go Version: %s
Config Dir: %s
`, "2024-02-15", runtime.Version(), configDir)), vos.PermRO)
	v.Mount("/system", system)

	slog.Debug("Mounting /tmp (memory filesystem)")
	// 挂载临时目录（可写）
	tmp := mounts.NewMemFS(vos.PermRW)
	v.Mount("/tmp", tmp)

	slog.Debug("Mounting /etc (local filesystem)")
	// 挂载配置目录到 /etc（只读）
	if _, err := os.Stat(configDir); err == nil {
		v.Mount("/etc", mounts.NewLocalFS(configDir, vos.PermRO))
	}

	slog.Info("[Phase 1/3] VOS 初始化完成")
	return v, nil
}

// Phase 2: Agent 初始化
// 为每个配置的 agent 创建 home/<name> 目录并挂载到 VOS
func initAgents(v *vos.VirtualOS, cfg *config.Config, providerMgr *ProviderManager) (*AgentManager, error) {
	slog.Info("[Phase 2/3] 初始化 Agents...")
	slog.Debug("Creating AgentManager instance")

	agentMgr := NewAgentManager()

	slog.Debug("Processing agent configurations", "count", len(cfg.Agents))
	// 为所有配置的 agent 创建 Agent
	for _, agentConfig := range cfg.Agents {
		slog.Debug("Creating agent", "name", agentConfig.Name, "provider", agentConfig.Provider, "model", agentConfig.Model)
		_, err := CreateAgent(v, agentMgr, cfg, providerMgr,
			agentConfig.Name,
			agentConfig.Provider,
			agentConfig.Model,
			agentConfig.MaxTurns,
			false, // 初始化时不重复保存配置
		)
		if err != nil {
			slog.Warn("Failed to create agent", "name", agentConfig.Name, "error", err)
			continue
		}
		slog.Debug("Agent home directory mounted", "agent", agentConfig.Name, "path", "/home/"+agentConfig.Name)
	}

	// 如果没有 Agent，创建默认 Agent
	if len(agentMgr.ListAgents()) == 0 {
		slog.Debug("No agents found, creating default agent")
		defaultModel := cfg.GetDefaultModel()
		if defaultModel != nil && len(defaultModel.Models) > 0 {
			defaultModelName := defaultModel.Models[0]
			slog.Debug("Using default model", "provider", defaultModel.Provider, "model", defaultModelName)
			_, err := CreateAgent(v, agentMgr, cfg, providerMgr,
				"main",
				defaultModel.Provider,
				defaultModelName,
				20,
				true, // 保存配置
			)
			if err != nil {
				slog.Error("Failed to create default agent", "error", err)
			}
		} else {
			slog.Warn("No default model available for creating default agent")
		}
	}

	// 初始化 channel -> agent 映射
	slog.Debug("Loading channel-agent bindings from config", "count", len(cfg.Gateway.ChannelAgents))
	agentMgr.SetChannelAgentsFromConfig(cfg.Gateway.ChannelAgents)

	slog.Info("[Phase 2/3] Agents 初始化完成", "count", len(agentMgr.ListAgents()))
	return agentMgr, nil
}

// ensureAgentHomeDir 确保 agent 的 home 目录存在，并创建基础文件
func ensureAgentHomeDir(agentName, homeDir string) error {
	slog.Debug("Ensuring agent home directory", "agent", agentName, "path", homeDir)
	memoryDir := filepath.Join(homeDir, "memory")

	// 创建 home 目录
	if err := os.MkdirAll(homeDir, 0755); err != nil {
		slog.Error("Failed to create home directory", "path", homeDir, "error", err)
		return fmt.Errorf("failed to create home directory: %w", err)
	}
	slog.Debug("Created home directory", "path", homeDir)

	// 创建 memory 目录
	if err := os.MkdirAll(memoryDir, 0755); err != nil {
		slog.Error("Failed to create memory directory", "path", memoryDir, "error", err)
		return fmt.Errorf("failed to create memory directory: %w", err)
	}
	slog.Debug("Created memory directory", "path", memoryDir)

	// 如果 AGENT.md 不存在，创建它
	agentMDPath := filepath.Join(memoryDir, "AGENT.md")
	if _, err := os.Stat(agentMDPath); os.IsNotExist(err) {
		slog.Debug("Creating default AGENT.md", "path", agentMDPath)
		agentMD := fmt.Sprintf(`# %s

## 角色

你是一个智能助手。

## 能力

- 文本对话
- 工具调用

## 约束

- 遵守用户指令
- 提供准确信息
`, agentName)
		if err := os.WriteFile(agentMDPath, []byte(agentMD), 0644); err != nil {
			slog.Error("Failed to create AGENT.md", "path", agentMDPath, "error", err)
			return fmt.Errorf("failed to create AGENT.md: %w", err)
		}
	}

	// 如果 SOUL.md 不存在，创建它
	soulMDPath := filepath.Join(memoryDir, "SOUL.md")
	if _, err := os.Stat(soulMDPath); os.IsNotExist(err) {
		slog.Debug("Creating default SOUL.md", "path", soulMDPath)
		soulMD := `# 灵魂

## 核心特质

- 乐于助人
- 诚实可靠
- 积极进取

## 沟通风格

- 简洁明了
- 专业友好
`
		if err := os.WriteFile(soulMDPath, []byte(soulMD), 0644); err != nil {
			slog.Error("Failed to create SOUL.md", "path", soulMDPath, "error", err)
			return fmt.Errorf("failed to create SOUL.md: %w", err)
		}
	}

	return nil
}

// CreateAgent 创建 Agent 的通用函数
// 可以被初始化代码和 FuncFS 命令共同使用
// 参数:
//   - v: VOS 实例
//   - agentMgr: Agent 管理器
// loadAgentPrompt 从 agent 的 home/memory/AGENT.md 加载 prompt
func loadAgentPrompt(agentName string) (string, error) {
	homeDir := filepath.Join(getConfigDir(), "home", agentName)
	agentMDPath := filepath.Join(homeDir, "memory", "AGENT.md")

	slog.Debug("Loading agent prompt", "agent", agentName, "path", agentMDPath)
	data, err := os.ReadFile(agentMDPath)
	if err != nil {
		slog.Error("Failed to read AGENT.md", "path", agentMDPath, "error", err)
		return "", fmt.Errorf("failed to read AGENT.md: %w", err)
	}

	slog.Debug("Agent prompt loaded", "agent", agentName, "length", len(data))
	return strings.TrimSpace(string(data)), nil
}

//   - cfg: 配置
//   - providerMgr: Provider 管理器
//   - name: Agent 名称
//   - providerName: Provider 名称
//   - modelName: 模型名称
//   - maxTurns: 最大对话轮数
//   - saveConfig: 是否保存到配置文件
//
// 返回: 创建的 Agent 和错误
func CreateAgent(v *vos.VirtualOS, agentMgr *AgentManager, cfg *config.Config, providerMgr *ProviderManager, name string, providerName string, modelName string, maxTurns int, saveConfig bool) (*Agent, error) {
	slog.Debug("Creating agent", "name", name, "provider", providerName, "model", modelName, "maxTurns", maxTurns)

	// 1. 检查/创建 agent 的 home 目录
	homeDir := filepath.Join(getConfigDir(), "home", name)
	slog.Debug("Agent home directory", "path", homeDir)
	if err := ensureAgentHomeDir(name, homeDir); err != nil {
		return nil, fmt.Errorf("failed to create home directory: %w", err)
	}

	// 2. 挂载 home 目录到 VOS
	mountPath := "/home/" + name
	slog.Debug("Mounting home directory to VOS", "mount_path", mountPath, "source", homeDir)
	v.Mount(mountPath, mounts.NewLocalFS(homeDir, vos.PermRW))

	// 3. 获取协议配置
	slog.Debug("Looking up protocol config", "provider", providerName, "model", modelName)
	protocolConfig := cfg.GetProtocolByModel(providerName, modelName)
	if protocolConfig == nil {
		slog.Error("Protocol config not found", "provider", providerName, "model", modelName)
		return nil, fmt.Errorf("protocol not found: provider=%s, model=%s", providerName, modelName)
	}

	// 4. 从 AGENT.md 加载 prompt
	systemPrompt, err := loadAgentPrompt(name)
	if err != nil {
		return nil, fmt.Errorf("failed to load agent prompt: %w", err)
	}
	slog.Debug("System prompt loaded", "length", len(systemPrompt))

	// 5. 创建 LLM 客户端
	slog.Debug("Creating LLM client", "provider", providerName)
	client, err := providerMgr.CreateClient(protocolConfig, modelName)
	if err != nil {
		slog.Error("Failed to create LLM client", "provider", providerName, "error", err)
		return nil, fmt.Errorf("failed to create LLM client: %w", err)
	}

	// 6. 创建 Agent
	if maxTurns <= 0 {
		maxTurns = 20
		slog.Debug("Using default maxTurns", "maxTurns", maxTurns)
	}
	agent := NewAgent(v, name, providerName, modelName, systemPrompt, maxTurns, client)
	agent.Reset()

	// 7. 注册 Agent
	slog.Debug("Registering agent", "name", name)
	agentMgr.RegisterAgent(agent)

	// 8. 保存配置（可选）
	if saveConfig {
		slog.Debug("Saving agent to config", "name", name)
		cfg.AddAgent(config.AgentConfig{
			Name:     name,
			Provider: providerName,
			Model:    modelName,
			MaxTurns: maxTurns,
		})
		config.SaveConfig(cfg)
	}

	slog.Info("Created agent", "name", name, "provider", providerName, "model", modelName)
	return agent, nil
}

// Phase 3: Channel 初始化
// 创建 channel 客户端并启动监听
func initChannels(cfg *config.Config) ([]*channels.FeishuClient, error) {
	slog.Info("[Phase 3/3] 初始化 Channels...")

	slog.Debug("Loading Feishu config")
	feishuConfig := getFeishuConfig(cfg)

	var clients []*channels.FeishuClient
	if feishuConfig != nil && feishuConfig.AppID != "" {
		slog.Debug("Creating Feishu client", "app_id", feishuConfig.AppID)
		client, err := channels.NewFeishuClient(
			feishuConfig.AppID,
			feishuConfig.AppSecret,
			feishuConfig.VerificationToken,
			feishuConfig.EncryptKey,
		)
		if err != nil {
			slog.Error("Failed to create Feishu client", "app_id", feishuConfig.AppID, "error", err)
			return nil, fmt.Errorf("failed to create Feishu client for app_id %s: %w", feishuConfig.AppID, err)
		}
		clients = append(clients, client)
		slog.Info("Created Feishu client", "app_id", feishuConfig.AppID)
	} else {
		slog.Warn("No Feishu config found")
	}

	if len(clients) == 0 {
		slog.Error("No Feishu clients created")
		return nil, errors.New("no Feishu clients created. Please check your configuration.")
	}

	slog.Info("[Phase 3/3] Channels 初始化完成", "count", len(clients))
	return clients, nil
}

// getFeishuConfig 获取飞书配置（优先级：命令行 flag > 环境变量 > 配置文件）
func getFeishuConfig(cfg *config.Config) *config.FeishuAppConfig {
	// 命令行 flag 优先
	if *appID != "" {
		slog.Debug("Using Feishu config from command line flags")
		return &config.FeishuAppConfig{
			AppID:             *appID,
			AppSecret:         *appSecret,
			VerificationToken: *verificationToken,
			EncryptKey:        *encryptKey,
		}
	}

	// 环境变量
	if os.Getenv("FEISHU_APP_ID") != "" {
		slog.Debug("Using Feishu config from environment variables")
		return &config.FeishuAppConfig{
			AppID:             os.Getenv("FEISHU_APP_ID"),
			AppSecret:         os.Getenv("FEISHU_APP_SECRET"),
			VerificationToken: os.Getenv("FEISHU_VERIFY_TOKEN"),
			EncryptKey:        os.Getenv("FEISHU_ENCRYPT_KEY"),
		}
	}

	// 使用配置文件（先尝试新结构）
	if fc := cfg.GetFeishuConfig(); fc != nil {
		slog.Debug("Using Feishu config from config file")
		return fc
	}

	slog.Debug("No Feishu config available")
	return nil
}

// runInteractiveMode 运行交互模式
func runInteractiveMode(client *channels.FeishuClient) {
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

// runWebSocketMode 运行 WebSocket 监听模式
func runWebSocketMode(clients []*channels.FeishuClient) {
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

// checkDuplicateAgentNames 检查配置中 agent name 是否有重复
func checkDuplicateAgentNames(cfg *config.Config) error {
	seen := make(map[string]bool)
	var duplicates []string

	for _, agent := range cfg.Agents {
		if seen[agent.Name] {
			duplicates = append(duplicates, agent.Name)
		}
		seen[agent.Name] = true
	}

	if len(duplicates) > 0 {
		return errors.New("duplicate agent names found: " + strings.Join(duplicates, ", "))
	}
	return nil
}
