package anthropic

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/jackfish212/jackfish/llm"
)

// Provider name.
const (
	ProviderName = "anthropic"
)

// API version header.
const (
	APIVersion = "2023-06-01"
)

// Compile-time interface check.
var _ llm.Client = (*Client)(nil)
var _ llm.StreamingClient = (*Client)(nil)

// Client implements llm.Client for Anthropic Claude.
type Client struct {
	apiKey     string
	baseURL    string
	httpClient *http.Client
	version    string
}

// New creates a new Anthropic client from provider config.
// 用户故事：用户希望创建 Anthropic 客户端来调用 Claude 模型。
func New(config *llm.ProviderConfig) (*Client, error) {
	if config.APIKey == "" {
		return nil, llm.ErrInvalidConfig
	}
	version := APIVersion
	if config.Extra != nil {
		if v, ok := config.Extra["api_version"].(string); ok {
			version = v
		}
	}
	return &Client{
		apiKey:     config.APIKey,
		baseURL:    llm.GetBaseURL(config),
		httpClient: llm.GetHTTPClient(config),
		version:    version,
	}, nil
}

// Chat implements llm.Client.
func (c *Client) Chat(ctx context.Context, req *llm.ChatRequest) (*llm.ChatResponse, error) {
	// Convert to Anthropic format
	anthropicReq := c.toAnthropicRequest(req)

	// Marshal request
	body, err := json.Marshal(anthropicReq)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	// Make HTTP request
	httpReq, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/messages", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	c.setHeaders(httpReq)

	httpResp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("do request: %w", err)
	}
	defer httpResp.Body.Close()

	// Read response
	respBody, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	// Check status code
	if httpResp.StatusCode != http.StatusOK {
		return nil, c.handleError(httpResp.StatusCode, respBody)
	}

	// Parse Anthropic response
	var anthropicResp messageResponse
	if err := json.Unmarshal(respBody, &anthropicResp); err != nil {
		return nil, fmt.Errorf("unmarshal response: %w", err)
	}

	return c.fromAnthropicResponse(&anthropicResp), nil
}

// ChatStream implements llm.StreamingClient.
func (c *Client) ChatStream(ctx context.Context, req *llm.ChatRequest) (<-chan llm.ChatStreamChunk, error) {
	// Convert to Anthropic format with stream: true
	anthropicReq := c.toAnthropicRequest(req)

	body, err := json.Marshal(anthropicReq)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/messages", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	c.setHeaders(httpReq)

	httpResp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("do request: %w", err)
	}

	if httpResp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(httpResp.Body)
		httpResp.Body.Close()
		return nil, c.handleError(httpResp.StatusCode, respBody)
	}

	chunkCh := make(chan llm.ChatStreamChunk, 16)

	go func() {
		defer httpResp.Body.Close()
		defer close(chunkCh)
		c.streamResponse(httpResp.Body, chunkCh)
	}()

	return chunkCh, nil
}

// setHeaders sets common headers for Anthropic requests.
func (c *Client) setHeaders(req *http.Request) {
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", c.apiKey)
	req.Header.Set("anthropic-version", c.version)
	req.Header.Set("Accept", "application/json")
}

// toAnthropicRequest converts unified request to Anthropic format.
// Anthropic separates system message from user/assistant messages.
func (c *Client) toAnthropicRequest(req *llm.ChatRequest) *messageRequest {
	// Separate system message from other messages
	var systemMsg string
	messages := make([]anthropicMessage, 0, len(req.Messages))

	for _, msg := range req.Messages {
		if msg.Role == llm.RoleSystem {
			systemMsg = msg.Content
		} else if msg.Role != llm.RoleTool {
			// Anthropic uses a different format for tool results, skip for now
			messages = append(messages, anthropicMessage{
				Role:    msg.Role,
				Content: msg.Content,
			})
		}
	}

	anthropicReq := &messageRequest{
		Model:       req.Model,
		Messages:    messages,
		System:      systemMsg,
		MaxTokens:   req.MaxTokens,
		Temperature: req.GetTemperature(),
		TopP:        req.GetTopP(),
		Stream:      false,
	}

	if len(req.Tools) > 0 {
		anthropicReq.Tools = c.convertTools(req.Tools)
	}

	return anthropicReq
}

// convertTools converts unified tools to Anthropic format.
func (c *Client) convertTools(tools []llm.Tool) []anthropicTool {
	result := make([]anthropicTool, len(tools))
	for i, tool := range tools {
		result[i] = anthropicTool{
			Name:        tool.Name,
			Description: tool.Description,
			InputSchema: tool.InputSchema,
		}
	}
	return result
}

// fromAnthropicResponse converts Anthropic response to unified format.
func (c *Client) fromAnthropicResponse(resp *messageResponse) *llm.ChatResponse {
	msg := llm.Message{
		Role:    llm.RoleAssistant,
		Content: resp.Content[0].Text,
	}

	if len(resp.StopReason) > 0 {
		msg.Extra = map[string]any{
			"stop_reason": resp.StopReason,
		}
	}

	return &llm.ChatResponse{
		ID:      resp.ID,
		Model:   resp.Model,
		Message: msg,
		Usage: llm.Usage{
			PromptTokens:     resp.Usage.InputTokens,
			CompletionTokens: resp.Usage.OutputTokens,
			TotalTokens:      resp.Usage.InputTokens + resp.Usage.OutputTokens,
		},
		Extra: map[string]any{
			"stop_reason": resp.StopReason,
			"type":        resp.Type,
		},
	}
}

// streamResponse processes streaming response from Anthropic.
func (c *Client) streamResponse(body io.Reader, chunkCh chan<- llm.ChatStreamChunk) {
	scanner := bufio.NewScanner(body)
	var respID string

	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		data := strings.TrimPrefix(line, "data: ")

		// Anthropic sends event type before data
		if strings.HasPrefix(data, "event_type") {
			// Parse event stream format
			continue
		}

		var chunk streamEvent
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue
		}

		if chunk.Type == "message_start" {
			respID = chunk.Message.ID
		} else if chunk.Type == "content_block_delta" {
			unifiedChunk := llm.ChatStreamChunk{
				ID: respID,
				Message: llm.PartialMessage{
					Role:    llm.RoleAssistant,
					Content: chunk.Delta.Text,
					Delta:   true,
				},
			}
			chunkCh <- unifiedChunk
		} else if chunk.Type == "message_stop" {
			// Stream ended
			return
		} else if chunk.Type == "message_delta" {
			// Final chunk with usage
			unifiedChunk := llm.ChatStreamChunk{
				ID:    respID,
				Done:  true,
				Usage: &llm.Usage{
					PromptTokens:     chunk.Usage.InputTokens,
					CompletionTokens: chunk.Usage.OutputTokens,
					TotalTokens:      chunk.Usage.InputTokens + chunk.Usage.OutputTokens,
				},
			}
			chunkCh <- unifiedChunk
		}
	}
}

// handleError converts HTTP error to llm error.
func (c *Client) handleError(statusCode int, body []byte) error {
	// Log detailed error information for debugging
	slog.Debug("Anthropic error", "status", statusCode, "body", string(body))

	var errResp errorResponse
	if json.Unmarshal(body, &errResp) == nil && errResp.Error.Message != "" {
		switch statusCode {
		case http.StatusUnauthorized:
			return llm.ErrAuthentication
		case http.StatusTooManyRequests:
			return llm.ErrRateLimited
		case http.StatusBadRequest:
			if strings.Contains(errResp.Error.Message, "context") || strings.Contains(errResp.Error.Message, "tokens") {
				return llm.ErrContextTooLong
			}
			return fmt.Errorf("anthropic: %s", errResp.Error.Message)
		default:
			return fmt.Errorf("anthropic: %s", errResp.Error.Message)
		}
	}
	return fmt.Errorf("anthropic: HTTP %d: %s", statusCode, string(body))
}

// Validate implements llm.Provider.Validate.
func Validate(config *llm.ProviderConfig) error {
	if config.APIKey == "" {
		return llm.ErrInvalidConfig
	}
	return nil
}

// Name implements llm.Provider.Name.
func Name() string {
	return ProviderName
}

// Provider is the Anthropic provider implementation.
type Provider struct{}

// Name returns the provider name.
func (p *Provider) Name() string {
	return ProviderName
}

// Client creates a new Anthropic client.
func (p *Provider) Client(config *llm.ProviderConfig) (llm.Client, error) {
	return New(config)
}

// Validate validates the config.
func (p *Provider) Validate(config *llm.ProviderConfig) error {
	return Validate(config)
}

func init() {
	llm.MustRegister(&Provider{})
}
