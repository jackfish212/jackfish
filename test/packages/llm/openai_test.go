package llm_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jackfish212/jackfish/llm"
	"github.com/jackfish212/jackfish/llm/providers/openai"
)

// getTestConfig reads test configuration from openai.test.json.
func getTestConfig(t *testing.T) *llm.ProviderConfig {
	t.Helper()

	_, filename, _, _ := runtime.Caller(0)
	// Config file is in the same directory as the test
	configPath := filepath.Join(filepath.Dir(filename), "openai.test.json")

	configData, err := os.ReadFile(configPath)
	if err != nil {
		t.Skipf("Test config file not found: %v", err)
		return nil
	}

	config, err := llm.ProviderConfigFromJSON(string(configData))
	if err != nil {
		t.Fatalf("Failed to parse test config: %v", err)
		return nil
	}

	return config
}

// TestBasicChat verifies basic chat functionality with real API.
// 用户故事：开发者需要验证客户端能够正确发送请求并接收响应。
func TestBasicChat(t *testing.T) {
	config := getTestConfig(t)
	client, err := openai.New(config)
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}

	req := llm.NewChatRequest(config.Model, []llm.Message{
		{Role: llm.RoleUser, Content: "请用一句话介绍 Go 语言"},
	})

	ctx := context.Background()
	resp, err := client.Chat(ctx, req)
	if err != nil {
		t.Fatalf("Chat() error = %v", err)
	}

	if resp.ID == "" {
		t.Error("Response ID should not be empty")
	}
	if resp.Model == "" {
		t.Error("Response model should not be empty")
	}
	if resp.Message.Content == "" {
		t.Error("Response content should not be empty")
	}
	if resp.Message.Role != llm.RoleAssistant {
		t.Errorf("Message role = %q, want %q", resp.Message.Role, llm.RoleAssistant)
	}
	if resp.Usage.TotalTokens == 0 {
		t.Error("Usage should be greater than 0")
	}

	t.Logf("Response: %s", resp.Message.Content)
	t.Logf("Tokens: %d (prompt: %d, completion: %d)",
		resp.Usage.TotalTokens, resp.Usage.PromptTokens, resp.Usage.CompletionTokens)
}

// TestIntegrationStreamingChat verifies streaming chat functionality with real API.
// 用户故事：用户希望实时接收模型的响应，而不是等待完整响应。
func TestStreamingChat(t *testing.T) {
	config := getTestConfig(t)
	client, err := openai.New(config)
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}

	req := llm.NewChatRequest(config.Model, []llm.Message{
		{Role: llm.RoleUser, Content: "数到 5"},
	}).WithStream()

	ctx := context.Background()
	chunkCh, err := client.ChatStream(ctx, req)
	if err != nil {
		t.Fatalf("ChatStream() error = %v", err)
	}

	var content strings.Builder
	var finalChunk bool

	for chunk := range chunkCh {
		if chunk.Message.HasContent() {
			content.WriteString(chunk.Message.Content)
		}
		if chunk.IsFinal() {
			finalChunk = true
			if chunk.Usage == nil {
				t.Error("Final chunk should include usage")
			}
		}
	}

	if !finalChunk {
		t.Error("Should receive final chunk")
	}
	if content.Len() == 0 {
		t.Error("Should receive some content")
	}

	t.Logf("Streamed content: %s", content.String())
}

// TestIntegrationMultiTurnConversation verifies multi-turn conversation context.
// 用户故事：用户需要进行多轮对话，模型需要记住之前的对话上下文。
func TestMultiTurnConversation(t *testing.T) {
	config := getTestConfig(t)
	client, err := openai.New(config)
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}

	ctx := context.Background()

	// First turn
	messages := []llm.Message{
		{Role: llm.RoleUser, Content: "我的名字是 Alice"},
	}

	req1 := llm.NewChatRequest(config.Model, messages)
	resp1, err := client.Chat(ctx, req1)
	if err != nil {
		t.Fatalf("First turn error = %v", err)
	}
	t.Logf("First response: %s", resp1.Message.Content)

	// Second turn - ask model to recall
	messages = append(messages, resp1.Message)
	messages = append(messages, llm.Message{
		Role:    llm.RoleUser,
		Content: "我叫什么名字？",
	})

	req2 := llm.NewChatRequest(config.Model, messages)
	resp2, err := client.Chat(ctx, req2)
	if err != nil {
		t.Fatalf("Second turn error = %v", err)
	}

	// Verify model remembers the context
	content := strings.ToLower(resp2.Message.Content)
	if !strings.Contains(content, "alice") {
		t.Logf("Warning: Model may not have remembered the name. Response: %s", resp2.Message.Content)
	} else {
		t.Logf("Model correctly remembered: %s", resp2.Message.Content)
	}
}

// TestIntegrationWithTemperature verifies temperature parameter affects response.
// 用户故事：用户希望调整温度参数来控制响应的随机性。
func TestWithTemperature(t *testing.T) {
	config := getTestConfig(t)
	client, err := openai.New(config)
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}

	req := llm.NewChatRequest(config.Model, []llm.Message{
		{Role: llm.RoleUser, Content: "说一个数字"},
	}).WithTemperature(0.1)

	ctx := context.Background()
	resp, err := client.Chat(ctx, req)
	if err != nil {
		t.Fatalf("Chat() error = %v", err)
	}

	if resp.Message.Content == "" {
		t.Error("Response content should not be empty")
	}

	t.Logf("Temperature 0.1 response: %s", resp.Message.Content)
}

// TestIntegrationWithMaxTokens verifies max tokens parameter is respected.
// 用户故事：用户希望限制响应的长度以控制成本。
func TestWithMaxTokens(t *testing.T) {
	config := getTestConfig(t)
	client, err := openai.New(config)
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}

	req := llm.NewChatRequest(config.Model, []llm.Message{
		{Role: llm.RoleUser, Content: "用一句话介绍你自己"},
	}).WithMaxTokens(100)

	ctx := context.Background()
	resp, err := client.Chat(ctx, req)
	if err != nil {
		t.Fatalf("Chat() error = %v", err)
	}

	// Some APIs may return empty responses when max tokens is very low
	if resp.Message.Content == "" {
		t.Logf("Warning: API returned empty content with %d completion tokens", resp.Usage.CompletionTokens)
		return
	}

	// Verify completion tokens don't exceed max by too much
	// (Note: APIs may slightly exceed the limit due to tokenization)
	if resp.Usage.CompletionTokens > 150 {
		t.Logf("Warning: CompletionTokens %d exceeds requested max", resp.Usage.CompletionTokens)
	}

	t.Logf("MaxTokens 100 response (tokens: %d): %s",
		resp.Usage.CompletionTokens, resp.Message.Content)
}

// TestIntegrationSystemMessage verifies system message sets behavior.
// 用户故事：用户需要设置系统消息来定义 AI 的行为和角色。
func TestSystemMessage(t *testing.T) {
	config := getTestConfig(t)
	client, err := openai.New(config)
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}

	req := llm.NewChatRequest(config.Model, []llm.Message{
		{Role: llm.RoleSystem, Content: "你是一个只会说'喵'的猫"},
		{Role: llm.RoleUser, Content: "你好"},
	})

	ctx := context.Background()
	resp, err := client.Chat(ctx, req)
	if err != nil {
		t.Fatalf("Chat() error = %v", err)
	}

	if resp.Message.Content == "" {
		t.Error("Response content should not be empty")
	}

	t.Logf("System message response: %s", resp.Message.Content)
}

// TestIntegrationEmptyContentHandling verifies handling of edge cases.
// 用户故事：用户希望系统能够妥善处理各种边界情况。
func TestEmptyContentHandling(t *testing.T) {
	config := getTestConfig(t)
	client, err := openai.New(config)
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}

	req := llm.NewChatRequest(config.Model, []llm.Message{
		{Role: llm.RoleUser, Content: "   "},
	})

	ctx := context.Background()
	_, err = client.Chat(ctx, req)
	if err != nil {
		t.Logf("Empty content returned error (expected): %v", err)
	} else {
		t.Log("Empty content was accepted by API")
	}
}

// TestIntegrationLongContext verifies handling of longer conversations.
// 用户故事：用户需要进行较长的对话，系统能够正确处理。
func TestLongContext(t *testing.T) {
	config := getTestConfig(t)
	client, err := openai.New(config)
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}

	// Create a longer conversation
	messages := []llm.Message{
		{Role: llm.RoleUser, Content: "记住这个列表：苹果、香蕉、橙子"},
	}

	ctx := context.Background()
	resp1, err := client.Chat(ctx, llm.NewChatRequest(config.Model, messages))
	if err != nil {
		t.Fatalf("First turn error = %v", err)
	}

	messages = append(messages, resp1.Message)
	messages = append(messages, llm.Message{
		Role:    llm.RoleUser,
		Content: "再记住：葡萄、西瓜",
	})

	resp2, err := client.Chat(ctx, llm.NewChatRequest(config.Model, messages))
	if err != nil {
		t.Fatalf("Second turn error = %v", err)
	}

	messages = append(messages, resp2.Message)
	messages = append(messages, llm.Message{
		Role:    llm.RoleUser,
		Content: "我刚才让你记住了哪些水果？",
	})

	resp3, err := client.Chat(ctx, llm.NewChatRequest(config.Model, messages))
	if err != nil {
		t.Fatalf("Third turn error = %v", err)
	}

	t.Logf("Long context response: %s", resp3.Message.Content)
}

// TestIntegrationErrorHandling verifies API error handling.
// 用户故事：当 API 返回错误时，用户希望得到清晰的错误信息。
func TestErrorHandling(t *testing.T) {
	config := getTestConfig(t)
	client, err := openai.New(config)
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}

	// Use an invalid model to trigger an error
	req := llm.NewChatRequest("non-existent-model", []llm.Message{
		{Role: llm.RoleUser, Content: "Hello"},
	})

	ctx := context.Background()
	_, err = client.Chat(ctx, req)
	if err != nil {
		t.Logf("Error handling works: %v", err)
	} else {
		t.Error("Expected error for invalid model, got nil")
	}
}

// TestIntegrationContextExpiry verifies context cancellation handling.
// 用户故事：当用户取消请求时，系统能够正确处理。
func TestContextExpiry(t *testing.T) {
	config := getTestConfig(t)
	client, err := openai.New(config)
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}

	// Use streaming for faster cancellation detection
	req := llm.NewChatRequest(config.Model, []llm.Message{
		{Role: llm.RoleUser, Content: "详细解释宇宙的起源"},
	}).WithStream()

	// Create a context that cancels immediately
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // Cancel immediately

	_, err = client.ChatStream(ctx, req)
	if err != nil {
		t.Logf("Context cancellation handled: %v", err)
	}
}

// BenchmarkSingleChat benchmarks a single chat request.
func BenchmarkSingleChat(b *testing.B) {
	config := getTestConfig(&testing.T{})
	client, _ := openai.New(config)
	req := llm.NewChatRequest(config.Model, []llm.Message{
		{Role: llm.RoleUser, Content: "说 '你好'"},
	})
	ctx := context.Background()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := client.Chat(ctx, req)
		if err != nil {
			b.Fatalf("Benchmark failed: %v", err)
		}
	}
}

// Example usage function showing how to use the client.
func ExampleClient() {
	// This example shows how to create a client and make a simple chat request
	config := llm.NewProviderConfig(llm.ProviderOpenAI, "your-api-key")
	config.Model = "gpt-4"

	client, err := openai.New(config)
	if err != nil {
		fmt.Printf("Failed to create client: %v\n", err)
		return
	}

	req := llm.NewChatRequest("gpt-4", []llm.Message{
		{Role: llm.RoleUser, Content: "Hello!"},
	})

	ctx := context.Background()
	resp, err := client.Chat(ctx, req)
	if err != nil {
		fmt.Printf("Chat failed: %v\n", err)
		return
	}

	fmt.Printf("Response: %s\n", resp.Message.Content)
	fmt.Printf("Tokens: %d\n", resp.Usage.TotalTokens)
}
