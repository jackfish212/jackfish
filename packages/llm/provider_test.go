package llm

import (
	"testing"
)

// TestProviderConstants verifies provider constants are defined.
// 用户故事：开发者需要使用预定义的 Provider 常量来避免字符串拼写错误。
func TestProviderConstants(t *testing.T) {
	if ProviderOpenAI == "" {
		t.Error("ProviderOpenAI should not be empty")
	}
}

// TestNewProviderConfig verifies creating a new provider config.
// 用户故事：用户需要创建一个基本的 Provider 配置，包含 Provider 类型和 API Key。
func TestNewProviderConfig(t *testing.T) {
	config := NewProviderConfig(ProviderOpenAI, "sk-test")
	if config.Provider != ProviderOpenAI {
		t.Errorf("Provider = %q, want %q", config.Provider, ProviderOpenAI)
	}
}

// TestProviderConfigFromJSON verifies creating provider config from JSON.
// 用户故事：用户希望从 JSON 字符串创建 Provider 配置，以便配置的序列化和反序列化。
func TestProviderConfigFromJSON(t *testing.T) {
	jsonStr := `{"provider":"openai","api_key":"sk-test","model":"gpt-4","extra":{"timeout":30}}`
	cfg, err := ProviderConfigFromJSON(jsonStr)
	if err != nil {
		t.Fatalf("ProviderConfigFromJSON() error = %v", err)
	}
	if cfg.Provider != "openai" {
		t.Errorf("Provider = %q, want %q", cfg.Provider, "openai")
	}
	if cfg.Model != "gpt-4" {
		t.Errorf("Model = %q, want %q", cfg.Model, "gpt-4")
	}
}

// TestProviderConfigFromJSONInvalid verifies error handling for invalid JSON.
// 用户故事：当传入无效的 JSON 时，用户希望获得明确的错误提示。
func TestProviderConfigFromJSONInvalid(t *testing.T) {
	jsonStr := `{invalid json}`
	_, err := ProviderConfigFromJSON(jsonStr)
	if err == nil {
		t.Error("ProviderConfigFromJSON() should return error for invalid JSON")
	}
}
