package main

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// SendFunc 发送函数签名，由调用方注入具体的发送实现。
// 这使 StreamBuffer 不依赖任何具体的 IM 客户端。
type SendFunc func(ctx context.Context, content string) error

// StreamBuffer 管理流式输出，带缓冲和定时刷新。
// 通过 SendFunc 解耦底层发送实现，可以直接调用 FeishuClient、
// 也可以通过 MessageBus 发送。
type StreamBuffer struct {
	mu            sync.Mutex
	buffer        string
	sendFn        SendFunc
	ctx           context.Context
	flushInterval time.Duration
	lastWriteTime time.Time
	done          chan struct{}
	sentExecuting bool
	hasUnflushed  bool
}

// NewStreamBuffer 创建新的流缓冲区
func NewStreamBuffer(ctx context.Context, sendFn SendFunc) *StreamBuffer {
	sb := &StreamBuffer{
		sendFn:        sendFn,
		ctx:           ctx,
		flushInterval: 5 * time.Second,
		done:          make(chan struct{}),
	}
	go sb.flushLoop()
	return sb
}

// Write 写入内容到缓冲区
func (sb *StreamBuffer) Write(data string) {
	sb.mu.Lock()
	defer sb.mu.Unlock()

	sb.buffer += data
	sb.lastWriteTime = time.Now()
	sb.hasUnflushed = true
}

// flushLoop 定时刷新循环
func (sb *StreamBuffer) flushLoop() {
	ticker := time.NewTicker(sb.flushInterval)
	defer ticker.Stop()

	for {
		select {
		case <-sb.done:
			return
		case <-ticker.C:
			sb.tickFlush()
		}
	}
}

// tickFlush 定时器触发的刷新
func (sb *StreamBuffer) tickFlush() {
	sb.mu.Lock()

	select {
	case <-sb.done:
		sb.mu.Unlock()
		return
	default:
	}

	if sb.hasUnflushed {
		content := sb.buffer
		sb.buffer = ""
		sb.hasUnflushed = false
		sb.sentExecuting = false
		sb.mu.Unlock()

		if err := sb.sendFn(sb.ctx, content); err != nil {
			slog.Error("Failed to send buffered message", "error", err)
		} else {
			slog.Info("Sent buffered message", "content", truncateString(content, 50))
		}
		return
	}

	if !sb.sentExecuting {
		sb.sentExecuting = true
		sb.mu.Unlock()

		if err := sb.sendFn(sb.ctx, "执行中..."); err != nil {
			slog.Error("Failed to send 'executing' message", "error", err)
		} else {
			slog.Info("Sent executing message")
		}
		return
	}

	sb.mu.Unlock()
}

// Close 关闭缓冲区，刷新剩余内容
func (sb *StreamBuffer) Close() {
	close(sb.done)

	sb.mu.Lock()
	content := sb.buffer
	sb.buffer = ""
	sb.mu.Unlock()

	if content != "" {
		if err := sb.sendFn(sb.ctx, content); err != nil {
			slog.Error("Failed to send final buffered message", "error", err)
		} else {
			slog.Info("Sent final buffered message", "content", truncateString(content, 50))
		}
	}
}
