package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/jackfish212/jackfish/llm"
	"github.com/jackfish212/jackfish/llm/providers/openai"
	vos "github.com/jackfish212/jackfish/vos"
	// Import builtins to trigger auto-registration with vos.New()
	_ "github.com/jackfish212/jackfish/vos/builtins"
	"github.com/jackfish212/jackfish/vos/mounts"
)

func main() {
	fmt.Println(strings.Repeat("=", 80))
	fmt.Println("LLM 与 VOS 集成演示")
	fmt.Println("让 LLM 自主探索虚拟文件系统并总结其结构")
	fmt.Println(strings.Repeat("=", 80))
	fmt.Println()

	// 1. 加载配置
	config, err := loadConfig()
	if err != nil {
		fmt.Printf("错误: 无法加载配置: %v\n", err)
		fmt.Println("\n请在项目根目录创建 config.json 文件")
		os.Exit(1)
	}

	// 2. 创建 LLM 客户端
	client, err := openai.New(config)
	if err != nil {
		fmt.Printf("错误: 无法创建 LLM 客户端: %v\n", err)
		os.Exit(1)
	}

	// 3. 设置 VOS 虚拟文件系统
	fmt.Println("正在初始化虚拟文件系统...")
	v := setupDemoVOS()
	shell := v.Shell()
	// PATH 包含 /bin（系统命令）和 /tools（自定义工具），便于解析 ls、greet 等
	shell.Env.Set("PATH", "/bin:/tools")
	ctx := context.Background()

	// 4. 创建工具定义
	tools := []llm.Tool{createVOSShellTool()}

	// 5. 准备初始对话
	messages := []llm.Message{
		{
			Role: llm.RoleSystem,
			Content: `你是一个虚拟文件系统的探索助手。你可以使用 shell 工具来执行命令并探索文件系统。

你的任务是：
1. 探索根目录结构，查看有哪些挂载点
2. 浏览每个挂载点的内容
3. 读取一些关键文件了解系统功能
4. 测试可执行函数（如果有的话）
5. 最后给出一个清晰的总结，包括：
   - VOS 的整体结构
   - 各个挂载点的用途
   - 可用的功能和工具
   - 系统的特点

请详细记录你的探索过程，让读者能够理解 VOS 的工作原理。`,
		},
		{
			Role:    llm.RoleUser,
			Content: "请开始探索这个 VOS 虚拟文件系统，并总结出它的结构和功能。",
		},
	}

	fmt.Println("开始对话循环...\n")

	// 6. 对话循环
	maxRounds := 20 // 最多 20 轮对话
	for round := 1; round <= maxRounds; round++ {
		fmt.Printf("\n%s 第 %d 轮对话 %s\n\n", strings.Repeat("-", 30), round, strings.Repeat("-", 30))

		// 发送请求
		req := llm.NewChatRequest(config.Model, messages).WithTools(tools)
		resp, err := client.Chat(ctx, req)
		if err != nil {
			fmt.Printf("错误: 对话失败: %v\n", err)
			os.Exit(1)
		}

		// 打印 AI 的文本响应
		if resp.Message.Content != "" {
			fmt.Printf("🤖 AI 回复:\n%s\n\n", indentText(resp.Message.Content, "   "))
		}

		// 将 AI 的响应添加到消息历史
		messages = append(messages, resp.Message)

		// 检查是否有工具调用
		if len(resp.Message.ToolCalls) == 0 {
			// 没有工具调用，AI 完成了探索
			fmt.Println("\n" + strings.Repeat("=", 80))
			fmt.Println("✅ AI 完成探索")
			fmt.Println(strings.Repeat("=", 80))
			fmt.Println()
			fmt.Println(resp.Message.Content)
			break
		}

		// 执行工具调用
		fmt.Printf("🔧 工具调用 (共 %d 个):\n\n", len(resp.Message.ToolCalls))
		for i, tc := range resp.Message.ToolCalls {
			fmt.Printf("  [%d] 工具: %s\n", i+1, tc.Name)

			// 解析命令参数
			commandArg, ok := tc.Args["command"].(string)
			if !ok {
				fmt.Printf("      ⚠️  错误: 无效的命令参数\n")
				continue
			}

			fmt.Printf("      命令: %s\n", commandArg)

			// 执行命令
			output := executeVOSShellCommand(ctx, shell, commandArg)

			// 显示输出（截取前几行避免过长）
			outputLines := strings.Split(strings.TrimSpace(output), "\n")
			if len(outputLines) > 10 {
				fmt.Printf("      输出 (显示前 10 行，共 %d 行):\n", len(outputLines))
				for _, line := range outputLines[:10] {
					fmt.Printf("        %s\n", line)
				}
				fmt.Printf("        ... (省略 %d 行)\n", len(outputLines)-10)
			} else {
				fmt.Printf("      输出:\n")
				for _, line := range outputLines {
					fmt.Printf("        %s\n", line)
				}
			}
			fmt.Println()

			// 将工具执行结果添加到消息历史
			messages = append(messages, llm.Message{
				Role:    llm.RoleTool,
				ToolID:  tc.ID,
				Content: output,
			})
		}

		// 打印 token 使用情况
		fmt.Printf("📊 Token 使用: prompt=%d, completion=%d, total=%d\n",
			resp.Usage.PromptTokens, resp.Usage.CompletionTokens, resp.Usage.TotalTokens)
	}

	fmt.Println("\n" + strings.Repeat("=", 80))
	fmt.Println("演示完成")
	fmt.Println(strings.Repeat("=", 80))
}

// loadConfig 从项目根目录加载配置文件
func loadConfig() (*llm.ProviderConfig, error) {
	// 尝试多个路径查找 config.json
	configPaths := []string{
		"config.json", // 当前目录（从项目根目录运行时）
		filepath.Join(filepath.Dir(os.Args[0]), "config.json"),       // 二进制文件所在目录
		filepath.Join(filepath.Dir(os.Args[0]), "..", "config.json"), // 二进制文件上级目录
		"../../config.json", // 从 examples/llm-with-vos/ 运行时
	}

	var configData []byte
	var err error
	for _, p := range configPaths {
		configData, err = os.ReadFile(p)
		if err == nil {
			break
		}
	}
	if err != nil {
		return nil, fmt.Errorf("读取配置文件失败（尝试了 %v）: %w", configPaths, err)
	}

	// 解析配置文件
	var cfg struct {
		DefaultProvider string                         `json:"default_provider"`
		Providers       map[string]*llm.ProviderConfig `json:"providers"`
	}

	if err := json.Unmarshal(configData, &cfg); err != nil {
		return nil, fmt.Errorf("解析配置文件失败: %w", err)
	}

	providerConfig, ok := cfg.Providers[cfg.DefaultProvider]
	if !ok {
		return nil, fmt.Errorf("配置中未找到默认提供商 '%s'", cfg.DefaultProvider)
	}

	fmt.Printf("已加载配置: provider=%s, model=%s, base_url=%s\n\n",
		providerConfig.Provider, providerConfig.Model, providerConfig.BaseURL)

	return providerConfig, nil
}

// createVOSShellTool 将 VOS Shell 命令包装为 LLM Tool
func createVOSShellTool() llm.Tool {
	return llm.Tool{
		Name:        "shell",
		Description: "Execute VOS shell commands to explore the virtual filesystem. System commands (ls, read, cat, write, stat, search, mount) are in PATH. Custom tools (greet, echo, count, uppercase) are under /tools. Examples: ls /, read /docs/readme.md, /tools/greet Alice.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"command": map[string]any{
					"type":        "string",
					"description": "The shell command to execute. Examples: 'ls /', 'read /docs/readme.md', 'stat /tools/greet', 'greet Alice' or '/tools/greet Alice', 'search .md'",
				},
			},
			"required": []string{"command"},
		},
	}
}

// executeVOSShellCommand 执行 VOS Shell 命令
func executeVOSShellCommand(ctx context.Context, shell *vos.Shell, command string) string {
	result := shell.Execute(ctx, command)
	if result.Code != 0 {
		return fmt.Sprintf("Error (exit code %d): %s", result.Code, result.Output)
	}
	return result.Output
}

// setupDemoVOS 创建一个包含示例内容的 VOS 实例
func setupDemoVOS() *vos.VirtualOS {
	v := vos.New()
	// Builtins are automatically registered at /bin when builtins package is imported

	// 1. 挂载文档目录（内存文件系统）
	docs := mounts.NewMemFS(vos.PermRW)
	docs.AddFile("readme.md", []byte(`# VOS 虚拟操作系统

VOS (Virtual Operating System) 是一个统一的虚拟文件系统接口。

## 核心特性

- **统一的挂载点管理**: 将不同的存储后端挂载到统一的路径树
- **多种存储后端支持**: 本地文件系统、内存文件系统、远程存储等
- **权限控制**: 支持读、写、执行权限
- **可执行函数支持**: 将 Go 函数注册为可执行的"二进制文件"
- **Shell 命令行界面**: 提供类 Unix 的命令行操作体验
- **搜索功能**: 跨挂载点的文件搜索

## 使用场景

- 构建 AI Agent 的工具系统
- 统一管理多种数据源
- 创建虚拟的可执行环境
- 实现类似容器的隔离环境
`), vos.PermRO)

	docs.AddFile("architecture.md", []byte(`# VOS 架构设计

## 核心组件

### 1. VirtualOS
顶层协调器，提供统一的操作接口：
- Mount/Unmount: 挂载点管理
- Stat/List: 文件元数据和列表查询
- Open/Write: 文件读写
- Exec: 执行可执行文件
- Search: 跨挂载点搜索

### 2. MountTable
挂载表管理，负责：
- 路径解析和最长前缀匹配
- 虚拟目录生成
- 并发安全

### 3. Provider 接口
存储提供者的最小接口：
- Stat(path) - 获取文件元数据
- List(path) - 列出目录内容

### 4. 可选能力接口
通过类型断言动态检测：
- Readable: 支持读取文件内容
- Writable: 支持写入文件
- Executable: 支持执行
- Searchable: 支持搜索

### 5. Shell
命令行界面，提供：
- 内置命令 (ls, cd, pwd, read, write, stat, search, mount)
- 路径执行 (直接执行 /bin/xxx)
- 管道支持 (cmd1 | cmd2)

## 设计哲学

1. **Unix 哲学**: Everything is a file
2. **能力检测**: 运行时类型断言，而非编译时接口约束
3. **最小接口**: Provider 只需实现 Stat 和 List
4. **路径为王**: 通过路径统一访问所有资源
`), vos.PermRO)

	docs.AddFile("tutorial.md", []byte(`# VOS 快速入门教程

## 基本概念

VOS 将所有资源组织为文件系统结构。通过挂载点(mount point)将不同的存储提供者挂载到路径树中。

## 常用命令

### 查看目录
`+"```"+`
ls /              # 列出根目录
ls /docs          # 列出 /docs 目录
`+"```"+`

### 读取文件
`+"```"+`
read /docs/readme.md
cat /data/config.yaml
`+"```"+`

### 查看文件信息
`+"```"+`
stat /docs/readme.md
`+"```"+`

### 执行程序
`+"```"+`
/bin/greet World
/bin/echo Hello
`+"```"+`

### 搜索文件
`+"```"+`
search readme      # 搜索包含 readme 的文件
search .md         # 搜索所有 .md 文件
`+"```"+`

### 查看挂载点
`+"```"+`
mount             # 显示所有挂载点
`+"```"+`

## 示例工作流

1. 查看系统结构: ls /
2. 浏览文档: read /docs/readme.md
3. 查看数据: read /data/users.json
4. 执行工具: /bin/greet Alice
5. 搜索文件: search .json
`), vos.PermRO)

	v.Mount("/docs", docs)

	// 2. 挂载示例数据目录
	data := mounts.NewMemFS(vos.PermRW)
	data.AddFile("users.json", []byte(`[
  {
    "id": 1,
    "name": "Alice",
    "role": "admin",
    "email": "alice@example.com"
  },
  {
    "id": 2,
    "name": "Bob",
    "role": "developer",
    "email": "bob@example.com"
  },
  {
    "id": 3,
    "name": "Charlie",
    "role": "designer",
    "email": "charlie@example.com"
  }
]`), vos.PermRO)

	data.AddFile("config.yaml", []byte(`server:
  host: localhost
  port: 8080
  debug: true

database:
  driver: postgres
  host: localhost
  port: 5432
  name: mydb
  username: admin

features:
  - authentication
  - logging
  - monitoring
`), vos.PermRO)

	data.AddFile("stats.txt", []byte(`System Statistics
================

Total Users: 3
Active Sessions: 15
CPU Usage: 45%
Memory Usage: 2.3 GB / 8 GB
Disk Usage: 120 GB / 500 GB
Uptime: 15 days 3 hours
`), vos.PermRO)

	v.Mount("/data", data)

	// 3. 挂载可执行函数目录（FuncFS）
	funcFS := mounts.NewFuncFS()

	// 注册 greet 函数
	funcFS.RegisterFunc("greet", func(_ context.Context, args []string, stdin string) (string, error) {
		name := "World"
		if len(args) > 0 {
			name = strings.Join(args, " ")
		}
		return fmt.Sprintf("👋 Hello, %s! Welcome to VOS!\n", name), nil
	}, mounts.FuncMeta{
		Description: "向某人问好",
		Usage:       "greet [name]",
	})

	// 注册 echo 函数
	funcFS.RegisterFunc("echo", func(_ context.Context, args []string, stdin string) (string, error) {
		result := strings.Join(args, " ")
		if stdin != "" {
			result = stdin
		}
		return result + "\n", nil
	}, mounts.FuncMeta{
		Description: "回显输入的参数或标准输入",
		Usage:       "echo [text...] 或通过管道使用",
	})

	// 注册 count 函数
	funcFS.RegisterFunc("count", func(_ context.Context, args []string, stdin string) (string, error) {
		input := stdin
		if len(args) > 0 {
			input = strings.Join(args, " ")
		}
		lines := strings.Split(strings.TrimSpace(input), "\n")
		words := strings.Fields(input)
		chars := len(input)
		return fmt.Sprintf("📊 统计结果:\n  行数: %d\n  单词数: %d\n  字符数: %d\n",
			len(lines), len(words), chars), nil
	}, mounts.FuncMeta{
		Description: "统计文本的行数、单词数和字符数",
		Usage:       "count [text...] 或通过管道使用",
	})

	// 注册 uppercase 函数
	funcFS.RegisterFunc("uppercase", func(_ context.Context, args []string, stdin string) (string, error) {
		input := stdin
		if len(args) > 0 {
			input = strings.Join(args, " ")
		}
		return strings.ToUpper(input) + "\n", nil
	}, mounts.FuncMeta{
		Description: "将文本转换为大写",
		Usage:       "uppercase [text...] 或通过管道使用",
	})

	// 自定义工具挂载到 /tools，与 /bin 系统命令区分
	v.Mount("/tools", funcFS)

	// 4. 挂载系统信息目录
	system := mounts.NewMemFS(vos.PermRO)
	system.AddFile("version.txt", []byte(`VOS Version 1.0.0
Build: 2024-02-15
Go Version: 1.24.0
Architecture: amd64
`), vos.PermRO)

	system.AddFile("about.txt", []byte(`VOS - Virtual Operating System

VOS 是一个受 Unix 哲学启发的虚拟文件系统框架。
它允许你将任意数据源、函数、服务等统一挂载为文件系统结构。

特点：
- 简洁的 Provider 接口
- 动态能力检测
- 类 Unix 的 Shell 体验
- 强大的可扩展性

适用于：
- AI Agent 工具系统
- 数据集成平台
- 虚拟执行环境
- 微服务编排
`), vos.PermRO)

	v.Mount("/system", system)

	// 5. 挂载临时目录（可写）
	tmp := mounts.NewMemFS(vos.PermRW)
	v.Mount("/tmp", tmp)

	return v
}

// indentText 为文本添加缩进
func indentText(text string, indent string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = indent + line
	}
	return strings.Join(lines, "\n")
}
