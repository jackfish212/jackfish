package main

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/jackfish212/jackfish/channels"
	"github.com/jackfish212/jackfish/config"
)

// StreamBuffer 管理流式输出，带缓冲和定时刷新
type StreamBuffer struct {
	mu            sync.Mutex
	buffer        string
	client        *channels.FeishuClient
	msg           *channels.InboundMessage
	ctx           context.Context
	flushInterval time.Duration
	lastWriteTime time.Time
	done          chan struct{}
	sentExecuting bool
	hasUnflushed  bool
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
	agentMgr  *AgentManager
	shellCmds *ShellCommands
	client    *channels.FeishuClient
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

	// 处理 !debug 命令
	if command == "debug" {
		mr.sendDebugInfo(msg)
		return
	}

	result := mr.shellCmds.ExecuteShellCommand(ctx, command)

	// 发送回复
	if err := mr.client.ReplyText(ctx, msg, result); err != nil {
		log.Printf("[Router] Failed to reply: %v", err)
	}
}

// sendDebugInfo 发送调试信息
func (mr *MessageRouter) sendDebugInfo(msg *channels.InboundMessage) {
	ctx := context.Background()

	channelKey := "feishu:" + msg.ChatID
	bindings := mr.agentMgr.ListChannelBindings()
	agent, _ := mr.agentMgr.GetChannelAgent(channelKey)

	debugInfo := buildDebugInfo(channelKey, bindings, agent, msg)

	// 群聊时 at 发送者
	if msg.ChatType == "group" {
		debugInfo = channels.FormatMention(msg.SenderID, msg.SenderName) + " " + debugInfo
	}

	if err := mr.client.ReplyText(ctx, msg, debugInfo); err != nil {
		log.Printf("[Router] Failed to send debug info: %v", err)
	}
}

// handleAgentMessage 处理 Agent 消息
func (mr *MessageRouter) handleAgentMessage(msg *channels.InboundMessage) {
	ctx := context.Background()

	// 使用 "feishu:chat_id" 格式获取 channel 对应的 Agent
	channelKey := "feishu:" + msg.ChatID
	bindings := mr.agentMgr.ListChannelBindings()

	// 检查是否有明确的绑定
	hasExplicitBinding := false
	if _, exists := bindings[channelKey]; exists {
		hasExplicitBinding = true
	}

	agent, _ := mr.agentMgr.GetChannelAgent(channelKey)

	// 如果没有明确绑定但有可用 Agent，自动绑定并保存
	if !hasExplicitBinding && agent != nil {
		log.Printf("[Router] Auto-binding channel %s to agent %s", channelKey, agent.Name)
		// 保存到配置（需要获取 app_id）
		if mr.shellCmds != nil {
			appID := mr.shellCmds.GetFirstFeishuAppID()
			log.Printf("[Router] Saving channel binding to config...")
			mr.shellCmds.SaveChannelBinding(channelKey, agent.Name, "feishu", appID)
			// 同时更新内存中的绑定
			mr.agentMgr.BindChannel(channelKey, config.ChannelAgentBinding{
				Agent: agent.Name,
				IM: config.IMInfo{
					Platform: "feishu",
					Key:      appID,
				},
			})
		}
		bindings = mr.agentMgr.ListChannelBindings()
	}

	if agent == nil {
		log.Printf("[Router] No agent found for channel %s", channelKey)
		return
	}

	log.Printf("[Router] Agent %s handling message", agent.Name)

	// 使用 Agent 处理消息
	go handleAgentMessage(ctx, mr.client, msg, agent, channelKey)
}

// handleAgentMessage 使用 Agent 处理消息
func handleAgentMessage(ctx context.Context, client *channels.FeishuClient, msg *channels.InboundMessage, agent *Agent, channelKey string) {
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

// buildDebugInfo 构建调试信息
func buildDebugInfo(currentChannel string, bindings map[string]config.ChannelAgentBinding, agent *Agent, msg *channels.InboundMessage) string {
	var sb strings.Builder

	// 发送者信息
	sb.WriteString("--- 发送者信息 ---\n")
	if msg != nil {
		if msg.ChatType == "group" {
			// 群聊中显示 @用户名 (ID: xxx)
			if msg.SenderName != "" {
				sb.WriteString(fmt.Sprintf("发送者: @%s (ID: %s)\n", msg.SenderName, msg.SenderID))
			} else {
				sb.WriteString(fmt.Sprintf("发送者: @%s\n", msg.SenderID))
			}
		} else {
			// 私聊中显示 用户名 (ID: xxx)
			if msg.SenderName != "" {
				sb.WriteString(fmt.Sprintf("发送者: %s (ID: %s)\n", msg.SenderName, msg.SenderID))
			} else {
				sb.WriteString(fmt.Sprintf("发送者: %s\n", msg.SenderID))
			}
		}
	} else {
		sb.WriteString("发送者: (未知)\n")
	}

	// 当前消息的路由信息
	sb.WriteString("\n--- 当前消息路由信息 ---\n")
	sb.WriteString(fmt.Sprintf("Channel ID: %s\n", currentChannel))

	if agent != nil {
		sb.WriteString(fmt.Sprintf("Agent: %s (provider: %s, model: %s)\n", agent.Name, agent.Provider, agent.Model))
	} else {
		sb.WriteString("Agent: (未找到)\n")
	}

	// 所有 Gateway 绑定
	sb.WriteString("\n--- Gateway 绑定列表 ---\n")
	if len(bindings) == 0 {
		sb.WriteString("  (无绑定，将使用第一个 Agent)\n")
	} else {
		for ch, binding := range bindings {
			marker := ""
			if ch == currentChannel {
				marker = " <- 当前"
			}
			sb.WriteString(fmt.Sprintf("  %s -> %s [im:%s:%s]%s\n", ch, binding.Agent, binding.IM.Platform, binding.IM.Key, marker))
		}
	}

	sb.WriteString("\n正在处理消息...\n")
	return sb.String()
}

// truncateString 截断字符串
func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
