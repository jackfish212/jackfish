package bus

import (
	"context"
	"log/slog"
)

// MessageBus 消息总线，解耦消息的生产者和消费者。
// 使用两个 buffered channel 分别传递入站（外部→内部）和出站（内部→外部）消息。
type MessageBus struct {
	inbound  chan InboundMessage
	outbound chan OutboundMessage
}

// New 创建 MessageBus，缓冲区大小 64。
func New() *MessageBus {
	return &MessageBus{
		inbound:  make(chan InboundMessage, 64),
		outbound: make(chan OutboundMessage, 64),
	}
}

// PublishInbound 发布入站消息。缓冲区满时丢弃并记录警告。
func (b *MessageBus) PublishInbound(msg InboundMessage) {
	select {
	case b.inbound <- msg:
		slog.Debug("bus: inbound published", "channel_key", msg.ChannelKey)
	default:
		slog.Warn("bus: inbound channel full, dropping message", "channel_key", msg.ChannelKey)
	}
}

// ConsumeInbound 阻塞等待下一条入站消息。ctx 取消时返回 false。
func (b *MessageBus) ConsumeInbound(ctx context.Context) (InboundMessage, bool) {
	select {
	case msg := <-b.inbound:
		return msg, true
	case <-ctx.Done():
		return InboundMessage{}, false
	}
}

// PublishOutbound 发布出站消息。缓冲区满时丢弃并记录警告。
func (b *MessageBus) PublishOutbound(msg OutboundMessage) {
	select {
	case b.outbound <- msg:
		slog.Debug("bus: outbound published", "channel", msg.Channel, "chat_id", msg.ChatID)
	default:
		slog.Warn("bus: outbound channel full, dropping message", "channel", msg.Channel, "chat_id", msg.ChatID)
	}
}

// SubscribeOutbound 阻塞等待下一条出站消息。ctx 取消时返回 false。
func (b *MessageBus) SubscribeOutbound(ctx context.Context) (OutboundMessage, bool) {
	select {
	case msg := <-b.outbound:
		return msg, true
	case <-ctx.Done():
		return OutboundMessage{}, false
	}
}

// Close 关闭总线的两个 channel。
func (b *MessageBus) Close() {
	close(b.inbound)
	close(b.outbound)
}
