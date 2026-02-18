package channels

import (
	"context"
)

// Channel 定义 IM 通道的通用接口
// 不同的 IM 平台（飞书、终端等）实现此接口以提供统一的消息收发能力
type Channel interface {
	// SendText 发送文本消息到指定接收者
	// receiveID: 接收者标识（如 chat_id, open_id 等）
	// content: 消息内容
	SendText(ctx context.Context, receiveID, content string) error

	// SetMessageHandler 设置入站消息处理器
	// 当通道收到消息时，会调用此处理器
	SetMessageHandler(handler MessageHandler)

	// Start 启动通道
	// 开始接收消息，直到 ctx 被取消或 Stop 被调用
	Start(ctx context.Context) error

	// Stop 停止通道
	// 释放资源，停止接收消息
	Stop() error
}
