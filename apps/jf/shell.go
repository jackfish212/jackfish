package main

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/jackfish212/jackfish/config"
	vos "github.com/jackfish212/jackfish/vos"
	"github.com/jackfish212/jackfish/vos/mounts"
)

func init() {
	// 注册 /run 初始化回调：VOS 自动挂载 /run 后写入 profile
	vos.RegisterBuiltinFSFunc(func(v *vos.VirtualOS) error {
		// 向 /run 写入 profile 设置 PATH
		err := v.Write(context.Background(), "/run/profile", strings.NewReader("export PATH=/bin:/sbin:/tools\n"))
		if err != nil {
			log.Printf("[Warning] Failed to write /run/profile: %v", err)
		}
		return nil
	})
}

// getConfigDir 获取配置目录路径，返回 data_dir 路径
func getConfigDir() string {
	return config.GetDataDir()
}

// ShellCommands 定义 VOS Shell 命令封装
type ShellCommands struct {
	v           *vos.VirtualOS
	user        string
	shell       *vos.Shell // 保存 shell 实例以保持状态（如 cd 后的目录）
	agentMgr    *AgentManager
	providerMgr *ProviderManager
	cfg         *config.Config
	sbin        *mounts.FuncFS // /sbin 目录，包含管理命令
}

// NewShellCommands 创建 Shell 命令封装
// user 参数指定当前用户名，用于设置 USER 和 HOME 环境变量
// vosHomePath 是 VOS 中的用户 home 路径（如 /home/main），用于设置初始工作目录
func NewShellCommands(v *vos.VirtualOS, user string, vosHomePath string, agentMgr *AgentManager, providerMgr *ProviderManager, cfg *config.Config) *ShellCommands {
	sc := &ShellCommands{
		v:           v,
		user:        user,
		agentMgr:    agentMgr,
		providerMgr: providerMgr,
		cfg:         cfg,
	}

	// 创建 /sbin 目录并注册管理命令
	sc.sbin = mounts.NewFuncFS()
	sc.registerAdminCommands()
	v.Mount("/sbin", sc.sbin)

	// 创建 Shell 实例并保存，以保持状态（如 cd 后的目录）
	sc.shell = v.Shell(user)
	sc.shell.Env.Set("PATH", "/bin:/sbin:/tools")
	// 设置初始工作目录为用户 home 目录（使用 PWD，与内置命令保持一致）
	if vosHomePath != "" {
		sc.shell.Env.Set("PWD", vosHomePath)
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
		Usage:       "create_agent <name> <provider> <model>",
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

// ExecuteShellCommand 执行 Shell 命令
// 会自动在 PATH (/bin, /sbin, /tools) 中查找命令
func (sc *ShellCommands) ExecuteShellCommand(ctx context.Context, command string) string {
	// 直接用 shell 执行，Shell 会自动在 PATH 中查找命令
	// 去掉命令前的 ! 前缀（因为 ! 不在命令名中）
	command = strings.TrimPrefix(command, "!")
	return sc.executeVOSCommand(ctx, command)
}

// executeVOSCommand 执行 VOS Shell 命令
// 使用保存的 shell 实例以保持状态（如 cd 后的目录）
func (sc *ShellCommands) executeVOSCommand(ctx context.Context, command string) string {
	result := sc.shell.Execute(ctx, command)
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

// getFirstProviderModel 返回第一个可用的 provider 和 model
func (sc *ShellCommands) getFirstProviderModel() (provider string, model string) {
	if len(sc.cfg.Models) > 0 && len(sc.cfg.Models[0].Models) > 0 {
		return sc.cfg.Models[0].Provider, sc.cfg.Models[0].Models[0]
	}
	return "", ""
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
		// 获取可选的 provider 和 model 列表
		modelsInfo, _ := sc.listModelsCmd(ctx, nil, "")
		agentsInfo, _ := sc.listAgentsCmd(ctx, nil, "")

		// 获取第一个可用的 provider 和 model
		firstProvider, firstModel := sc.getFirstProviderModel()
		exampleCmd := ""
		if firstProvider != "" && firstModel != "" {
			exampleCmd = fmt.Sprintf("示例: !create_agent myagent %s %s", firstProvider, firstModel)
		}

		return fmt.Sprintf(`用法: !create_agent <name> <provider_name> <model_name>

%s
%s
%s`, modelsInfo, agentsInfo, exampleCmd), nil
	}

	name := args[0]
	providerName := args[1]
	modelName := args[2]

	// 检查 agent 是否已存在
	if _, exists := sc.agentMgr.GetAgent(name); exists {
		return fmt.Sprintf("Agent %s 已存在", name), nil
	}

	// 使用通用 CreateAgent 函数创建 Agent
	_, err := CreateAgent(sc.v, sc.agentMgr, sc.cfg, sc.providerMgr,
		name,
		providerName,
		modelName,
		20,
		true, // 保存到配置
	)
	if err != nil {
		return fmt.Sprintf("创建 Agent 失败: %v", err), nil
	}

	return fmt.Sprintf("已创建 Agent: %s (provider: %s, model: %s)\n挂载路径: /home/%s", name, providerName, modelName, name), nil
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
