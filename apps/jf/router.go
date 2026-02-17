package main

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"

	"github.com/jackfish212/jackfish/bus"
	"github.com/jackfish212/jackfish/channels"
	"github.com/jackfish212/jackfish/config"
)

// MessageRouter 消息路由器
type MessageRouter struct {
	agentMgr  *AgentManager
	shellCmds *ShellCommands
	client    *channels.FeishuClient
	msgBus    *bus.MessageBus
}

// NewMessageRouter 创建消息路由器
func NewMessageRouter(agentMgr *AgentManager, shellCmds *ShellCommands, client *channels.FeishuClient, msgBus *bus.MessageBus) *MessageRouter {
	return &MessageRouter{
		agentMgr:  agentMgr,
		shellCmds: shellCmds,
		client:    client,
		msgBus:    msgBus,
	}
}

// HandleMessage 处理接收到的消息（直接调用，兼容旧路径）
func (mr *MessageRouter) HandleMessage(msg *channels.InboundMessage) {
	slog.Info("Router received message", "sender", msg.SenderID, "chat", msg.ChatID, "content", msg.Content)

	// 检查是否是 Shell 命令
	if strings.HasPrefix(msg.Content, "!") {
		mr.handleShellCommand(msg)
		return
	}

	// 交给 Agent 处理
	mr.handleAgentMessage(msg)
}

// HandleBusMessage 处理从 MessageBus 消费的入站消息
func (mr *MessageRouter) HandleBusMessage(busMsg *bus.InboundMessage) {
	// 转换为 channels.InboundMessage 以复用已有逻辑
	msg := &channels.InboundMessage{
		MessageID:  busMsg.MessageID,
		ChatID:     busMsg.ChatID,
		ChatType:   busMsg.ChatType,
		SenderID:   busMsg.SenderID,
		SenderName: busMsg.SenderName,
		Content:    busMsg.Content,
		Metadata:   busMsg.Metadata,
	}
	mr.HandleMessage(msg)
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
		slog.Error("Router failed to reply", "error", err)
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
		slog.Error("Router failed to send debug info", "error", err)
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
		slog.Info("Router auto-binding channel to agent", "channel", channelKey, "agent", agent.Name)
		// 保存到配置（需要获取 app_id）
		if mr.shellCmds != nil {
			appID := mr.shellCmds.GetFirstFeishuAppID()
			slog.Debug("Router saving channel binding to config")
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
		slog.Warn("Router: No agent found for channel", "channel", channelKey)
		return
	}

	slog.Info("Router: Agent handling message", "agent", agent.Name)

	// 使用 Agent 处理消息
	go handleAgentMessage(ctx, mr.client, msg, agent, channelKey)
}

// handleAgentMessage 使用 Agent 处理消息
func handleAgentMessage(ctx context.Context, client *channels.FeishuClient, msg *channels.InboundMessage, agent *Agent, channelKey string) {
	slog.Debug("Agent starting to process message", "sender", msg.SenderID)

	// 创建流缓冲区，通过 SendFunc 闭包绑定 FeishuClient 的回复方法
	sendFn := func(ctx context.Context, content string) error {
		return client.ReplyText(ctx, msg, content)
	}
	buffer := NewStreamBuffer(ctx, sendFn)
	defer buffer.Close()

	// 创建输出通道
	outputChan := make(chan string)

	// 使用 WaitGroup 等待 goroutine 完成
	var wg sync.WaitGroup
	wg.Add(1)

	// 启动发送 goroutine
	go func() {
		defer wg.Done()
		slog.Debug("Agent output writer started")
		for content := range outputChan {
			slog.Debug("Agent writing to buffer", "content", truncateString(content, 30))
			buffer.Write(content)
		}
		slog.Debug("Agent output writer finished")
	}()

	// 处理消息
	slog.Debug("Agent calling Process()")
	if err := agent.Process(ctx, msg.Content, outputChan); err != nil {
		slog.Error("Agent processing failed", "error", err)
		buffer.Write(fmt.Sprintf("\n[处理错误: %v]", err))
	}
	slog.Debug("Agent finished processing message")

	// 等待 goroutine 完全消费完 outputChan
	wg.Wait()
	slog.Debug("Agent output writer goroutine exited")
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
