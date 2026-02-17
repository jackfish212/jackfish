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
	dailyDir := filepath.Join(memoryDir, "daily")
	topicsDir := filepath.Join(memoryDir, "topics")
	sessionsDir := filepath.Join(memoryDir, "sessions")

	// 创建 home 目录及 memory 子目录
	for _, dir := range []string{homeDir, memoryDir, dailyDir, topicsDir, sessionsDir} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			slog.Error("Failed to create directory", "path", dir, "error", err)
			return fmt.Errorf("failed to create directory %s: %w", dir, err)
		}
	}
	slog.Debug("Created home directory structure", "path", homeDir)

	// 创建 facts.json（结构化事实存储）
	factsPath := filepath.Join(memoryDir, "facts.json")
	if _, err := os.Stat(factsPath); os.IsNotExist(err) {
		slog.Debug("Creating default facts.json", "path", factsPath)
		if err := os.WriteFile(factsPath, []byte("{}\n"), 0644); err != nil {
			slog.Error("Failed to create facts.json", "path", factsPath, "error", err)
			return fmt.Errorf("failed to create facts.json: %w", err)
		}
	}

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

## Memory System

你每次会话都是全新的。以下是你的记忆系统，请在会话开始时主动加载记忆。

### 会话启动流程
1. `+"`memo session`"+` — 读取今日对话历史（核心上下文）
2. `+"`memo today`"+` — 读取今日手动记录
3. `+"`memo facts`"+` — 查看结构化事实
4. 如果需要更多上下文：`+"`memo session recent 3`"+`
5. 如果是主会话：`+"`read ~/MEMORY.md`"+` — 加载长期记忆

### 快捷命令

| 命令 | 用途 |
|------|------|
| `+"`memo add \"...\"`"+` | 记录到今日日志 |
| `+"`memo add --topic NAME \"...\"`"+` | 记录到主题文件 |
| `+"`memo set KEY VALUE`"+` | 存储结构化事实 |
| `+"`memo get KEY`"+` | 查询事实 |
| `+"`memo search QUERY`"+` | 搜索所有记忆 |
| `+"`memo today`"+` | 读今日日志 |
| `+"`memo recent [N]`"+` | 读最近 N 天 |
| `+"`memo topic NAME`"+` | 读主题文件 |
| `+"`memo facts`"+` | 列出所有事实 |
| `+"`memo topics`"+` | 列出所有主题 |
| `+"`memo session`"+` | 读今日对话记录 |
| `+"`memo session YYYY-MM-DD`"+` | 读指定日期的对话 |
| `+"`memo session recent [N]`"+` | 读最近 N 天的对话 |
| `+"`memo sessions`"+` | 列出所有对话日期 |
| `+"`memo summary`"+` | 记忆概览 |

### 文件结构
- `+"`~/memory/daily/YYYY-MM-DD.md`"+` — 每日日志
- `+"`~/memory/sessions/YYYY-MM-DD.md`"+` — 对话历史（自动记录）
- `+"`~/memory/topics/*.md`"+` — 按主题组织的知识
- `+"`~/memory/facts.json`"+` — 结构化事实（快速 KV 查询）
- `+"`~/MEMORY.md`"+` — 长期策展记忆

### 对话历史
每次对话会自动保存到 sessions 文件。你可以通过 `+"`memo session`"+` 回顾之前的对话。
这是你理解上下文的核心来源——因为你是无状态的，sessions 就是你的"短期记忆"。

### 会话启动建议流程
1. `+"`memo session`"+` — 看今日已有的对话（最重要）
2. `+"`memo today`"+` — 看今日手动记录
3. `+"`memo facts`"+` — 看结构化事实
4. 如果需要更多上下文：`+"`memo session recent 3`"+`

### 记忆原则
- 重要事件 → `+"`memo add \"...\"`"+`
- 结构化信息（偏好、常量）→ `+"`memo set key value`"+`
- 对话自动记录，无需手动保存
- 定期将 daily 和 sessions 中的洞察提炼到 `+"`~/MEMORY.md`"+` 和 topics
- 记忆写到文件里，不要只在脑中记。文件比记忆持久。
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
