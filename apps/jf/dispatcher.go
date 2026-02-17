package main

import (
	"context"
	"log/slog"
	"strings"

	"github.com/jackfish212/jackfish/bus"
	"github.com/jackfish212/jackfish/channels"
)

// runOutboundDispatcher 从 MessageBus 消费出站消息并通过对应的 IM 客户端发送。
// clientMap 的 key 是平台名（如 "feishu"），value 是该平台的客户端。
func runOutboundDispatcher(ctx context.Context, msgBus *bus.MessageBus, clientMap map[string]*channels.FeishuClient) {
	slog.Info("outbound dispatcher started")
	for {
		msg, ok := msgBus.SubscribeOutbound(ctx)
		if !ok {
			slog.Info("outbound dispatcher stopped")
			return
		}

		platform, chatID := parseChannelKey(msg.ChannelKey)
		if platform == "" || chatID == "" {
			slog.Warn("outbound dispatcher: invalid channel_key", "channel_key", msg.ChannelKey)
			continue
		}

		client, exists := clientMap[platform]
		if !exists {
			slog.Warn("outbound dispatcher: unknown platform", "platform", platform, "channel_key", msg.ChannelKey)
			continue
		}

		// 如果有 ReplyMessageID，使用回复方式；否则直接发送
		var err error
		if msg.ReplyMessageID != "" {
			err = client.Send(ctx, chatID, channels.ReceiveIDTypeChatID, channels.MsgTypeText, msg.Content, msg.ReplyMessageID)
		} else {
			err = client.SendText(ctx, chatID, msg.Content)
		}

		if err != nil {
			slog.Error("outbound dispatcher: failed to send", "channel_key", msg.ChannelKey, "error", err)
		} else {
			slog.Debug("outbound dispatcher: sent", "channel_key", msg.ChannelKey, "content_len", len(msg.Content))
		}
	}
}

// parseChannelKey 拆分 "platform:chatID" 格式的路由键。
func parseChannelKey(key string) (platform, chatID string) {
	idx := strings.IndexByte(key, ':')
	if idx <= 0 || idx >= len(key)-1 {
		return "", ""
	}
	return key[:idx], key[idx+1:]
}
