package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"jack-fish/llm"
	"jack-fish/llm/providers/openai"
	"jack-fish/llm/providers/anthropic"
)

// Config JF 应用配置
type Config struct {
	Models   []ProtocolConfig       `json:"models"`   // 模型配置列表
	Agents   []AgentConfig          `json:"agents"`   // Agent 配置列表
	Channels map[string]string      `json:"channels"` // channel_id -> agent_name 映射
	Feishu   FeishuConfig          `json:"feishu"`   // 飞书配置
}

// ProtocolConfig 协议配置
type ProtocolConfig struct {
	Provider string `json:"provider"`  // provider 名称
	Protocol string `json:"protocol"`  // 协议类型: openai, anthropic
	APIKey   string `json:"api_key"`  // API Key
	BaseURL  string `json:"base_url"` // 自定义 Base URL（可选）
	Model    string `json:"model"`    // 模型名称
}

// AgentConfig Agent 配置
type AgentConfig struct {
	Name         string `json:"name"`         // Agent 名称
	Provider     string `json:"provider"`    // 使用的 provider 名称
	SystemPrompt string `json:"system_prompt"` // System prompt
	MaxTurns     int    `json:"max_turns"`   // 最大会话轮次
}

// FeishuConfig 飞书配置
type FeishuConfig struct {
	AppID           string `json:"app_id"`
	AppSecret       string `json:"app_secret"`
	VerificationToken string `json:"verification_token"`
	EncryptKey      string `json:"encrypt_key"`
}

// DefaultConfig 返回默认配置
func DefaultConfig() *Config {
	return &Config{
		Models:   []ProtocolConfig{},
		Agents:   []AgentConfig{},
		Channels: make(map[string]string),
		Feishu:   FeishuConfig{},
	}
}

// LoadConfig 加载配置文件
func LoadConfig() (*Config, error) {
	configPaths := []string{
		".jf/config.json",
		"./.jf/config.json",
		"~/.jf/config.json",
		filepath.Join(os.Getenv("HOME"), ".jf", "config.json"),
	}

	var configData []byte
	var err error

	for _, p := range configPaths {
		// 处理 ~ 路径
		p = strings.ReplaceAll(p, "~", os.Getenv("HOME"))
		configData, err = os.ReadFile(p)
		if err == nil {
			break
		}
	}

	if err != nil {
		// 配置文件不存在，返回默认配置
		cfg := DefaultConfig()
		// 设置默认 Agent MaxTurns 为 20
		for i := range cfg.Agents {
			if cfg.Agents[i].MaxTurns == 0 {
				cfg.Agents[i].MaxTurns = 20
			}
		}
		return cfg, nil
	}

	var cfg Config
	if err := json.Unmarshal(configData, &cfg); err != nil {
		return nil, fmt.Errorf("解析配置文件失败: %w", err)
	}

	// 确保 Channels 初始化
	if cfg.Channels == nil {
		cfg.Channels = make(map[string]string)
	}

	// 为未设置 MaxTurns 的 Agent 设置默认值 20
	hasChanges := false
	for i := range cfg.Agents {
		if cfg.Agents[i].MaxTurns == 0 {
			cfg.Agents[i].MaxTurns = 20
			hasChanges = true
		}
	}

	// 如果有默认值被设置，保存配置文件
	if hasChanges {
		if err := SaveConfig(&cfg); err != nil {
			// 保存失败不影响使用，只打印警告
			fmt.Printf("警告: 保存默认 MaxTurns 失败: %v\n", err)
		}
	}

	return &cfg, nil
}

// SaveConfig 保存配置到文件
func SaveConfig(cfg *Config) error {
	// 确保配置目录存在
	configDir := ".jf"
	if err := os.MkdirAll(configDir, 0755); err != nil {
		return fmt.Errorf("创建配置目录失败: %w", err)
	}

	configPath := filepath.Join(configDir, "config.json")
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化配置失败: %w", err)
	}

	if err := os.WriteFile(configPath, data, 0644); err != nil {
		return fmt.Errorf("保存配置文件失败: %w", err)
	}

	return nil
}

// HasModels 检查是否有模型配置
func (c *Config) HasModels() bool {
	return len(c.Models) > 0
}

// GetProtocol 根据名称获取协议配置
func (c *Config) GetProtocol(name string) *ProtocolConfig {
	for i := range c.Models {
		if c.Models[i].Provider == name {
			return &c.Models[i]
		}
	}
	return nil
}

// GetDefaultModel 获取默认模型（第一个）
func (c *Config) GetDefaultModel() *ProtocolConfig {
	if len(c.Models) > 0 {
		return &c.Models[0]
	}
	return nil
}

// GetAgent 根据名称获取 Agent 配置
func (c *Config) GetAgent(name string) *AgentConfig {
	for i := range c.Agents {
		if c.Agents[i].Name == name {
			return &c.Agents[i]
		}
	}
	return nil
}

// GetDefaultAgent 获取默认 Agent
func (c *Config) GetDefaultAgent() *AgentConfig {
	if len(c.Agents) > 0 {
		return &c.Agents[0]
	}
	return nil
}

// AddProtocol 添加协议配置
func (c *Config) AddProtocol(protocol ProtocolConfig) {
	// 检查是否已存在
	for i := range c.Models {
		if c.Models[i].Provider == protocol.Provider {
			c.Models[i] = protocol
			return
		}
	}
	c.Models = append(c.Models, protocol)
}

// AddAgent 添加 Agent 配置
func (c *Config) AddAgent(agent AgentConfig) {
	for i := range c.Agents {
		if c.Agents[i].Name == agent.Name {
			c.Agents[i] = agent
			return
		}
	}
	c.Agents = append(c.Agents, agent)
}

// BindChannel 绑定 channel 到 agent
func (c *Config) BindChannel(channelID, agentName string) {
	if c.Channels == nil {
		c.Channels = make(map[string]string)
	}
	c.Channels[channelID] = agentName
}

// GetChannelAgent 获取 channel 绑定的 agent 名称
func (c *Config) GetChannelAgent(channelID string) string {
	if c.Channels == nil {
		return ""
	}
	return c.Channels[channelID]
}

// InteractiveConfig 交互式配置引导
func InteractiveConfig(cfg *Config, reader *bufio.Reader) (*Config, error) {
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

	cfg.Feishu = FeishuConfig{
		AppID:            appID,
		AppSecret:        appSecret,
		VerificationToken: verifyToken,
		EncryptKey:       encryptKey,
	}

	// 2. 配置协议
	fmt.Println()
	fmt.Println("【协议配置】")

	if len(cfg.Models) > 0 {
		fmt.Println("已有协议配置:")
		for _, p := range cfg.Models {
			fmt.Printf("  - %s (%s/%s)\n", p.Provider, p.Protocol, p.Model)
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

		cfg.AddProtocol(ProtocolConfig{
			Provider: providerName,
			Protocol: protocol,
			APIKey:   apiKey,
			BaseURL:  baseURL,
			Model:    model,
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
		if defaultProtocol := cfg.GetDefaultModel(); defaultProtocol != nil {
			cfg.AddAgent(AgentConfig{
				Name:         "main",
				Provider:     defaultProtocol.Provider,
				SystemPrompt: "你是一个智能助手，可以帮助用户完成各种任务。",
			})
			fmt.Println("已创建默认 Agent: main")
		}
	}

	// 保存配置
	fmt.Println()
	fmt.Println("保存配置...")
	if err := SaveConfig(cfg); err != nil {
		return nil, fmt.Errorf("保存配置失败: %w", err)
	}
	fmt.Println("✓ 配置已保存到 ~/.jf/config.json")

	return cfg, nil
}

var ctx = context.Background()
