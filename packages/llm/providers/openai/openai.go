package openai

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
	ProviderName = "openai"
)

// Compile-time interface check.
var _ llm.Client = (*Client)(nil)
var _ llm.StreamingClient = (*Client)(nil)

// Client implements llm.Client for OpenAI.
type Client struct {
	apiKey     string
	baseURL    string
	httpClient *http.Client
}

// New creates a new OpenAI client from provider config.
// 用户故事：用户希望创建 OpenAI 客户端来调用 GPT 模型。
func New(config *llm.ProviderConfig) (*Client, error) {
	if config.APIKey == "" {
		return nil, llm.ErrInvalidConfig
	}
	return &Client{
		apiKey:     config.APIKey,
		baseURL:    llm.GetBaseURL(config),
		httpClient: llm.GetHTTPClient(config),
	}, nil
}

// Chat implements llm.Client.
func (c *Client) Chat(ctx context.Context, req *llm.ChatRequest) (*llm.ChatResponse, error) {
	// Convert to OpenAI format
	openaiReq := c.toOpenAIRequest(req)

	// Marshal request
	body, err := json.Marshal(openaiReq)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	// Make HTTP request
	httpReq, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/chat/completions", bytes.NewReader(body))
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

	// Parse OpenAI response
	var openaiResp chatCompletionResponse
	if err := json.Unmarshal(respBody, &openaiResp); err != nil {
		return nil, fmt.Errorf("unmarshal response: %w", err)
	}

	return c.fromOpenAIResponse(&openaiResp), nil
}

// ChatStream implements llm.StreamingClient.
func (c *Client) ChatStream(ctx context.Context, req *llm.ChatRequest) (<-chan llm.ChatStreamChunk, error) {
	// Convert to OpenAI format with stream: true
	openaiReq := c.toOpenAIRequest(req)
	openaiReq.Stream = true

	body, err := json.Marshal(openaiReq)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/chat/completions", bytes.NewReader(body))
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

// setHeaders sets common headers for OpenAI requests.
func (c *Client) setHeaders(req *http.Request) {
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Accept", "application/json")
}

// toOpenAIRequest converts unified request to OpenAI format.
func (c *Client) toOpenAIRequest(req *llm.ChatRequest) *chatCompletionRequest {
	openaiReq := &chatCompletionRequest{
		Model:       req.Model,
		Messages:    make([]openAIMessage, len(req.Messages)),
		MaxTokens:   req.MaxTokens,
		Temperature: req.GetTemperature(),
		TopP:        req.GetTopP(),
	}

	for i, msg := range req.Messages {
		openaiReq.Messages[i] = openAIMessage{
			Role:    msg.Role,
			Content: msg.Content,
		}
		if msg.Name != "" {
			openaiReq.Messages[i].Name = &msg.Name
		}
		if msg.ToolID != "" {
			openaiReq.Messages[i].ToolCallID = &msg.ToolID
		}
		if len(msg.ToolCalls) > 0 {
			openaiReq.Messages[i].ToolCalls = c.convertToolCalls(msg.ToolCalls)
		}
	}

	if len(req.Tools) > 0 {
		openaiReq.Tools = c.convertTools(req.Tools)
	}

	return openaiReq
}

// convertToolCalls converts unified tool calls to OpenAI format.
func (c *Client) convertToolCalls(toolCalls []llm.ToolCall) []openAIToolCall {
	calls := make([]openAIToolCall, len(toolCalls))
	for i, tc := range toolCalls {
		calls[i] = openAIToolCall{
			ID:   tc.ID,
			Type: "function",
			Function: openAIFunction{
			Name:      tc.Name,
			Arguments: tc.Args,
			},
		}
	}
	return calls
}

// convertTools converts unified tools to OpenAI format.
func (c *Client) convertTools(tools []llm.Tool) []openAITool {
	result := make([]openAITool, len(tools))
	for i, tool := range tools {
		result[i] = openAITool{
			Type:     "function",
			Function: openAIFunction{Name: tool.Name, Parameters: tool.InputSchema},
		}
	}
	return result
}

// fromOpenAIResponse converts OpenAI response to unified format.
func (c *Client) fromOpenAIResponse(resp *chatCompletionResponse) *llm.ChatResponse {
	if len(resp.Choices) == 0 {
		return &llm.ChatResponse{
			ID:    resp.ID,
			Model: resp.Model,
			Message: llm.Message{
				Role:    llm.RoleAssistant,
				Content: "",
			},
			Usage: llm.Usage{
				PromptTokens:     resp.Usage.PromptTokens,
				CompletionTokens: resp.Usage.CompletionTokens,
				TotalTokens:      resp.Usage.TotalTokens,
			},
		}
	}

	choice := resp.Choices[0]
	msg := llm.Message{
		Role:    choice.Message.Role,
		Content: choice.Message.Content,
	}

	if len(choice.Message.ToolCalls) > 0 {
		msg.ToolCalls = c.convertToolCallsFromResponse(choice.Message.ToolCalls)
	}

	return &llm.ChatResponse{
		ID:      resp.ID,
		Model:   resp.Model,
		Message: msg,
		Usage: llm.Usage{
			PromptTokens:     resp.Usage.PromptTokens,
			CompletionTokens: resp.Usage.CompletionTokens,
			TotalTokens:      resp.Usage.TotalTokens,
		},
		Extra: map[string]any{
			"finish_reason":  choice.FinishReason,
			"system_fingerprint": resp.SystemFingerprint,
		},
	}
}

// convertToolCallsFromResponse converts OpenAI tool calls to unified format.
func (c *Client) convertToolCallsFromResponse(calls []openAIToolCall) []llm.ToolCall {
	result := make([]llm.ToolCall, len(calls))
	for i, call := range calls {
		result[i] = llm.ToolCall{
			ID:   call.ID,
			Name: call.Function.Name,
			Args: call.Function.Arguments,
		}
	}
	return result
}

// streamResponse processes streaming response from OpenAI.
func (c *Client) streamResponse(body io.Reader, chunkCh chan<- llm.ChatStreamChunk) {
	scanner := bufio.NewScanner(body)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		data := strings.TrimPrefix(line, "data: ")
		if data == "[DONE]" {
			return
		}

		var chunk streamChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue
		}

		if len(chunk.Choices) > 0 {
			choice := chunk.Choices[0]
			unifiedChunk := llm.ChatStreamChunk{
				ID: chunk.ID,
				Message: llm.PartialMessage{
					Role:    llm.RoleAssistant,
					Content: choice.Delta.Content,
					Delta:   true,
				},
			}
			if choice.FinishReason != "" {
				unifiedChunk.Done = true
				unifiedChunk.Usage = &llm.Usage{
					PromptTokens:     chunk.Usage.PromptTokens,
					CompletionTokens: chunk.Usage.CompletionTokens,
					TotalTokens:      chunk.Usage.TotalTokens,
				}
			}
			chunkCh <- unifiedChunk
		}
	}
}

// handleError converts HTTP error to llm error.
func (c *Client) handleError(statusCode int, body []byte) error {
	// Log detailed error information for debugging
	slog.Debug("OpenAI error", "status", statusCode, "body", string(body))

	var errResp errorResponse
	if json.Unmarshal(body, &errResp) == nil && errResp.Error.Message != "" {
		switch statusCode {
		case http.StatusUnauthorized:
			return llm.ErrAuthentication
		case http.StatusTooManyRequests:
			return llm.ErrRateLimited
		case http.StatusUnprocessableEntity:
			if strings.Contains(errResp.Error.Message, "context") {
				return llm.ErrContextTooLong
			}
			return fmt.Errorf("openai: %s", errResp.Error.Message)
		default:
			return fmt.Errorf("openai: %s", errResp.Error.Message)
		}
	}
	return fmt.Errorf("openai: HTTP %d: %s", statusCode, string(body))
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

// Provider is the OpenAI provider implementation.
type Provider struct{}

// Name returns the provider name.
func (p *Provider) Name() string {
	return ProviderName
}

// Client creates a new OpenAI client.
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
