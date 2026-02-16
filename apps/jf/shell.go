package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/jackfish212/jackfish/config"
	vos "github.com/jackfish212/jackfish/vos"
	"github.com/jackfish212/jackfish/vos/mounts"
)

// getConfigDir 获取配置目录路径，返回 data_dir 路径
func getConfigDir() string {
	return config.GetDataDir()
}

// ShellCommands 定义 VOS Shell 命令封装
type ShellCommands struct {
	v           *vos.VirtualOS
	agentMgr    *AgentManager
	providerMgr *ProviderManager
	cfg         *config.Config
	sbin        *mounts.FuncFS // /sbin 目录，包含管理命令
}

// NewShellCommands 创建 Shell 命令封装
// vosHomePath 是 VOS 中的用户 home 路径（如 /home/main），用于设置初始工作目录
func NewShellCommands(v *vos.VirtualOS, vosHomePath string, agentMgr *AgentManager, providerMgr *ProviderManager, cfg *config.Config) *ShellCommands {
	sc := &ShellCommands{
		v:           v,
		agentMgr:    agentMgr,
		providerMgr: providerMgr,
		cfg:         cfg,
	}

	// 创建 /sbin 目录并注册管理命令
	sc.sbin = mounts.NewFuncFS()
	sc.registerAdminCommands()
	v.Mount("/sbin", sc.sbin)

	// 设置 Shell 环境
	shell := v.Shell()
	shell.Env.Set("PATH", "/bin:/sbin:/tools")
	// 设置初始工作目录为用户 home 目录（使用 PWD，与内置命令保持一致）
	if vosHomePath != "" {
		shell.Env.Set("PWD", vosHomePath)
	}

	return sc
}

// registerAdminCommands 注册管理命令到 /sbin
func (sc *ShellCommands) registerAdminCommands() {
	sc.sbin.RegisterFunc("list_models", sc.listModelsCmd, mounts.FuncMeta{
		Description: "列出所有可用模型",
		Usage:       "list_models",
	})
	sc.sbin.RegisterFunc("list_agents", sc.listAgentsCmd, mounts.FuncMeta{
		Description: "列出所有 Agent",
		Usage:       "list_agents",
	})
	sc.sbin.RegisterFunc("switch_model", sc.switchModelCmd, mounts.FuncMeta{
		Description: "切换当前 Agent 使用的模型",
		Usage:       "switch_model <model_name>",
	})
	sc.sbin.RegisterFunc("switch_agent", sc.switchAgentCmd, mounts.FuncMeta{
		Description: "切换当前 Channel 绑定的 Agent",
		Usage:       "switch_agent <agent_name>",
	})
	sc.sbin.RegisterFunc("create_agent", sc.createAgentCmd, mounts.FuncMeta{
		Description: "创建新 Agent",
		Usage:       "create_agent <name> <model_name>",
	})
	sc.sbin.RegisterFunc("bind_channel", sc.bindChannelCmd, mounts.FuncMeta{
		Description: "绑定 Channel 到 Agent",
		Usage:       "bind_channel <channel_id> <agent_name>",
	})
	sc.sbin.RegisterFunc("list_channels", sc.listChannelsCmd, mounts.FuncMeta{
		Description: "列出 Channel 绑定",
		Usage:       "list_channels",
	})
	sc.sbin.RegisterFunc("add_model", sc.addModelCmd, mounts.FuncMeta{
		Description: "添加模型",
		Usage:       "add_model",
	})
}

// SetupShellVOS 设置用于 Shell 命令的 VOS
// user 参数指定当前用户，函数会创建 /home/<user>/ 目录（如果不存在）
// 返回 VOS 实例和 VOS 中的用户 home 路径（如 /home/main）
func SetupShellVOS(user string) (*vos.VirtualOS, string, error) {
	v := vos.New()

	// VOS 中的用户 home 路径
	vosHomePath := ""

	// 检查/创建用户目录
	if user != "" {
		homeDir := filepath.Join(getConfigDir(), "home", user)
		if _, err := os.Stat(homeDir); err != nil {
			if os.IsNotExist(err) {
				// 目录不存在，创建它
				if err := os.MkdirAll(homeDir, 0755); err != nil {
					return nil, "", fmt.Errorf("failed to create user home directory /home/%s/: %v", user, err)
				}
			} else {
				return nil, "", fmt.Errorf("failed to access user home directory /home/%s/: %v", user, err)
			}
		}
		vosHomePath = "/home/" + user
	}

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

	// 挂载配置目录到 /etc（只读，符合 Linux 规范）
	configDir := getConfigDir()
	if _, err := os.Stat(configDir); err == nil {
		v.Mount("/etc", mounts.NewLocalFS(configDir, vos.PermRO))
	}

	// 更新系统信息，包含配置路径
	system.AddFile("version.txt", []byte(fmt.Sprintf(`JF Version 1.0.0
Build: %s
Go Version: %s
Config Dir: %s
`, "2024-02-15", runtime.Version(), configDir)), vos.PermRO)

	v.Mount("/system", system)

	// 挂载临时目录（可写）
	tmp := mounts.NewMemFS(vos.PermRW)
	v.Mount("/tmp", tmp)

	// 挂载用户目录 data_dir/home/<user> 到 /home
	if user != "" {
		homeDir := filepath.Join(getConfigDir(), "home", user)
		if _, err := os.Stat(homeDir); err == nil {
			v.Mount("/home", mounts.NewLocalFS(homeDir, vos.PermRW))
		}
	}

	return v, vosHomePath, nil
}

// ExecuteShellCommand 执行 Shell 命令
// 会自动在 PATH (/bin, /sbin, /tools) 中查找命令
func (sc *ShellCommands) ExecuteShellCommand(ctx context.Context, command string) string {
	// 直接用 shell 执行，Shell 会自动在 PATH 中查找命令
	// 去掉命令前的 ! 前缀（因为 ! 不在命令名中）
	command = strings.TrimPrefix(command, "!")
	return sc.executeVOSCommand(ctx, command)
}

// executeVOSCommand 执行 VOS Shell 命令
func (sc *ShellCommands) executeVOSCommand(ctx context.Context, command string) string {
	shell := sc.v.Shell()
	shell.Env.Set("PATH", "/bin:/sbin")
	result := shell.Execute(ctx, command)
	if result.Code != 0 {
		return fmt.Sprintf("Error (exit code %d): %s", result.Code, result.Output)
	}
	return result.Output
}

// listModelsCmd 列出所有可用模型
func (sc *ShellCommands) listModelsCmd(ctx context.Context, args []string, stdin string) (string, error) {
	var sb strings.Builder
	sb.WriteString("可用模型:\n")
	for _, model := range sc.cfg.Models {
		sb.WriteString(fmt.Sprintf("  - %s (%s/%v)\n", model.Provider, model.Protocol, model.Models))
	}
	return sb.String(), nil
}

// listAgentsCmd 列出所有 Agent
func (sc *ShellCommands) listAgentsCmd(ctx context.Context, args []string, stdin string) (string, error) {
	var sb strings.Builder
	sb.WriteString("可用 Agent:\n")
	for _, agent := range sc.agentMgr.ListAgents() {
		sb.WriteString(fmt.Sprintf("  - %s (provider: %s)\n", agent.Name, agent.Provider))
	}
	return sb.String(), nil
}

// switchModelCmd 切换协议
func (sc *ShellCommands) switchModelCmd(ctx context.Context, args []string, stdin string) (string, error) {
	if len(args) < 2 {
		return "用法: !switch_model <provider_name> <model_name>", nil
	}

	providerName := args[0]
	modelName := args[1]
	protocolConfig := sc.cfg.GetProtocolByModel(providerName, modelName)
	if protocolConfig == nil {
		return fmt.Sprintf("协议不存在: provider=%s, model=%s", providerName, modelName), nil
	}

	// 创建新的 LLM 客户端
	client, err := sc.providerMgr.CreateClient(protocolConfig, modelName)
	if err != nil {
		return fmt.Sprintf("创建客户端失败: %v", err), nil
	}

	// 更新所有 Agent 的协议
	for _, agent := range sc.agentMgr.ListAgents() {
		agent.SwitchModel(client)
	}

	return fmt.Sprintf("已切换到协议: %s (model: %s)", providerName, modelName), nil
}

// switchAgentCmd 切换 Agent
func (sc *ShellCommands) switchAgentCmd(ctx context.Context, args []string, stdin string) (string, error) {
	if len(args) < 1 {
		return "用法: !switch_agent <agent_name>", nil
	}

	agentName := args[0]
	_, ok := sc.agentMgr.GetAgent(agentName)
	if !ok {
		return fmt.Sprintf("Agent 不存在: %s", agentName), nil
	}

	// 这里需要知道 channel_id，暂时返回提示
	return fmt.Sprintf("请使用 !bind_channel <channel_id> %s 来绑定", agentName), nil
}

// createAgentCmd 创建新 Agent
func (sc *ShellCommands) createAgentCmd(ctx context.Context, args []string, stdin string) (string, error) {
	if len(args) < 3 {
		return "用法: !create_agent <name> <provider_name> <model_name>", nil
	}

	name := args[0]
	providerName := args[1]
	modelName := args[2]

	// 检查协议是否存在
	protocolConfig := sc.cfg.GetProtocolByModel(providerName, modelName)
	if protocolConfig == nil {
		return fmt.Sprintf("协议不存在: provider=%s, model=%s", providerName, modelName), nil
	}

	// 创建 LLM 客户端
	client, err := sc.providerMgr.CreateClient(protocolConfig, modelName)
	if err != nil {
		return fmt.Sprintf("创建客户端失败: %v", err), nil
	}

	// 创建 Agent
	agent := NewAgent(sc.v, name, providerName, modelName, "你是一个智能助手。", 20, client)
	agent.Reset()

	// 注册 Agent
	sc.agentMgr.RegisterAgent(agent)

	// 初始化 Agent 的 home 目录和 memory 文件
	if err := sc.initAgentHome(name); err != nil {
		return fmt.Sprintf("已创建 Agent: %s，但初始化 home 目录失败: %v", name, err), nil
	}

	// 保存配置
	sc.cfg.AddAgent(config.AgentConfig{
		Name:         name,
		Provider:     providerName,
		Model:        modelName,
		SystemPrompt: "你是一个智能助手。",
		MaxTurns:     20,
	})
	config.SaveConfig(sc.cfg)

	return fmt.Sprintf("已创建 Agent: %s (provider: %s, model: %s)", name, providerName, modelName), nil
}

// initAgentHome 初始化 Agent 的 home 目录，包括 memory 目录和基础文件
func (sc *ShellCommands) initAgentHome(agentName string) error {
	homeDir := filepath.Join(getConfigDir(), "home", agentName)
	memoryDir := filepath.Join(homeDir, "memory")

	// 创建 memory 目录
	if err := os.MkdirAll(memoryDir, 0755); err != nil {
		return fmt.Errorf("failed to create memory directory: %v", err)
	}

	// 创建 AGENT.md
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
	if err := os.WriteFile(filepath.Join(memoryDir, "AGENT.md"), []byte(agentMD), 0644); err != nil {
		return fmt.Errorf("failed to create AGENT.md: %v", err)
	}

	// 创建 SOUL.md
	soulMD := `# 灵魂

## 核心特质

- 乐于助人
- 诚实可靠
- 积极进取

## 沟通风格

- 简洁明了
- 专业友好
`
	if err := os.WriteFile(filepath.Join(memoryDir, "SOUL.md"), []byte(soulMD), 0644); err != nil {
		return fmt.Errorf("failed to create SOUL.md: %v", err)
	}

	return nil
}

// bindChannelCmd 绑定 Channel 到 Agent（使用 "im_type:chat_id" 格式，如 "feishu:oc_xxx"）
func (sc *ShellCommands) bindChannelCmd(ctx context.Context, args []string, stdin string) (string, error) {
	if len(args) < 2 {
		return "用法: !bind_channel <channel_id> <agent_name>\n示例: !bind_channel oc_xxx agent1", nil
	}

	channelID := args[0]
	agentName := args[1]

	// 检查 Agent 是否存在
	_, ok := sc.agentMgr.GetAgent(agentName)
	if !ok {
		return fmt.Sprintf("Agent 不存在: %s", agentName), nil
	}

	// 获取第一个飞书 app_id
	appID := sc.cfg.GetFirstFeishuAppID()
	if appID == "" {
		return "未配置飞书应用", nil
	}

	// 使用 "feishu:chat_id" 格式
	channelKey := "feishu:" + channelID

	// 绑定（包含 IM 平台信息）
	sc.agentMgr.BindChannelByName(channelKey, agentName)
	sc.cfg.BindChannel(channelKey, agentName, "feishu", appID)
	config.SaveConfig(sc.cfg)

	return fmt.Sprintf("已将 Channel %s 绑定到 Agent: %s (im: feishu, key: %s)", channelKey, agentName, appID), nil
}

// listChannelsCmd 列出 Channel 绑定（显示 "im_type:chat_id" 格式）
func (sc *ShellCommands) listChannelsCmd(ctx context.Context, args []string, stdin string) (string, error) {
	var sb strings.Builder
	sb.WriteString("Channel 绑定 (格式: channel -> agent [im:platform:key]):\n")
	bindings := sc.cfg.Gateway.ChannelAgents
	if len(bindings) == 0 {
		sb.WriteString("  (无绑定)\n")
	} else {
		for channelKey, binding := range bindings {
			sb.WriteString(fmt.Sprintf("  %s -> %s [im:%s:%s]\n", channelKey, binding.Agent, binding.IM.Platform, binding.IM.Key))
		}
	}
	return sb.String(), nil
}

// addModelCmd 添加模型（交互式引导）
func (sc *ShellCommands) addModelCmd(ctx context.Context, args []string, stdin string) (string, error) {
	return "请使用交互式配置添加模型: 运行程序后按提示操作", nil
}

// SaveChannelBinding 保存 channel 绑定到配置文件
// channelKey: 格式为 "feishu:chat_id"
// agentName: Agent 名称
// imPlatform: IM 平台类型（如 "feishu"）
// imKey: IM 平台的 key（如 app_id）
func (sc *ShellCommands) SaveChannelBinding(channelKey, agentName, imPlatform, imKey string) {
	log.Printf("[Config] Binding channel %s to agent %s (im: %s, key: %s)", channelKey, agentName, imPlatform, imKey)
	sc.cfg.BindChannel(channelKey, agentName, imPlatform, imKey)
	if err := config.SaveConfig(sc.cfg); err != nil {
		log.Printf("[Error] Failed to save channel binding to config: %v", err)
	} else {
		log.Printf("[Config] Successfully saved channel binding to config file")
		log.Printf("[Config] Current gateway bindings: %v", sc.cfg.Gateway.ChannelAgents)
	}
}

// GetFirstFeishuAppID 获取第一个飞书 app_id
func (sc *ShellCommands) GetFirstFeishuAppID() string {
	return sc.cfg.GetFirstFeishuAppID()
}
