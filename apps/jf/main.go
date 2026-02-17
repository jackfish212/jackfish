package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"github.com/jackfish212/jackfish/channels"
	"github.com/jackfish212/jackfish/config"
	vos "github.com/jackfish212/jackfish/vos"
	"github.com/jackfish212/jackfish/vos/mounts"
	_ "github.com/jackfish212/jackfish/vos/builtins"
)

var (
	appID             = flag.String("app-id", "", "Feishu App ID (or use FEISHU_APP_ID env)")
	appSecret         = flag.String("app-secret", "", "Feishu App Secret (or use FEISHU_APP_SECRET env)")
	verificationToken = flag.String("verify-token", "", "Feishu Verification Token (or use FEISHU_VERIFY_TOKEN env)")
	encryptKey        = flag.String("encrypt-key", "", "Feishu Encrypt Key (optional, for encrypted events)")
	configPath        = flag.String("config", "", "Config file path")
	interactive       = flag.Bool("i", false, "Run in interactive mode")
	dataDir           = flag.String("data_dir", "", "Data directory (default: ~/.jf)")
)

func main() {
	flag.Parse()

	fmt.Println("=== JF - Jack Fish ===")
	fmt.Println("一个整合消息通道、VOS 和 LLM Agent 的常驻程序")
	fmt.Println()
	// 设置 data_dir
	config.SetDataDir(*dataDir)
	fmt.Printf("[Info] Using data_dir: %s\n", config.GetDataDir())

	// 加载配置
	cfg, err := config.LoadConfig()
	if err != nil {
		log.Printf("[Warning] Failed to load config: %v", err)
		cfg = config.DefaultConfig()
	}

	// 检查是否有协议配置
	if !cfg.HasModels() {
		fmt.Println("【首次启动】未找到协议配置，进入交互式配置...")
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
				log.Printf("[Warning] Failed to start Feishu client: %v", err)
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
	fmt.Println("[Phase 1/3] 初始化 VOS...")

	v := vos.New()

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

	// 挂载系统信息目录
	system := mounts.NewMemFS(vos.PermRO)
	configDir := getConfigDir()
	system.AddFile("version.txt", []byte(fmt.Sprintf(`JF Version 1.0.0
Build: %s
Go Version: %s
Config Dir: %s
`, "2024-02-15", runtime.Version(), configDir)), vos.PermRO)
	v.Mount("/system", system)

	// 挂载临时目录（可写）
	tmp := mounts.NewMemFS(vos.PermRW)
	v.Mount("/tmp", tmp)

	// 挂载配置目录到 /etc（只读）
	if _, err := os.Stat(configDir); err == nil {
		v.Mount("/etc", mounts.NewLocalFS(configDir, vos.PermRO))
	}

	fmt.Printf("[Phase 1/3] VOS 初始化完成\n")
	return v, nil
}

// Phase 2: Agent 初始化
// 为每个配置的 agent 创建 home/<name> 目录并挂载到 VOS
func initAgents(v *vos.VirtualOS, cfg *config.Config, providerMgr *ProviderManager) (*AgentManager, error) {
	fmt.Println("[Phase 2/3] 初始化 Agents...")

	agentMgr := NewAgentManager()

	// 为所有配置的 agent 创建 Agent
	for _, agentConfig := range cfg.Agents {
		_, err := CreateAgent(v, agentMgr, cfg, providerMgr,
			agentConfig.Name,
			agentConfig.Provider,
			agentConfig.Model,
			agentConfig.MaxTurns,
			false, // 初始化时不重复保存配置
		)
		if err != nil {
			log.Printf("[Warning] Failed to create agent %s: %v", agentConfig.Name, err)
			continue
		}
		fmt.Printf("[Phase 2/3] 挂载 /home/%s\n", agentConfig.Name)
	}

	// 如果没有 Agent，创建默认 Agent
	if len(agentMgr.ListAgents()) == 0 {
		defaultModel := cfg.GetDefaultModel()
		if defaultModel != nil && len(defaultModel.Models) > 0 {
			defaultModelName := defaultModel.Models[0]
			_, err := CreateAgent(v, agentMgr, cfg, providerMgr,
				"main",
				defaultModel.Provider,
				defaultModelName,
				20,
				true, // 保存配置
			)
			if err != nil {
				log.Printf("[Warning] Failed to create default agent: %v", err)
			}
		}
	}

	// 初始化 channel -> agent 映射
	agentMgr.SetChannelAgentsFromConfig(cfg.Gateway.ChannelAgents)

	fmt.Printf("[Phase 2/3] Agents 初始化完成，共 %d 个\n", len(agentMgr.ListAgents()))
	return agentMgr, nil
}

// ensureAgentHomeDir 确保 agent 的 home 目录存在，并创建基础文件
func ensureAgentHomeDir(agentName, homeDir string) error {
	memoryDir := filepath.Join(homeDir, "memory")

	// 创建 home 目录
	if err := os.MkdirAll(homeDir, 0755); err != nil {
		return fmt.Errorf("failed to create home directory: %w", err)
	}

	// 创建 memory 目录
	if err := os.MkdirAll(memoryDir, 0755); err != nil {
		return fmt.Errorf("failed to create memory directory: %w", err)
	}

	// 如果 AGENT.md 不存在，创建它
	agentMDPath := filepath.Join(memoryDir, "AGENT.md")
	if _, err := os.Stat(agentMDPath); os.IsNotExist(err) {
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
			return fmt.Errorf("failed to create AGENT.md: %w", err)
		}
	}

	// 如果 SOUL.md 不存在，创建它
	soulMDPath := filepath.Join(memoryDir, "SOUL.md")
	if _, err := os.Stat(soulMDPath); os.IsNotExist(err) {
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

	data, err := os.ReadFile(agentMDPath)
	if err != nil {
		return "", fmt.Errorf("failed to read AGENT.md: %w", err)
	}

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
	// 1. 检查/创建 agent 的 home 目录
	homeDir := filepath.Join(getConfigDir(), "home", name)
	if err := ensureAgentHomeDir(name, homeDir); err != nil {
		return nil, fmt.Errorf("failed to create home directory: %w", err)
	}

	// 2. 挂载 home 目录到 VOS
	v.Mount("/home/"+name, mounts.NewLocalFS(homeDir, vos.PermRW))

	// 3. 获取协议配置
	protocolConfig := cfg.GetProtocolByModel(providerName, modelName)
	if protocolConfig == nil {
		return nil, fmt.Errorf("protocol not found: provider=%s, model=%s", providerName, modelName)
	}

	// 4. 从 AGENT.md 加载 prompt
	systemPrompt, err := loadAgentPrompt(name)
	if err != nil {
		return nil, fmt.Errorf("failed to load agent prompt: %w", err)
	}

	// 5. 创建 LLM 客户端
	client, err := providerMgr.CreateClient(protocolConfig, modelName)
	if err != nil {
		return nil, fmt.Errorf("failed to create LLM client: %w", err)
	}

	// 6. 创建 Agent
	if maxTurns <= 0 {
		maxTurns = 20
	}
	agent := NewAgent(v, name, providerName, modelName, systemPrompt, maxTurns, client)
	agent.Reset()

	// 7. 注册 Agent
	agentMgr.RegisterAgent(agent)

	// 8. 保存配置（可选）
	if saveConfig {
		cfg.AddAgent(config.AgentConfig{
			Name:     name,
			Provider: providerName,
			Model:    modelName,
			MaxTurns: maxTurns,
		})
		config.SaveConfig(cfg)
	}

	log.Printf("[Info] Created agent: %s (provider: %s, model: %s)", name, providerName, modelName)
	return agent, nil
}

// Phase 3: Channel 初始化
// 创建 channel 客户端并启动监听
func initChannels(cfg *config.Config) ([]*channels.FeishuClient, error) {
	fmt.Println("[Phase 3/3] 初始化 Channels...")

	feishuConfig := getFeishuConfig(cfg)

	var clients []*channels.FeishuClient
	if feishuConfig != nil && feishuConfig.AppID != "" {
		client, err := channels.NewFeishuClient(
			feishuConfig.AppID,
			feishuConfig.AppSecret,
			feishuConfig.VerificationToken,
			feishuConfig.EncryptKey,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to create Feishu client for app_id %s: %w", feishuConfig.AppID, err)
		}
		clients = append(clients, client)
		log.Printf("[Info] Created Feishu client for app_id: %s", feishuConfig.AppID)
	}

	if len(clients) == 0 {
		return nil, errors.New("no Feishu clients created. Please check your configuration.")
	}

	fmt.Printf("[Phase 3/3] Channels 初始化完成，共 %d 个\n", len(clients))
	return clients, nil
}

// getFeishuConfig 获取飞书配置（优先级：命令行 flag > 环境变量 > 配置文件）
func getFeishuConfig(cfg *config.Config) *config.FeishuAppConfig {
	// 命令行 flag 优先
	if *appID != "" {
		return &config.FeishuAppConfig{
			AppID:             *appID,
			AppSecret:         *appSecret,
			VerificationToken: *verificationToken,
			EncryptKey:        *encryptKey,
		}
	}

	// 环境变量
	if os.Getenv("FEISHU_APP_ID") != "" {
		return &config.FeishuAppConfig{
			AppID:             os.Getenv("FEISHU_APP_ID"),
			AppSecret:         os.Getenv("FEISHU_APP_SECRET"),
			VerificationToken: os.Getenv("FEISHU_VERIFY_TOKEN"),
			EncryptKey:        os.Getenv("FEISHU_ENCRYPT_KEY"),
		}
	}

	// 使用配置文件（先尝试新结构）
	if fc := cfg.GetFeishuConfig(); fc != nil {
		return fc
	}

	return nil
}

// runInteractiveMode 运行交互模式
func runInteractiveMode(client *channels.FeishuClient) {
	openID := os.Getenv("FEISHU_OPEN_ID")
	if openID == "" {
		log.Fatal("FEISHU_OPEN_ID is required for interactive mode")
	}

	log.Printf("[Interactive Mode] Sending messages to Open ID: %s", openID)
	log.Printf("[Info] Type your message and press Enter to send")
	log.Printf("[Info] Type 'quit' or 'exit' to stop")

	ctx := context.Background()
	reader := bufio.NewReader(os.Stdin)

	// 尝试启动 WebSocket 监听
	if err := client.Start(ctx); err != nil {
		log.Printf("[Warning] Failed to start WebSocket: %v", err)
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
func runWebSocketMode(clients []*channels.FeishuClient) {
	log.Printf("[Starting] WebSocket connections to Feishu for %d app(s)...", len(clients))
	log.Printf("[Info] Send a message to the bot to start chatting")
	log.Printf("[Info] Press Ctrl+C to stop")

	// 等待中断信号
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	<-sigCh

	log.Println("[Stopping] Shutting down...")
	for _, client := range clients {
		client.Stop()
	}
	log.Println("[Stopped] Bye!")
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
