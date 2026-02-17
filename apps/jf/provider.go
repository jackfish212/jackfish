package main

import (
	"log/slog"

	"github.com/jackfish212/jackfish/config"
	"github.com/jackfish212/jackfish/llm"
	// 导入 provider 包以触发自动注册
	_ "github.com/jackfish212/jackfish/llm/providers/openai"
	_ "github.com/jackfish212/jackfish/llm/providers/anthropic"
)

// ProviderManager LLM Provider 管理器
type ProviderManager struct {
	clients map[string]llm.Client // provider -> client
}

// NewProviderManager 创建 Provider 管理器
func NewProviderManager() *ProviderManager {
	slog.Debug("Creating ProviderManager")
	return &ProviderManager{
		clients: make(map[string]llm.Client),
	}
}

// CreateClient 为指定协议创建 LLM 客户端
func (pm *ProviderManager) CreateClient(protocolConfig *config.ProtocolConfig, model string) (llm.Client, error) {
	// 检查缓存
	cacheKey := protocolConfig.Provider + "/" + model
	if client, ok := pm.clients[cacheKey]; ok {
		slog.Debug("Using cached LLM client", "cache_key", cacheKey)
		return client, nil
	}

	slog.Debug("Creating new LLM client", "provider", protocolConfig.Provider, "model", model, "protocol", protocolConfig.Protocol)

	// 创建配置
	config := &llm.ProviderConfig{
		Provider: protocolConfig.Protocol,
		APIKey:   protocolConfig.APIKey,
		BaseURL:  protocolConfig.BaseURL,
		Model:    model,
	}

	// 创建客户端
	client, err := llm.CreateClient(config)
	if err != nil {
		slog.Error("Failed to create LLM client", "provider", protocolConfig.Provider, "error", err)
		return nil, err
	}

	// 缓存客户端
	pm.clients[cacheKey] = client
	slog.Debug("LLM client created and cached", "cache_key", cacheKey)

	return client, nil
}

// GetClient 获取已创建的客户端
func (pm *ProviderManager) GetClient(providerName string) (llm.Client, bool) {
	client, ok := pm.clients[providerName]
	slog.Debug("Getting cached client", "provider", providerName, "found", ok)
	return client, ok
}

// RemoveClient 移除客户端缓存
func (pm *ProviderManager) RemoveClient(providerName string) {
	slog.Debug("Removing client from cache", "provider", providerName)
	delete(pm.clients, providerName)
}

// ListProviders 列出所有支持的 provider
func (pm *ProviderManager) ListProviders() []string {
	providers := llm.ListProviders()
	slog.Debug("Listing available providers", "providers", providers)
	return providers
}
