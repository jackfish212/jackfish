package channels

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"
)

// 编译时检查 TerminalClient 实现 Channel 接口
var _ Channel = (*TerminalClient)(nil)

// TerminalClient 终端通道客户端
// 提供命令行界面的消息收发能力，用于本地测试和调试
type TerminalClient struct {
	// 配置
	prompt string // 输入提示符

	// 状态管理
	mu      sync.RWMutex
	running bool
	cancel  context.CancelFunc

	// 消息处理
	handler MessageHandler

	// I/O
	input  io.Reader
	output io.Writer

	// 消息计数器（用于生成唯一消息 ID）
	messageCounter int64
}

// TerminalOption 终端客户端配置选项
type TerminalOption func(*TerminalClient)

// WithPrompt 设置输入提示符
func WithPrompt(prompt string) TerminalOption {
	return func(c *TerminalClient) {
		c.prompt = prompt
	}
}

// WithIO 设置自定义输入输出（用于测试）
func WithIO(input io.Reader, output io.Writer) TerminalOption {
	return func(c *TerminalClient) {
		c.input = input
		c.output = output
	}
}

// NewTerminalClient 创建终端客户端
func NewTerminalClient(opts ...TerminalOption) *TerminalClient {
	c := &TerminalClient{
		prompt: "> ",
		input:  os.Stdin,
		output: os.Stdout,
	}

	for _, opt := range opts {
		opt(c)
	}

	return c
}

// SendText 发送文本消息（实现 Channel 接口）
// 在终端模式下，将内容输出到 stdout
func (c *TerminalClient) SendText(_ context.Context, _, content string) error {
	c.mu.RLock()
	output := c.output
	c.mu.RUnlock()

	if output == nil {
		return fmt.Errorf("terminal client not initialized")
	}

	// 输出消息，添加换行符
	fmt.Fprintln(output, content)
	return nil
}

// SetMessageHandler 设置消息处理器（实现 Channel 接口）
func (c *TerminalClient) SetMessageHandler(handler MessageHandler) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.handler = handler
}

// Start 启动终端客户端（实现 Channel 接口）
// 开始从 stdin 读取用户输入
func (c *TerminalClient) Start(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.running {
		slog.Warn("Terminal client already running")
		return fmt.Errorf("client is already running")
	}

	runCtx, cancel := context.WithCancel(ctx)
	c.cancel = cancel
	c.running = true

	slog.Info("Terminal client started")

	// 启动输入读取循环
	go c.readLoop(runCtx)

	return nil
}

// Stop 停止终端客户端（实现 Channel 接口）
func (c *TerminalClient) Stop() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.running {
		return nil
	}

	if c.cancel != nil {
		c.cancel()
		c.cancel = nil
	}

	c.running = false
	slog.Info("Terminal client stopped")

	return nil
}

// IsRunning 检查客户端是否正在运行
func (c *TerminalClient) IsRunning() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.running
}

// readLoop 读取用户输入的循环
func (c *TerminalClient) readLoop(ctx context.Context) {
	c.mu.RLock()
	input := c.input
	output := c.output
	prompt := c.prompt
	c.mu.RUnlock()

	reader := bufio.NewReader(input)

	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		// 显示提示符
		if prompt != "" && output != nil {
			fmt.Fprint(output, prompt)
		}

		// 读取一行输入
		line, err := reader.ReadString('\n')
		if err != nil {
			if err == io.EOF {
				slog.Debug("Terminal client received EOF")
				c.Stop()
				return
			}
			slog.Error("Terminal client read error", "error", err)
			continue
		}

		// 去除换行符
		line = strings.TrimSuffix(line, "\n")
		line = strings.TrimSuffix(line, "\r") // Windows 兼容

		// 跳过空行
		if strings.TrimSpace(line) == "" {
			continue
		}

		// 检查退出命令
		if line == "exit" || line == "quit" {
			slog.Info("Terminal client received exit command")
			c.Stop()
			return
		}

		// 构造入站消息
		msg := c.createInboundMessage(line)

		slog.Debug("Terminal message received", "content", line)

		// 调用消息处理器
		c.mu.RLock()
		handler := c.handler
		c.mu.RUnlock()

		if handler != nil {
			handler(msg)
		}
	}
}

// createInboundMessage 创建入站消息
func (c *TerminalClient) createInboundMessage(content string) *InboundMessage {
	c.mu.Lock()
	c.messageCounter++
	msgID := fmt.Sprintf("terminal:%d:%d", time.Now().UnixNano(), c.messageCounter)
	c.mu.Unlock()

	return &InboundMessage{
		MessageID:   msgID,
		ChatID:      "local",
		ChatType:    "p2p",
		SenderID:    "user",
		SenderType:  "user",
		SenderName:  "User",
		Content:     content,
		MessageType: MsgTypeText,
		Metadata: map[string]string{
			"channel": "terminal",
		},
	}
}
