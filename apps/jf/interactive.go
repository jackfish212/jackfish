package main

import (
	"bufio"
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/jackfish212/jackfish/config"
	"github.com/jackfish212/jackfish/llm"
	"github.com/jackfish212/jackfish/llm/providers/anthropic"
	"github.com/jackfish212/jackfish/llm/providers/openai"
)

// InteractiveConfig 交互式配置引导
func InteractiveConfig(cfg *config.Config, reader *bufio.Reader) (*config.Config, error) {
	ctx := context.Background()

	fmt.Println("=== JF 交互式配置 ===")
	fmt.Println()

	// 1. 配置飞书
	fmt.Println("【飞书配置】")
	fmt.Print("App ID (可在飞书开放平台获取): ")
	appID, _ := reader.ReadString('\n')
	appID = strings.TrimSpace(appID)

	fmt.Print("App Secret: ")
	appSecret, _ := reader.ReadString('\n')
	appSecret = strings.TrimSpace(appSecret)

	fmt.Print("Verification Token (可选): ")
	verifyToken, _ := reader.ReadString('\n')
	verifyToken = strings.TrimSpace(verifyToken)

	fmt.Print("Encrypt Key (可选): ")
	encryptKey, _ := reader.ReadString('\n')
	encryptKey = strings.TrimSpace(encryptKey)

	cfg.Feishu = config.FeishuApps{
		appID: {
			AppID:             appID,
			AppSecret:         appSecret,
			VerificationToken: verifyToken,
			EncryptKey:        encryptKey,
		},
	}

	// 2. 配置协议
	fmt.Println()
	fmt.Println("【协议配置】")

	if len(cfg.Models) > 0 {
		fmt.Println("已有协议配置:")
		for _, p := range cfg.Models {
			fmt.Printf("  - %s (%s/%v)\n", p.Provider, p.Protocol, p.Models)
		}
		fmt.Print("是否添加新协议? (y/n): ")
		confirm, _ := reader.ReadString('\n')
		confirm = strings.TrimSpace(confirm)
		if strings.ToLower(confirm) != "y" && strings.ToLower(confirm) != "yes" {
			goto agentConfig
		}
	}

	for {
		fmt.Println()
		fmt.Println("添加新协议:")
		fmt.Print("  Provider 名称 (用于标识, 如 glm-5): ")
		providerName, _ := reader.ReadString('\n')
		providerName = strings.TrimSpace(providerName)
		if providerName == "" {
			break
		}

		fmt.Print("  Protocol (openai/anthropic): ")
		protocol, _ := reader.ReadString('\n')
		protocol = strings.TrimSpace(protocol)
		if protocol != "openai" && protocol != "anthropic" {
			fmt.Println("  错误: protocol 必须是 openai 或 anthropic")
			continue
		}

		fmt.Print("  API Key: ")
		apiKey, _ := reader.ReadString('\n')
		apiKey = strings.TrimSpace(apiKey)

		fmt.Print("  模型名称 (如 gpt-4o, glm-5): ")
		model, _ := reader.ReadString('\n')
		model = strings.TrimSpace(model)

		fmt.Print("  Base URL (可选，直接回车使用默认值): ")
		baseURL, _ := reader.ReadString('\n')
		baseURL = strings.TrimSpace(baseURL)

		// 验证配置
		fmt.Println("  验证配置...")
		testConfig := &llm.ProviderConfig{
			Provider: protocol,
			APIKey:   apiKey,
			BaseURL:  baseURL,
			Model:    model,
		}

		var testClient llm.Client
		var err error

		if protocol == "openai" {
			testClient, err = openai.New(testConfig)
		} else if protocol == "anthropic" {
			testClient, err = anthropic.New(testConfig)
		}

		if err != nil {
			fmt.Printf("  错误: 创建客户端失败: %v\n", err)
			fmt.Print("  是否重试? (y/n): ")
			retry, _ := reader.ReadString('\n')
			retry = strings.TrimSpace(retry)
			if strings.ToLower(retry) != "y" && strings.ToLower(retry) != "yes" {
				continue
			}
		} else {
			// 测试连接
			_, err = testClient.Chat(ctx, llm.NewChatRequest(model, []llm.Message{
				{Role: llm.RoleUser, Content: "Hi"},
			}))
			if err != nil {
				fmt.Printf("  警告: 测试连接失败: %v\n", err)
				fmt.Print("  是否继续保存? (y/n): ")
				continueConfirm, _ := reader.ReadString('\n')
				continueConfirm = strings.TrimSpace(continueConfirm)
				if strings.ToLower(continueConfirm) != "y" && strings.ToLower(continueConfirm) != "yes" {
					continue
				}
			} else {
				fmt.Println("  ✓ 配置验证成功!")
			}
		}

		cfg.AddProtocol(config.ProtocolConfig{
			Provider: providerName,
			Protocol: protocol,
			APIKey:   apiKey,
			BaseURL:  baseURL,
			Models:   []string{model},
		})

		fmt.Print("  继续添加协议? (y/n): ")
		more, _ := reader.ReadString('\n')
		more = strings.TrimSpace(more)
		if strings.ToLower(more) != "y" && strings.ToLower(more) != "yes" {
			break
		}
	}

agentConfig:
	// 3. 配置 Agent
	fmt.Println()
	fmt.Println("【Agent 配置】")

	if len(cfg.Agents) > 0 {
		fmt.Println("已有 Agent:")
		for _, a := range cfg.Agents {
			fmt.Printf("  - %s (provider: %s)\n", a.Name, a.Provider)
		}
	} else {
		// 创建默认 Agent
		if defaultProtocol := cfg.GetDefaultModel(); defaultProtocol != nil && len(defaultProtocol.Models) > 0 {
			cfg.AddAgent(config.AgentConfig{
				Name:     "main",
				Provider: defaultProtocol.Provider,
				Model:    defaultProtocol.Models[0],
				MaxTurns: 20,
			})
			fmt.Println("已创建默认 Agent: main")
		}
	}

	// 为所有配置的 agent 确保 home 目录和 AGENT.md 存在
	for _, a := range cfg.Agents {
		homeDir := filepath.Join(getConfigDir(), "home", a.Name)
		if err := ensureAgentHomeDir(a.Name, homeDir); err != nil {
			return nil, fmt.Errorf("failed to create agent home: %w", err)
		}
	}

	// 保存配置
	fmt.Println()
	fmt.Println("保存配置...")
	if err := config.SaveConfig(cfg); err != nil {
		return nil, fmt.Errorf("保存配置失败: %w", err)
	}
	fmt.Printf("✓ 配置已保存到 %s/config.json\n", config.GetDataDir())

	return cfg, nil
}
