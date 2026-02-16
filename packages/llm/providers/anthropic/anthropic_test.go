package anthropic

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/jackfish212/jackfish/llm"
)

// TestNewClient verifies creating a new Anthropic client.
// 用户故事：用户需要使用 API Key 创建 Anthropic 客户端来调用 Claude 等模型服务。
func TestNewClient(t *testing.T) {
	config := &llm.ProviderConfig{APIKey: "sk-ant-test"}
	client, err := New(config)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if client == nil {
		t.Error("client should not be nil")
	}
}

// TestNewClientMissingKey verifies error handling when API key is missing.
// 用户故事：当用户忘记设置 API Key 时，希望获得明确的错误提示。
func TestNewClientMissingKey(t *testing.T) {
	config := &llm.ProviderConfig{}
	_, err := New(config)
	if err != llm.ErrInvalidConfig {
		t.Errorf("error = %v, want %v", err, llm.ErrInvalidConfig)
	}
}

// TestNewClientFromTestConfig verifies creating client from test config file.
// 用户故事：开发者希望从配置文件创建客户端，便于管理不同环境的配置。
func TestNewClientFromTestConfig(t *testing.T) {
	// Get directory of this file
	_, filename, _, _ := runtime.Caller(0)
	dir := filepath.Dir(filename)

	// Read test configuration file
	configPath := filepath.Join(dir, "anthropic.test.json")
	configData, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("Failed to read test config: %v", err)
	}

	config, err := llm.ProviderConfigFromJSON(string(configData))
	if err != nil {
		t.Fatalf("ProviderConfigFromJSON() error = %v", err)
	}

	client, err := New(config)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if client == nil {
		t.Error("client should not be nil")
	}

	// Verify configuration
	if config.Provider != "anthropic" {
		t.Errorf("Provider = %q, want %q", config.Provider, "anthropic")
	}
	if config.BaseURL != "https://open.bigmodel.cn/api/anthropic" {
		t.Errorf("BaseURL = %q, want %q", config.BaseURL, "https://open.bigmodel.cn/api/anthropic")
	}
	if config.Model != "glm-4.7" {
		t.Errorf("Model = %q, want %q", config.Model, "glm-4.7")
	}
}
