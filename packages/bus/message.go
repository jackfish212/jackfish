package bus

// InboundMessage 入站消息（外部 IM → 系统内部）
type InboundMessage struct {
	Channel    string            // 来源渠道名，如 "feishu"
	ChatID     string            // 聊天 ID
	ChatType   string            // "group" / "p2p"
	SenderID   string            // 发送者 ID
	SenderName string            // 发送者名称
	Content    string            // 消息文本
	MessageID  string            // 原始消息 ID（用于回复引用）
	ChannelKey string            // 路由键，如 "feishu:oc_xxx"
	Metadata   map[string]string // 扩展元数据
}

// OutboundMessage 出站消息（系统内部 → 外部 IM）
type OutboundMessage struct {
	Channel        string // 渠道类型，如 "feishu"
	ChatID         string // 聊天 ID，如 "oc_xxx"
	Content        string // 消息内容
	ReplyMessageID string // 回复的消息 ID（可选，空则为新消息）

	// ChannelKey 是 Channel:ChatID 的组合，用于向后兼容和日志
	// 读取时优先使用 Channel 和 ChatID
	ChannelKey string
}
