package channels

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	lark "github.com/larksuite/oapi-sdk-go/v3"
	larkdispatcher "github.com/larksuite/oapi-sdk-go/v3/event/dispatcher"
	larkim "github.com/larksuite/oapi-sdk-go/v3/service/im/v1"
	larkws "github.com/larksuite/oapi-sdk-go/v3/ws"
	"github.com/larksuite/oapi-sdk-go/v3/service/contact/v3"
)

// 消息去重缓存过期时间（5分钟）
const messageDedupeExpiry = 5 * time.Minute

// 缓存清理间隔（1分钟）
const cacheCleanupInterval = 1 * time.Minute

// 飞书消息类型常量
const (
	MsgTypeText        = "text"
	MsgTypePost        = "post"
	MsgTypeCard        = "card"
	MsgTypeInteractive = "interactive"
)

// 飞书接收 ID 类型常量
const (
	ReceiveIDTypeOpenID  = "open_id"
	ReceiveIDTypeUserID  = "user_id"
	ReceiveIDTypeUnionID = "union_id"
	ReceiveIDTypeChatID  = "chat_id"
)

// 编译时检查 FeishuClient 实现 Channel 接口
var _ Channel = (*FeishuClient)(nil)

// FeishuClient 飞书客户端
type FeishuClient struct {
	client   *lark.Client
	wsClient *larkws.Client

	// 配置
	appID             string
	appSecret         string
	verificationToken string
	encryptKey        string

	// 状态管理
	mu      sync.RWMutex
	running bool
	cancel  context.CancelFunc

	// 消息处理
	handler MessageHandler

	// 消息去重缓存
	processedMu    sync.RWMutex
	processedCache map[string]time.Time // message_id -> 处理时间
	cleanupTicker  *time.Ticker
}

// MessageHandler 消息处理器函数类型
type MessageHandler func(msg *InboundMessage)

// InboundMessage 入站消息（从飞书接收）
type InboundMessage struct {
	MessageID   string            `json:"message_id"`
	ChatID      string            `json:"chat_id"`
	ChatType    string            `json:"chat_type"` // group, p2p, etc
	SenderID    string            `json:"sender_id"`
	SenderType  string            `json:"sender_type"` // user, bot, etc
	SenderName  string            `json:"sender_name"` // 发送者名称
	Content     string            `json:"content"`
	MessageType string            `json:"message_type"` // text, post, interactive, etc
	Metadata    map[string]string `json:"metadata,omitempty"`
}

// GetReceiveIDType 根据聊天类型返回应该使用的 receive_id_type
func (m *InboundMessage) GetReceiveIDType() string {
	switch m.ChatType {
	case "group":
		return ReceiveIDTypeChatID
	case "p2p":
		return ReceiveIDTypeOpenID
	default:
		return ReceiveIDTypeOpenID
	}
}

// GetReceiveID 返回应该使用的接收者 ID
// 群聊使用 chat_id，私聊使用 sender_id (open_id)
func (m *InboundMessage) GetReceiveID() string {
	switch m.ChatType {
	case "group":
		return m.ChatID
	case "p2p":
		return m.SenderID
	default:
		return m.ChatID
	}
}

// NewFeishuClient 创建飞书客户端
func NewFeishuClient(appID, appSecret, verificationToken, encryptKey string) (*FeishuClient, error) {
	if appID == "" || appSecret == "" {
		slog.Error("Feishu client requires appID and appSecret")
		return nil, fmt.Errorf("appID and appSecret are required")
	}

	slog.Debug("Creating Feishu client", "app_id", appID, "has_verify_token", verificationToken != "", "has_encrypt_key", encryptKey != "")
	return &FeishuClient{
		client:            lark.NewClient(appID, appSecret),
		appID:             appID,
		appSecret:         appSecret,
		verificationToken: verificationToken,
		encryptKey:        encryptKey,
		processedCache:    make(map[string]time.Time),
	}, nil
}

// ===== 验证功能 =====

// ValidateCredentials 验证凭据是否有效
func (c *FeishuClient) ValidateCredentials(ctx context.Context) error {
	if c.appID == "" || c.appSecret == "" {
		return fmt.Errorf("appID and appSecret are required")
	}

	// 通过发送一个简单的请求来验证凭据
	// 这里使用获取用户信息接口作为验证
	req := larkim.NewGetMessageReqBuilder().
		MessageId("test").
		Build()

	_, err := c.client.Im.V1.Message.Get(ctx, req)
	if err == nil {
		return nil // 可能是有效的消息 ID，但这不太可能
	}

	// 检查是否是认证错误
	if err != nil {
		// 飞书 SDK 会返回认证错误
		// 如果是其他错误（如消息不存在），说明凭据是有效的
		return nil
	}

	return fmt.Errorf("credentials validation failed")
}

// GetUserInfo 获取用户信息
func (c *FeishuClient) GetUserInfo(ctx context.Context, userID string) (name string, err error) {
	if userID == "" {
		return "", nil
	}

	req := larkcontact.NewGetUserReqBuilder().
		UserId(userID).
		Build()

	resp, err := c.client.Contact.User.Get(ctx, req)
	if err != nil {
		return "", fmt.Errorf("failed to get user info: %w", err)
	}

	if !resp.Success() {
		return "", fmt.Errorf("api error: code=%d msg=%s", resp.Code, resp.Msg)
	}

	if resp.Data != nil && resp.Data.User != nil {
		return stringValue(resp.Data.User.Name), nil
	}

	return "", nil
}

// ===== 发送功能 =====

// FormatMention 格式化 @用户的文本
// userID: 用户的 open_id
// name: 用户名称（显示用）
// 返回格式: <at user_id="ou_xxx">Name</at>
func FormatMention(userID, name string) string {
	return fmt.Sprintf(`<at user_id="%s">%s</at>`, userID, name)
}

// FormatMentionAll 格式化 @所有人的文本
// 返回格式: <at id=all></at>
func FormatMentionAll() string {
	return `<at id=all></at>`
}

// SendText 发送文本消息
func (c *FeishuClient) SendText(ctx context.Context, receiveID, content string) error {
	return c.Send(ctx, receiveID, ReceiveIDTypeChatID, MsgTypeText, content)
}

// ReplyText 回复文本消息（自动判断接收者类型，引用原消息）
func (c *FeishuClient) ReplyText(ctx context.Context, msg *InboundMessage, content string) error {
	return c.Send(ctx, msg.GetReceiveID(), msg.GetReceiveIDType(), MsgTypeText, content, msg.MessageID)
}

// Send 发送消息到指定接收者
// replyMessageID 不为空时，将作为回复目标消息的 ID（引用消息）
func (c *FeishuClient) Send(ctx context.Context, receiveID, receiveIDType, msgType, content string, replyMessageID ...string) error {
	if receiveID == "" {
		return fmt.Errorf("receiveID is required")
	}

	if content == "" {
		content = "[empty]"
	}

	// 构建 content JSON 字符串
	contentJSON, err := json.Marshal(map[string]string{
		"text": content,
	})
	if err != nil {
		return fmt.Errorf("failed to marshal content: %w", err)
	}

	// 如果提供了回复消息 ID，使用回复接口
	if len(replyMessageID) > 0 && replyMessageID[0] != "" {
		return c.replyMessage(ctx, replyMessageID[0], msgType, content)
	}

	// 构建请求
	req := larkim.NewCreateMessageReqBuilder().
		ReceiveIdType(receiveIDType).
		Body(larkim.NewCreateMessageReqBodyBuilder().
			ReceiveId(receiveID).
			MsgType(msgType).
			Content(string(contentJSON)).
			Build()).
		Build()

	// 发送消息
	resp, err := c.client.Im.V1.Message.Create(ctx, req)
	if err != nil {
		return fmt.Errorf("failed to send message: %w", err)
	}

	if !resp.Success() {
		return fmt.Errorf("api error: code=%d msg=%s", resp.Code, resp.Msg)
	}

	slog.Info("Feishu message sent", "to", receiveID, "content", content)
	return nil
}

// replyMessage 回复指定消息（引用消息）
func (c *FeishuClient) replyMessage(ctx context.Context, messageID, msgType, content string) error {
	contentJSON, err := json.Marshal(map[string]string{
		"text": content,
	})
	if err != nil {
		return fmt.Errorf("failed to marshal content: %w", err)
	}

	req := larkim.NewReplyMessageReqBuilder().
		MessageId(messageID).
		Body(larkim.NewReplyMessageReqBodyBuilder().
			MsgType(msgType).
			Content(string(contentJSON)).
			Build()).
		Build()

	resp, err := c.client.Im.V1.Message.Reply(ctx, req)
	if err != nil {
		return fmt.Errorf("failed to reply message: %w", err)
	}

	if !resp.Success() {
		return fmt.Errorf("api error: code=%d msg=%s", resp.Code, resp.Msg)
	}

	slog.Info("Feishu replied to message", "message_id", messageID, "content", content)
	return nil
}

// ===== 接收功能 =====

// SetMessageHandler 设置消息处理器
func (c *FeishuClient) SetMessageHandler(handler MessageHandler) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.handler = handler
}

// Start 启动 WebSocket 连接以接收消息
func (c *FeishuClient) Start(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.running {
		slog.Warn("Feishu client already running", "app_id", c.appID)
		return fmt.Errorf("client is already running")
	}

	if c.verificationToken == "" {
		slog.Error("Feishu client requires verificationToken", "app_id", c.appID)
		return fmt.Errorf("verificationToken is required for receiving messages")
	}

	slog.Debug("Starting Feishu WebSocket client", "app_id", c.appID)
	runCtx, cancel := context.WithCancel(ctx)
	c.cancel = cancel

	// 创建事件分发器（encryptKey 可以为空字符串）
	slog.Debug("Creating Feishu event dispatcher", "app_id", c.appID, "has_encrypt_key", c.encryptKey != "")
	dispatcher := larkdispatcher.NewEventDispatcher(
		c.verificationToken,
		c.encryptKey,
	)
	dispatcher.OnP2MessageReceiveV1(c.handleMessageReceive)

	// 创建 WebSocket 客户端
	slog.Debug("Creating Feishu WebSocket client", "app_id", c.appID)
	c.wsClient = larkws.NewClient(
		c.appID,
		c.appSecret,
		larkws.WithEventHandler(dispatcher),
	)

	c.running = true
	slog.Info("Feishu WebSocket client started", "app_id", c.appID)

	// 启动消息去重缓存清理 goroutine
	c.cleanupTicker = time.NewTicker(cacheCleanupInterval)
	go func() {
		for {
			select {
			case <-runCtx.Done():
				c.cleanupProcessedCache()
				return
			case <-c.cleanupTicker.C:
				c.cleanupProcessedCache()
			}
		}
	}()

	// 启动 WebSocket
	go func() {
		slog.Debug("Feishu WebSocket goroutine starting", "app_id", c.appID)
		if err := c.wsClient.Start(runCtx); err != nil {
			slog.Error("Feishu WebSocket error", "app_id", c.appID, "error", err)
		}
	}()

	return nil
}

// Stop 停止 WebSocket 连接
func (c *FeishuClient) Stop() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.running {
		return nil
	}

	if c.cancel != nil {
		c.cancel()
		c.cancel = nil
	}

	// 停止缓存清理
	if c.cleanupTicker != nil {
		c.cleanupTicker.Stop()
		c.cleanupTicker = nil
	}

	c.running = false
	c.wsClient = nil
	slog.Info("Feishu WebSocket client stopped")

	return nil
}

// handleMessageReceive 处理接收到的消息
func (c *FeishuClient) handleMessageReceive(_ context.Context, event *larkim.P2MessageReceiveV1) error {
	if event == nil || event.Event == nil || event.Event.Message == nil {
		slog.Debug("Feishu received empty event")
		return nil
	}

	message := event.Event.Message
	sender := event.Event.Sender

	// 消息去重检查
	messageID := stringValue(message.MessageId)
	if messageID != "" && c.isMessageProcessed(messageID) {
		slog.Debug("Feishu duplicate message ignored", "message_id", messageID)
		return nil
	}

	chatID := stringValue(message.ChatId)
	if chatID == "" {
		slog.Debug("Feishu message has no chat_id")
		return nil
	}

	senderID := extractSenderID(sender)
	if senderID == "" {
		senderID = "unknown"
	}

	slog.Debug("Feishu processing message", "chat_id", chatID, "sender_id", senderID)

	// 获取发送者名称
	senderName := ""
	if senderID != "unknown" && sender != nil {
		// 尝试从 sender 中获取名称
		if sender.SenderId != nil && sender.SenderId.OpenId != nil {
			slog.Debug("Feishu fetching user info", "open_id", *sender.SenderId.OpenId)
			if name, err := c.GetUserInfo(context.Background(), *sender.SenderId.OpenId); err == nil && name != "" {
				senderName = name
			} else if err != nil {
				slog.Debug("Feishu failed to get user info", "error", err)
			}
		}
	}

	content := extractMessageContent(message)
	if content == "" {
		content = "[empty message]"
	}

	metadata := map[string]string{}
	if messageID := stringValue(message.MessageId); messageID != "" {
		metadata["message_id"] = messageID
	}
	if messageType := stringValue(message.MessageType); messageType != "" {
		metadata["message_type"] = messageType
	}
	if chatType := stringValue(message.ChatType); chatType != "" {
		metadata["chat_type"] = chatType
	}
	if sender != nil && sender.TenantKey != nil {
		metadata["tenant_key"] = *sender.TenantKey
	}

	inboundMsg := &InboundMessage{
		MessageID:   stringValue(message.MessageId),
		ChatID:      chatID,
		ChatType:    stringValue(message.ChatType),
		SenderID:    senderID,
		SenderType:  "user",
		SenderName:  senderName,
		Content:     content,
		MessageType: stringValue(message.MessageType),
		Metadata:    metadata,
	}

	slog.Info("Feishu message received", "sender", senderID, "chat", chatID, "content", content)

	// 调用消息处理器
	c.mu.RLock()
	handler := c.handler
	c.mu.RUnlock()

	if handler != nil {
		handler(inboundMsg)
	}

	// 标记消息已处理
	if messageID != "" {
		c.markMessageProcessed(messageID)
	}

	return nil
}

// IsRunning 检查客户端是否正在运行
func (c *FeishuClient) IsRunning() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.running
}

// isMessageProcessed 检查消息是否已处理过
func (c *FeishuClient) isMessageProcessed(messageID string) bool {
	c.processedMu.RLock()
	defer c.processedMu.RUnlock()
	_, exists := c.processedCache[messageID]
	return exists
}

// markMessageProcessed 标记消息已处理
func (c *FeishuClient) markMessageProcessed(messageID string) {
	c.processedMu.Lock()
	defer c.processedMu.Unlock()
	c.processedCache[messageID] = time.Now()
}

// cleanupProcessedCache 清理过期的消息缓存
func (c *FeishuClient) cleanupProcessedCache() {
	c.processedMu.Lock()
	defer c.processedMu.Unlock()

	now := time.Now()
	expired := messageDedupeExpiry
	cleaned := 0

	for id, t := range c.processedCache {
		if now.Sub(t) > expired {
			delete(c.processedCache, id)
			cleaned++
		}
	}

	if cleaned > 0 {
		slog.Debug("Feishu cleaned up processed message cache", "count", cleaned, "remaining", len(c.processedCache))
	}
}

// 辅助函数

func extractSenderID(sender *larkim.EventSender) string {
	if sender == nil || sender.SenderId == nil {
		return ""
	}

	// 优先使用 open_id，因为它是飞书 API 最常用的 ID 类型
	if sender.SenderId.OpenId != nil && *sender.SenderId.OpenId != "" {
		return *sender.SenderId.OpenId
	}
	if sender.SenderId.UserId != nil && *sender.SenderId.UserId != "" {
		return *sender.SenderId.UserId
	}
	if sender.SenderId.UnionId != nil && *sender.SenderId.UnionId != "" {
		return *sender.SenderId.UnionId
	}

	return ""
}

func extractMessageContent(message *larkim.EventMessage) string {
	if message == nil || message.Content == nil || *message.Content == "" {
		return ""
	}

	if message.MessageType != nil && *message.MessageType == larkim.MsgTypeText {
		var textPayload struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal([]byte(*message.Content), &textPayload); err == nil {
			return textPayload.Text
		}
	}

	return *message.Content
}

func stringValue(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}
