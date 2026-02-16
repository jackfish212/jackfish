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
	"strings"
	"syscall"

	"github.com/jackfish212/jackfish/channels"
	"github.com/jackfish212/jackfish/config"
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

	// 读取飞书配置（命令行 flag > 环境变量 > 配置文件）
	feishuConfig := getFeishuConfig(cfg)

	// 为配置的飞书应用创建客户端并启动监听
	var clients []*channels.FeishuClient
	if feishuConfig != nil && feishuConfig.AppID != "" {
		client, err := channels.NewFeishuClient(
			feishuConfig.AppID,
			feishuConfig.AppSecret,
			feishuConfig.VerificationToken,
			feishuConfig.EncryptKey,
		)
		if err != nil {
			log.Printf("[Warning] Failed to create Feishu client for app_id %s: %v", feishuConfig.AppID, err)
		} else {
			clients = append(clients, client)
			log.Printf("[Info] Created Feishu client for app_id: %s", feishuConfig.AppID)
		}
	}

	if len(clients) == 0 {
		log.Fatal("No Feishu clients created. Please check your configuration.")
	}

	// 创建 Provider 管理器
	providerMgr := NewProviderManager()

	// 获取默认用户（使用第一个 agent 的 name，如果没有 agent 则使用 "main"）
	defaultUser := "main"
	if len(cfg.Agents) > 0 {
		defaultUser = cfg.Agents[0].Name
	}

	// 设置 VOS
	v, vosHomePath, err := SetupShellVOS(defaultUser)
	if err != nil {
		log.Fatalf("Failed to setup VOS: %v", err)
	}

	// 创建 Agent 管理器
	agentMgr := NewAgentManager()

	// 从配置创建 Agent
	for _, agentConfig := range cfg.Agents {
		protocolConfig := cfg.GetProtocolByModel(agentConfig.Provider, agentConfig.Model)
		if protocolConfig == nil {
			log.Printf("[Warning] Protocol not found for agent %s: provider=%s, model=%s", agentConfig.Name, agentConfig.Provider, agentConfig.Model)
			continue
		}

		client, err := providerMgr.CreateClient(protocolConfig, agentConfig.Model)
		if err != nil {
			log.Printf("[Warning] Failed to create LLM client for agent %s: %v", agentConfig.Name, err)
			continue
		}

		agent := NewAgent(v, agentConfig.Name, agentConfig.Provider, agentConfig.Model, agentConfig.SystemPrompt, agentConfig.MaxTurns, client)
		agent.Reset()
		agentMgr.RegisterAgent(agent)
		log.Printf("[Info] Registered agent: %s (provider: %s, model: %s)", agentConfig.Name, agentConfig.Provider, agentConfig.Model)
	}

	// 如果没有 Agent，创建默认 Agent
	if len(agentMgr.ListAgents()) == 0 {
		defaultModel := cfg.GetDefaultModel()
		if defaultModel != nil && len(defaultModel.Models) > 0 {
			defaultModelName := defaultModel.Models[0]
			client, err := providerMgr.CreateClient(defaultModel, defaultModelName)
			if err == nil {
				agent := NewAgent(v, "main", defaultModel.Provider, defaultModelName, "你是一个智能助手。", 20, client)
				agent.Reset()
				agentMgr.RegisterAgent(agent)
				log.Printf("[Info] Created default agent: main (provider: %s, model: %s)", defaultModel.Provider, defaultModelName)

				// 保存配置
				cfg.AddAgent(config.AgentConfig{
					Name:         "main",
					Provider:     defaultModel.Provider,
					Model:        defaultModelName,
					SystemPrompt: "你是一个智能助手。",
					MaxTurns:     20,
				})
				config.SaveConfig(cfg)
			}
		}
	}

	// 初始化 channel -> agent 映射（使用新的 Gateway 结构）
	agentMgr.SetChannelAgentsFromConfig(cfg.Gateway.ChannelAgents)

	// 创建 Shell 命令封装
	shellCmds := NewShellCommands(v, vosHomePath, agentMgr, providerMgr, cfg)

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
