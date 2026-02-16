package main

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/jackfish212/jackfish/channels"
)

// StreamBuffer 管理流式输出，带缓冲和定时刷新
type StreamBuffer struct {
	mu              sync.Mutex
	buffer          string
	client          *channels.FeishuClient
	msg             *channels.InboundMessage
	ctx             context.Context
	flushInterval   time.Duration
	lastWriteTime   time.Time
	done            chan struct{}
	sentExecuting   bool
	hasUnflushed    bool
}

// NewStreamBuffer 创建新的流缓冲区
func NewStreamBuffer(ctx context.Context, client *channels.FeishuClient, msg *channels.InboundMessage) *StreamBuffer {
	sb := &StreamBuffer{
		client:        client,
		msg:           msg,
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

		if err := sb.client.ReplyText(sb.ctx, sb.msg, content); err != nil {
			log.Printf("[Error] Failed to send buffered message: %v", err)
		} else {
			log.Printf("[Sent] Buffered message to %s: %s", sb.msg.GetReceiveID(), truncateString(content, 50))
		}
		return
	}

	if !sb.sentExecuting {
		sb.sentExecuting = true
		sb.mu.Unlock()

		if err := sb.client.ReplyText(sb.ctx, sb.msg, "执行中..."); err != nil {
			log.Printf("[Error] Failed to send 'executing' message: %v", err)
		} else {
			log.Printf("[Sent] Executing message to %s", sb.msg.GetReceiveID())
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
		if err := sb.client.ReplyText(sb.ctx, sb.msg, content); err != nil {
			log.Printf("[Error] Failed to send final buffered message: %v", err)
		} else {
			log.Printf("[Sent] Final buffered message to %s: %s", sb.msg.GetReceiveID(), truncateString(content, 50))
		}
	}
}

// MessageRouter 消息路由器
type MessageRouter struct {
	agentMgr    *AgentManager
	shellCmds   *ShellCommands
	client      *channels.FeishuClient
}

// NewMessageRouter 创建消息路由器
func NewMessageRouter(agentMgr *AgentManager, shellCmds *ShellCommands, client *channels.FeishuClient) *MessageRouter {
	return &MessageRouter{
		agentMgr:  agentMgr,
		shellCmds: shellCmds,
		client:    client,
	}
}

// HandleMessage 处理接收到的消息
func (mr *MessageRouter) HandleMessage(msg *channels.InboundMessage) {
	log.Printf("[Router] Received message from %s in %s: %s", msg.SenderID, msg.ChatID, msg.Content)

	// 检查是否是 Shell 命令
	if strings.HasPrefix(msg.Content, "!") {
		mr.handleShellCommand(msg)
		return
	}

	// 交给 Agent 处理
	mr.handleAgentMessage(msg)
}

// handleShellCommand 处理 Shell 命令
func (mr *MessageRouter) handleShellCommand(msg *channels.InboundMessage) {
	ctx := context.Background()

	// 解析命令（去掉 ! 前缀）
	command := strings.TrimSpace(msg.Content[1:])
	result := mr.shellCmds.ExecuteShellCommand(ctx, command)

	// 发送回复
	if err := mr.client.ReplyText(ctx, msg, result); err != nil {
		log.Printf("[Router] Failed to reply: %v", err)
	}
}

// handleAgentMessage 处理 Agent 消息
func (mr *MessageRouter) handleAgentMessage(msg *channels.InboundMessage) {
	ctx := context.Background()

	// 获取 channel 对应的 Agent
	agent, ok := mr.agentMgr.GetChannelAgent(msg.ChatID)
	if !ok {
		log.Printf("[Router] No agent found for channel %s", msg.ChatID)
		if err := mr.client.ReplyText(ctx, msg, "抱歉，没有可用的 Agent。"); err != nil {
			log.Printf("[Router] Failed to reply: %v", err)
		}
		return
	}

	log.Printf("[Router] Agent %s handling message", agent.Name)

	// 使用 Agent 处理消息
	go handleAgentMessage(ctx, mr.client, msg, agent)
}

// handleAgentMessage 使用 Agent 处理消息
func handleAgentMessage(ctx context.Context, client *channels.FeishuClient, msg *channels.InboundMessage, agent *Agent) {
	log.Printf("[Agent] Starting to process message from %s", msg.SenderID)

	// 创建流缓冲区
	buffer := NewStreamBuffer(ctx, client, msg)
	defer buffer.Close()

	// 创建输出通道
	outputChan := make(chan string)

	// 使用 WaitGroup 等待 goroutine 完成
	var wg sync.WaitGroup
	wg.Add(1)

	// 启动发送 goroutine
	go func() {
		defer wg.Done()
		log.Printf("[Agent] Output writer started")
		for content := range outputChan {
			log.Printf("[Agent] Writing to buffer: %s", truncateString(content, 30))
			buffer.Write(content)
		}
		log.Printf("[Agent] Output writer finished")
	}()

	// 处理消息
	log.Printf("[Agent] Calling agent.Process()")
	if err := agent.Process(ctx, msg.Content, outputChan); err != nil {
		log.Printf("[Error] Agent processing failed: %v", err)
		buffer.Write(fmt.Sprintf("\n[处理错误: %v]", err))
	}
	log.Printf("[Agent] Finished processing message")

	// 等待 goroutine 完全消费完 outputChan
	wg.Wait()
	log.Printf("[Agent] Output writer goroutine exited")
}

// truncateString 截断字符串
func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
