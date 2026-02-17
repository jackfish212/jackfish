package main

import (
	"log/slog"

	"github.com/jackfish212/jackfish/config"
	vos "github.com/jackfish212/jackfish/vos"
)

// initAgents 初始化 Agent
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
