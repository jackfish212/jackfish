package config

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

// 全局 data_dir 配置（线程安全）
var (
	dataDir     string
	dataDirLock sync.Mutex
)

// SetDataDir 设置 data_dir（如果未设置，则使用默认值）
func SetDataDir(dir string) {
	dataDirLock.Lock()
	defer dataDirLock.Unlock()

	if dir != "" {
		// 如果是相对路径，使用当前工作目录而不是 HOME
		if !filepath.IsAbs(dir) {
			cwd, err := os.Getwd()
			if err != nil {
				// 如果获取失败，使用原始路径
				cwd = "."
			}
			dir = filepath.Join(cwd, dir)
		}
		dataDir = dir
	} else if dataDir == "" {
		// 默认使用 ~/.jf
		homeDir := os.Getenv("HOME")
		if homeDir == "" {
			homeDir = os.Getenv("USERPROFILE")
		}
		dataDir = filepath.Join(homeDir, ".jf")
	}
}

// GetDataDir 获取当前 data_dir
func GetDataDir() string {
	dataDirLock.Lock()
	defer dataDirLock.Unlock()
	if dataDir == "" {
		// 未初始化，使用默认值
		homeDir := os.Getenv("HOME")
		if homeDir == "" {
			homeDir = os.Getenv("USERPROFILE")
		}
		dataDir = filepath.Join(homeDir, ".jf")
	}
	return dataDir
}

// ProviderConfig LLM Provider 配置
type ProviderConfig struct {
	Provider   string         `json:"provider"`
	APIKey     string         `json:"api_key"`
	BaseURL    string         `json:"base_url,omitempty"`
	HTTPClient *http.Client   `json:"-"`
	Model      string         `json:"model,omitempty"`
	Extra      map[string]any `json:"extra,omitempty"`
}

// ProviderConfigFromJSON 从 JSON 字符串解析配置
func ProviderConfigFromJSON(jsonStr string) (*ProviderConfig, error) {
	var cfg ProviderConfig
	if err := json.Unmarshal([]byte(jsonStr), &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// NewProviderConfig 创建新的 ProviderConfig
func NewProviderConfig(provider, apiKey string) *ProviderConfig {
	return &ProviderConfig{
		Provider: provider,
		APIKey:   apiKey,
	}
}

// WithModel 设置模型
func (c *ProviderConfig) WithModel(model string) *ProviderConfig {
	c.Model = model
	return c
}

// WithBaseURL 设置 BaseURL
func (c *ProviderConfig) WithBaseURL(url string) *ProviderConfig {
	c.BaseURL = url
	return c
}

// WithHTTPClient 设置 HTTP 客户端
func (c *ProviderConfig) WithHTTPClient(client *http.Client) *ProviderConfig {
	c.HTTPClient = client
	return c
}

// Config JF 应用配置
type Config struct {
	Models  []ProtocolConfig `json:"models"`  // 模型配置列表
	Agents  []AgentConfig    `json:"agents"`  // Agent 配置列表
	IM      IMConfig         `json:"im"`      // IM 配置
	Gateway GatewayConfig    `json:"gateway"` // Gateway 配置
	// 兼容旧配置
	Feishu   FeishuApps        `json:"feishu,omitempty"`   // 旧格式：飞书多应用配置
	Channels map[string]string `json:"channels,omitempty"` // 旧格式：channel_id -> agent_name
}

// ProtocolConfig 协议配置
type ProtocolConfig struct {
	Provider string   `json:"provider"` // provider 名称
	Protocol string   `json:"protocol"` // 协议类型: openai, anthropic
	APIKey   string   `json:"api_key"`  // API Key
	BaseURL  string   `json:"base_url"` // 自定义 Base URL（可选）
	Models   []string `json:"models"`   // 模型名称列表
}

// AgentConfig Agent 配置
type AgentConfig struct {
	Name         string `json:"name"`          // Agent 名称
	Provider     string `json:"provider"`      // 使用的 provider 名称
	Model        string `json:"model"`         // 使用的模型名称
	SystemPrompt string `json:"system_prompt"` // System prompt
	MaxTurns     int    `json:"max_turns"`     // 最大会话轮次
}

// FeishuAppConfig 飞书单应用配置
type FeishuAppConfig struct {
	AppID             string `json:"app_id"`
	AppSecret         string `json:"app_secret"`
	VerificationToken string `json:"verification_token"`
	EncryptKey        string `json:"encrypt_key"`
}

// FeishuApps 飞书多应用配置，app_id -> 配置
type FeishuApps map[string]FeishuAppConfig

// IMConfig IM 配置
type IMConfig struct {
	Feishu FeishuApps `json:"feishu,omitempty"`
}

// IMInfo IM 平台信息
type IMInfo struct {
	Platform string `json:"platform"` // 平台类型：feishu, telegram 等
	Key      string `json:"key"`      // 平台对应的 key（如 app_id）
}

// ChannelAgentBinding Channel 到 Agent 的绑定
type ChannelAgentBinding struct {
	Agent string `json:"agent"` // Agent 名称
	IM    IMInfo `json:"im"`    // IM 平台信息
}

// GatewayConfig Gateway 配置
type GatewayConfig struct {
	ChannelAgents map[string]ChannelAgentBinding `json:"channel_agents"` // "feishu:chat_id" -> binding
}

// DefaultConfig 返回默认配置
func DefaultConfig() *Config {
	return &Config{
		Models:  []ProtocolConfig{},
		Agents:  []AgentConfig{},
		IM:      IMConfig{Feishu: make(FeishuApps)},
		Gateway: GatewayConfig{ChannelAgents: make(map[string]ChannelAgentBinding)},
	}
}

// LoadConfig 加载配置文件（从 data_dir/config.json 读取）
func LoadConfig() (*Config, error) {
	configPath := filepath.Join(GetDataDir(), "config.json")
	return LoadConfigFromPaths([]string{configPath})
}

// LoadConfigFromPaths 从指定路径列表加载配置
func LoadConfigFromPaths(paths []string) (*Config, error) {
	var configData []byte
	var configPath string
	var err error

	for _, p := range paths {
		// 处理 ~ 路径
		p = strings.ReplaceAll(p, "~", os.Getenv("HOME"))
		configData, err = os.ReadFile(p)
		if err == nil {
			configPath = p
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

	// 根据文件扩展名判断格式
	ext := strings.ToLower(filepath.Ext(configPath))
	if ext == ".yaml" || ext == ".yml" {
		if err := yaml.Unmarshal(configData, &cfg); err != nil {
			return nil, fmt.Errorf("解析 YAML 配置文件失败: %w", err)
		}
	} else {
		// 默认为 JSON
		if err := json.Unmarshal(configData, &cfg); err != nil {
			return nil, fmt.Errorf("解析 JSON 配置文件失败: %w", err)
		}
	}

	// 确保 Gateway 初始化
	if cfg.Gateway.ChannelAgents == nil {
		cfg.Gateway.ChannelAgents = make(map[string]ChannelAgentBinding)
	}

	// 确保 IM.Feishu 初始化
	if cfg.IM.Feishu == nil {
		cfg.IM.Feishu = make(FeishuApps)
	}

	// 兼容旧配置：如果存在旧格式的 Feishu 配置，迁移到新结构
	if cfg.Feishu != nil && len(cfg.Feishu) > 0 && len(cfg.IM.Feishu) == 0 {
		// 迁移旧的 Feishu 配置到新的 IM.Feishu 结构
		for appID, fc := range cfg.Feishu {
			cfg.IM.Feishu[appID] = FeishuAppConfig{
				AppID:             fc.AppID,
				AppSecret:         fc.AppSecret,
				VerificationToken: fc.VerificationToken,
				EncryptKey:        fc.EncryptKey,
			}
		}
	}

	// 兼容旧配置：如果存在旧格式的 Channels 配置，迁移到新的 Gateway 结构
	if cfg.Channels != nil && len(cfg.Channels) > 0 && len(cfg.Gateway.ChannelAgents) == 0 {
		for chatID, agentName := range cfg.Channels {
			// 旧配置没有 IM 类型前缀，假设为 feishu，获取第一个 app_id
			var appID string
			for id := range cfg.IM.Feishu {
				appID = id
				break
			}
			cfg.Gateway.ChannelAgents["feishu:"+chatID] = ChannelAgentBinding{
				Agent: agentName,
				IM: IMInfo{
					Platform: "feishu",
					Key:      appID,
				},
			}
		}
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

// SaveConfig 保存配置到文件（保存到 data_dir/config.json）
func SaveConfig(cfg *Config) error {
	configPath := filepath.Join(GetDataDir(), "config.json")
	return SaveConfigToPath(cfg, configPath)
}

// SaveConfigToPath 保存配置到指定路径
func SaveConfigToPath(cfg *Config, path string) error {
	// 确保配置目录存在
	configDir := filepath.Dir(path)
	if configDir != "." {
		if err := os.MkdirAll(configDir, 0755); err != nil {
			return fmt.Errorf("创建配置目录失败: %w", err)
		}
	}

	var data []byte
	var err error

	// 根据文件扩展名判断格式
	ext := strings.ToLower(filepath.Ext(path))
	if ext == ".yaml" || ext == ".yml" {
		data, err = yaml.Marshal(cfg)
		if err != nil {
			return fmt.Errorf("序列化 YAML 配置失败: %w", err)
		}
	} else {
		// 默认为 JSON
		data, err = json.MarshalIndent(cfg, "", "  ")
		if err != nil {
			return fmt.Errorf("序列化 JSON 配置失败: %w", err)
		}
	}

	if err := os.WriteFile(path, data, 0644); err != nil {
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

// GetProtocolByModel 根据 provider 和 model 名称获取协议配置
func (c *Config) GetProtocolByModel(provider, model string) *ProtocolConfig {
	for i := range c.Models {
		if c.Models[i].Provider == provider {
			for _, m := range c.Models[i].Models {
				if m == model {
					return &c.Models[i]
				}
			}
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

// BindChannel 绑定 channel 到 agent（使用 "im_type:chat_id" 格式）
// imPlatform: IM 平台类型（如 "feishu"）
// imKey: IM 平台的 key（如 app_id）
func (c *Config) BindChannel(channelKey, agentName, imPlatform, imKey string) {
	if c.Gateway.ChannelAgents == nil {
		c.Gateway.ChannelAgents = make(map[string]ChannelAgentBinding)
	}
	c.Gateway.ChannelAgents[channelKey] = ChannelAgentBinding{
		Agent: agentName,
		IM: IMInfo{
			Platform: imPlatform,
			Key:      imKey,
		},
	}
}

// GetChannelAgent 获取 channel 绑定的 agent 名称（支持 "im_type:chat_id" 格式）
func (c *Config) GetChannelAgent(channelKey string) string {
	if c.Gateway.ChannelAgents == nil {
		return ""
	}
	binding, ok := c.Gateway.ChannelAgents[channelKey]
	if !ok {
		return ""
	}
	return binding.Agent
}

// GetChannelBinding 获取 channel 绑定的详细信息
func (c *Config) GetChannelBinding(channelKey string) (ChannelAgentBinding, bool) {
	if c.Gateway.ChannelAgents == nil {
		return ChannelAgentBinding{}, false
	}
	binding, ok := c.Gateway.ChannelAgents[channelKey]
	return binding, ok
}

// GetFeishuConfig 获取飞书配置（返回第一个 app_id 的配置）
func (c *Config) GetFeishuConfig() *FeishuAppConfig {
	if c.IM.Feishu == nil || len(c.IM.Feishu) == 0 {
		return nil
	}
	for _, fc := range c.IM.Feishu {
		return &fc
	}
	return nil
}

// GetFeishuAppConfig 根据 app_id 获取飞书配置
func (c *Config) GetFeishuAppConfig(appID string) *FeishuAppConfig {
	if c.IM.Feishu == nil {
		return nil
	}
	fc, ok := c.IM.Feishu[appID]
	if !ok {
		return nil
	}
	return &fc
}

// GetFirstFeishuAppID 获取第一个飞书 app_id
func (c *Config) GetFirstFeishuAppID() string {
	if c.IM.Feishu == nil || len(c.IM.Feishu) == 0 {
		return ""
	}
	for appID := range c.IM.Feishu {
		return appID
	}
	return ""
}
