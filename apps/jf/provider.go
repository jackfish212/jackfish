package main

import (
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
	return &ProviderManager{
		clients: make(map[string]llm.Client),
	}
}

// CreateClient 为指定协议创建 LLM 客户端
func (pm *ProviderManager) CreateClient(protocolConfig *config.ProtocolConfig, model string) (llm.Client, error) {
	// 检查缓存
	cacheKey := protocolConfig.Provider + "/" + model
	if client, ok := pm.clients[cacheKey]; ok {
		return client, nil
	}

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
		return nil, err
	}

	// 缓存客户端
	pm.clients[cacheKey] = client

	return client, nil
}

// GetClient 获取已创建的客户端
func (pm *ProviderManager) GetClient(providerName string) (llm.Client, bool) {
	client, ok := pm.clients[providerName]
	return client, ok
}

// RemoveClient 移除客户端缓存
func (pm *ProviderManager) RemoveClient(providerName string) {
	delete(pm.clients, providerName)
}

// ListProviders 列出所有支持的 provider
func (pm *ProviderManager) ListProviders() []string {
	return llm.ListProviders()
}
