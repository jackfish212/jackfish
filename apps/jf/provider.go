package main

import (
	"jack-fish/llm"
	// 导入 provider 包以触发自动注册
	_ "jack-fish/llm/providers/openai"
	_ "jack-fish/llm/providers/anthropic"
)

// ProviderManager LLM Provider 管理器
type ProviderManager struct {
	clients map[string]llm.Client // modelName -> client
}

// NewProviderManager 创建 Provider 管理器
func NewProviderManager() *ProviderManager {
	return &ProviderManager{
		clients: make(map[string]llm.Client),
	}
}

// CreateClient 为指定模型创建 LLM 客户端
func (pm *ProviderManager) CreateClient(modelConfig *ModelConfig) (llm.Client, error) {
	// 检查缓存
	if client, ok := pm.clients[modelConfig.Name]; ok {
		return client, nil
	}

	// 创建配置
	config := &llm.ProviderConfig{
		Provider: modelConfig.Provider,
		APIKey:   modelConfig.APIKey,
		BaseURL:  modelConfig.BaseURL,
		Model:    modelConfig.Model,
	}

	// 创建客户端
	client, err := llm.CreateClient(config)
	if err != nil {
		return nil, err
	}

	// 缓存客户端
	pm.clients[modelConfig.Name] = client

	return client, nil
}

// GetClient 获取已创建的客户端
func (pm *ProviderManager) GetClient(modelName string) (llm.Client, bool) {
	client, ok := pm.clients[modelName]
	return client, ok
}

// RemoveClient 移除客户端缓存
func (pm *ProviderManager) RemoveClient(modelName string) {
	delete(pm.clients, modelName)
}

// ListProviders 列出所有支持的 provider
func (pm *ProviderManager) ListProviders() []string {
	return llm.ListProviders()
}
