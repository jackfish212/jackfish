package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/jackfish212/jackfish/config"
	"github.com/jackfish212/jackfish/llm"
	vos "github.com/jackfish212/jackfish/vos"
)

// Agent LLM Agent
type Agent struct {
	Name         string
	Provider     string
	Model        string
	SystemPrompt string
	MaxTurns     int

	v     *vos.VirtualOS
	shell *vos.Shell // 临时 shell，仅在 Process 执行期间使用
	llm   llm.Client
	tools []llm.Tool
}

// NewAgent 创建新的 Agent
func NewAgent(v *vos.VirtualOS, name string, provider string, model string, systemPrompt string, maxTurns int, llmClient llm.Client) *Agent {
	// 默认值为 20
	if maxTurns <= 0 {
		maxTurns = 20
	}

	return &Agent{
		Name:         name,
		Provider:     provider,
		Model:        model,
		SystemPrompt: systemPrompt,
		MaxTurns:     maxTurns,
		v:            v,
		llm:          llmClient,
		tools:        []llm.Tool{createVOSShellTool()},
	}
}

// Process 处理用户消息并写入输出通道
// 每次调用创建独立的 Shell，实现真正的并行处理
func (a *Agent) Process(ctx context.Context, userMessage string, outputChan chan<- string) error {
	slog.Debug("Agent processing message", "agent", a.Name, "message_len", len(userMessage))

	// 每次请求创建独立的 Shell，确保并行安全
	shell := a.v.Shell(a.Name)
	a.shell = shell
	defer func() { a.shell = nil }()

	// 记录会话开始时间
	sessionStart := time.Now()

	// 从 VOS 的 ~/AGENT.md 加载系统提示词
	systemPrompt := a.loadSystemPromptFromVOS()

	// 无状态模式：只使用 system prompt + 当前用户消息，不保留历史
	messages := []llm.Message{
		{Role: llm.RoleSystem, Content: systemPrompt},
		{Role: llm.RoleUser, Content: userMessage},
	}

	// 收集会话日志用于持久化
	var sessionLog sessionLogData
	sessionLog.Time = sessionStart
	sessionLog.UserMessage = userMessage

	maxRounds := a.MaxTurns
	slog.Debug("Agent starting processing loop", "agent", a.Name, "max_rounds", maxRounds)

	for round := 1; round <= maxRounds; round++ {
		slog.Debug("Agent LLM round", "agent", a.Name, "round", round, "max_rounds", maxRounds)

		// 发送请求到 LLM
		req := llm.NewChatRequest(a.Model, messages).WithTools(a.tools)

		// 使用非流式输出
		resp, err := a.llm.Chat(ctx, req)
		if err != nil {
			slog.Error("Agent LLM chat error", "agent", a.Name, "error", err)
			return fmt.Errorf("chat failed: %w", err)
		}

		// 发送文本响应
		if resp.Message.Content != "" {
			slog.Debug("Agent sending text response", "agent", a.Name, "content_len", len(resp.Message.Content))
			outputChan <- resp.Message.Content
			sessionLog.AssistantMessages = append(sessionLog.AssistantMessages, resp.Message.Content)
		}

		// 检查是否有工具调用
		if len(resp.Message.ToolCalls) == 0 {
			// 没有工具调用，完成
			slog.Debug("Agent completed (no tool calls)", "agent", a.Name, "round", round)
			a.saveSessionLog(ctx, &sessionLog)
			close(outputChan)
			return nil
		}

		// 执行工具调用
		slog.Debug("Agent executing tool calls", "agent", a.Name, "count", len(resp.Message.ToolCalls))
		var toolResults strings.Builder
		toolResults.WriteString(fmt.Sprintf("\n[工具调用，共 %d 个]\n", len(resp.Message.ToolCalls)))
		for i, tc := range resp.Message.ToolCalls {
			slog.Debug("Agent executing tool", "agent", a.Name, "tool", tc.Name, "args", tc.Args)
			toolResults.WriteString(fmt.Sprintf("%d. %s\n", i+1, tc.Name))

			commandArg, ok := tc.Args["command"].(string)
			if !ok {
				slog.Warn("Agent tool call: invalid command argument", "agent", a.Name, "tool", tc.Name)
				toolResults.WriteString("   错误: 无效的命令参数\n")
				continue
			}

			toolResults.WriteString(fmt.Sprintf("   命令: %s\n", commandArg))

			// 执行命令
			result := a.executeShellCommand(ctx, commandArg)
			slog.Debug("Agent tool result", "agent", a.Name, "tool", tc.Name, "result_len", len(result))
			toolResults.WriteString(fmt.Sprintf("   结果:\n%s\n", indentText(result, "   ")))

			// 记录工具调用
			sessionLog.ToolCalls = append(sessionLog.ToolCalls, toolCallLog{
				Command: commandArg,
				Result:  truncateString(result, 500),
			})

			// 无状态模式：将工具结果直接追加到当前消息列表
			messages = append(messages, llm.Message{
				Role:    llm.RoleTool,
				ToolID:  tc.ID,
				Content: result,
			})
		}

		// 批量发送工具调用结果
		outputChan <- toolResults.String()
	}

	slog.Warn("Agent reached max rounds", "agent", a.Name, "max_rounds", maxRounds)
	a.saveSessionLog(ctx, &sessionLog)
	close(outputChan)
	return nil
}

// ---------------------------------------------------------------------------
// Session logging — 将每次对话持久化到 ~/memory/sessions/YYYY-MM-DD.md
// ---------------------------------------------------------------------------

// sessionLogData 收集一次 Process 调用的完整会话数据
type sessionLogData struct {
	Time              time.Time
	UserMessage       string
	AssistantMessages []string
	ToolCalls         []toolCallLog
}

// toolCallLog 记录一次工具调用
type toolCallLog struct {
	Command string
	Result  string
}

// saveSessionLog 将会话日志追加到 ~/memory/sessions/YYYY-MM-DD.md
func (a *Agent) saveSessionLog(ctx context.Context, data *sessionLogData) {
	if data == nil || data.UserMessage == "" {
		return
	}

	dateStr := data.Time.Format("2006-01-02")
	timeStr := data.Time.Format("15:04")
	sessPath := "/home/" + a.Name + "/memory/sessions/" + dateStr + ".md"

	// 构建会话条目
	var entry strings.Builder
	entry.WriteString(fmt.Sprintf("## [%s]\n\n", timeStr))
	entry.WriteString(fmt.Sprintf("**User:** %s\n\n", data.UserMessage))

	// 工具调用摘要（如有）
	if len(data.ToolCalls) > 0 {
		entry.WriteString(fmt.Sprintf("**Tools:** (%d calls)\n", len(data.ToolCalls)))
		for _, tc := range data.ToolCalls {
			entry.WriteString(fmt.Sprintf("- `%s`\n", tc.Command))
		}
		entry.WriteString("\n")
	}

	// 助手回复
	if len(data.AssistantMessages) > 0 {
		combined := strings.Join(data.AssistantMessages, "\n")
		// 截断过长的回复，避免 session 文件膨胀
		if len(combined) > 2000 {
			combined = combined[:2000] + "\n...(truncated)"
		}
		entry.WriteString(fmt.Sprintf("**Assistant:** %s\n", combined))
	}

	entry.WriteString("\n---\n\n")

	// 读取已有内容
	existing := ""
	if f, err := a.v.Open(ctx, sessPath); err == nil {
		raw, readErr := io.ReadAll(f)
		f.Close()
		if readErr == nil {
			existing = string(raw)
		}
	}

	// 拼接：如果是新文件，加标题头
	var newContent string
	if existing == "" {
		newContent = fmt.Sprintf("# Sessions %s\n\n%s", dateStr, entry.String())
	} else {
		newContent = existing + entry.String()
	}

	if err := a.v.Write(ctx, sessPath, strings.NewReader(newContent)); err != nil {
		slog.Warn("Failed to save session log", "agent", a.Name, "path", sessPath, "error", err)
	} else {
		slog.Debug("Session log saved", "agent", a.Name, "path", sessPath, "user_len", len(data.UserMessage))
	}
}

// SwitchModel 切换模型
func (a *Agent) SwitchModel(llmClient llm.Client) {
	a.llm = llmClient
}

// executeShellCommand 执行 VOS Shell 命令
func (a *Agent) executeShellCommand(ctx context.Context, command string) string {
	result := a.shell.Execute(ctx, command)
	if result.Code != 0 {
		return fmt.Sprintf("Error (exit code %d): %s", result.Code, result.Output)
	}
	return result.Output
}

// loadSystemPromptFromVOS 从 VOS 的 ~/AGENT.md 加载系统提示词
// 如果文件不存在或读取失败，返回默认的 SystemPrompt
func (a *Agent) loadSystemPromptFromVOS() string {
	slog.Debug("Loading system prompt from VOS ~/AGENT.md", "agent", a.Name)

	// 尝试读取 ~/AGENT.md（VOS 路径）
	result := a.shell.Execute(context.Background(), "read ~/AGENT.md")
	if result.Code != 0 {
		slog.Info("VOS ~/AGENT.md not found, using default SystemPrompt", "agent", a.Name, "error", result.Output)
		return a.SystemPrompt
	}

	content := strings.TrimSpace(result.Output)
	if content == "" {
		slog.Info("VOS ~/AGENT.md is empty, using default SystemPrompt", "agent", a.Name)
		return a.SystemPrompt
	}

	slog.Info("Loaded system prompt from VOS ~/AGENT.md", "agent", a.Name, "length", len(content))
	slog.Debug("System prompt content preview", "agent", a.Name, "preview", truncateString(content, 100))
	return content
}

// AgentManager Agent 管理器
type AgentManager struct {
	agents        map[string]*Agent                           // name -> Agent
	channelAgents map[string]config.ChannelAgentBinding        // channelKey -> binding
	mu            sync.RWMutex
}

// NewAgentManager 创建 Agent 管理器
func NewAgentManager() *AgentManager {
	return &AgentManager{
		agents:        make(map[string]*Agent),
		channelAgents: make(map[string]config.ChannelAgentBinding),
	}
}

// RegisterAgent 注册 Agent
func (am *AgentManager) RegisterAgent(agent *Agent) {
	am.mu.Lock()
	defer am.mu.Unlock()
	am.agents[agent.Name] = agent
}

// GetAgent 获取 Agent
func (am *AgentManager) GetAgent(name string) (*Agent, bool) {
	am.mu.RLock()
	defer am.mu.RUnlock()
	agent, ok := am.agents[name]
	return agent, ok
}

// ListAgents 列出所有 Agent
func (am *AgentManager) ListAgents() []*Agent {
	am.mu.RLock()
	defer am.mu.RUnlock()

	agents := make([]*Agent, 0, len(am.agents))
	for _, agent := range am.agents {
		agents = append(agents, agent)
	}
	return agents
}

// BindChannel 绑定 channel 到 agent（使用 ChannelAgentBinding）
func (am *AgentManager) BindChannel(channelID string, binding config.ChannelAgentBinding) {
	am.mu.Lock()
	defer am.mu.Unlock()
	am.channelAgents[channelID] = binding
}

// BindChannelByName 绑定 channel 到 agent（简化版本，只传 agent 名称）
func (am *AgentManager) BindChannelByName(channelID, agentName string) {
	am.mu.Lock()
	defer am.mu.Unlock()
	am.channelAgents[channelID] = config.ChannelAgentBinding{
		Agent: agentName,
	}
}

// GetChannelAgent 获取 channel 对应的 agent
func (am *AgentManager) GetChannelAgent(channelID string) (*Agent, bool) {
	am.mu.RLock()
	defer am.mu.RUnlock()

	binding, ok := am.channelAgents[channelID]
	if !ok {
		// 如果没有绑定，返回第一个 Agent
		for _, agent := range am.agents {
			return agent, true
		}
		return nil, false
	}

	agent, ok := am.agents[binding.Agent]
	return agent, ok
}

// GetChannelAgentName 获取 channel 绑定的 agent 名称
func (am *AgentManager) GetChannelAgentName(channelID string) string {
	am.mu.RLock()
	defer am.mu.RUnlock()

	if binding, ok := am.channelAgents[channelID]; ok {
		return binding.Agent
	}
	// 返回第一个
	for name := range am.agents {
		return name
	}
	return ""
}

// ListChannelBindings 列出所有 channel 绑定
func (am *AgentManager) ListChannelBindings() map[string]config.ChannelAgentBinding {
	am.mu.RLock()
	defer am.mu.RUnlock()

	bindings := make(map[string]config.ChannelAgentBinding)
	for k, v := range am.channelAgents {
		bindings[k] = v
	}
	return bindings
}

// SetChannelAgentsFromConfig 从配置初始化 channel -> agent 映射
func (am *AgentManager) SetChannelAgentsFromConfig(channels map[string]config.ChannelAgentBinding) {
	am.mu.Lock()
	defer am.mu.Unlock()
	for k, v := range channels {
		am.channelAgents[k] = v
	}
}

// createVOSShellTool 将 VOS Shell 命令包装为 LLM Tool
func createVOSShellTool() llm.Tool {
	return llm.Tool{
		Name:        "shell",
		Description: "Execute VOS shell commands to explore the virtual filesystem. Available commands: ls, read, cat, stat, search, grep, cd, pwd, mount. Examples: 'ls /', 'read /docs/readme.md', 'search .md', 'stat /tools/greet'",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"command": map[string]any{
					"type":        "string",
					"description": "The shell command to execute. Examples: 'ls /', 'read /docs/readme.md', 'stat /tools/greet', 'search .md', 'cd /docs', 'pwd'",
				},
			},
			"required": []string{"command"},
		},
	}
}

// indentText 为文本添加缩进
func indentText(text string, indent string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = indent + line
	}
	return strings.Join(lines, "\n")
}
