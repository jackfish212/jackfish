package main

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/jackfish212/jackfish/config"
	vos "github.com/jackfish212/jackfish/vos"
	"github.com/jackfish212/jackfish/vos/mounts"
)

// getConfigDir 获取配置目录路径，返回 data_dir 路径
func getConfigDir() string {
	return config.GetDataDir()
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

// CreateAgent 创建 Agent 的通用函数
// 可以被初始化代码和 FuncFS 命令共同使用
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
