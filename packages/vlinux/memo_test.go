package vlinux

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackfish212/jackfish/vos"
	"github.com/jackfish212/jackfish/vos/mounts"
)

// setupMemoEnv 创建一个带有 home 目录和 memory 子结构的测试环境
func setupMemoEnv(t *testing.T) (*vos.VirtualOS, *vos.Shell) {
	t.Helper()
	v := vos.New()
	if _, err := Configure(v); err != nil {
		t.Fatalf("Configure() failed: %v", err)
	}

	// 模拟 agent home 目录结构
	homeFS := mounts.NewMemFS(vos.PermRW)
	homeFS.AddDir("memory")
	homeFS.AddDir("memory/daily")
	homeFS.AddDir("memory/topics")
	homeFS.AddDir("memory/sessions")
	homeFS.AddFile("memory/facts.json", []byte("{}\n"), vos.PermRW)
	v.Mount("/home/testbot", homeFS)

	shell := v.Shell("testbot")
	return v, shell
}

// ---------------------------------------------------------------------------
// memo add — 写入日志
// ---------------------------------------------------------------------------

func TestMemo_用户故事_记录今日日志(t *testing.T) {
	_, shell := setupMemoEnv(t)
	ctx := context.Background()

	// Agent 使用 memo add 记录一条今日日志
	result := shell.Execute(ctx, `memo add "和用户讨论了 memory 设计方案"`)
	if result.Code != 0 {
		t.Fatalf("memo add failed: code=%d output=%s", result.Code, result.Output)
	}
	if !strings.Contains(result.Output, "added to daily") {
		t.Errorf("expected 'added to daily', got: %s", result.Output)
	}

	// 验证能通过 memo today 读回来
	result = shell.Execute(ctx, "memo today")
	if result.Code != 0 {
		t.Fatalf("memo today failed: code=%d output=%s", result.Code, result.Output)
	}
	if !strings.Contains(result.Output, "memory 设计方案") {
		t.Errorf("today's log should contain the entry, got: %s", result.Output)
	}
}

func TestMemo_用户故事_追加多条日志(t *testing.T) {
	_, shell := setupMemoEnv(t)
	ctx := context.Background()

	// 连续记录两条
	shell.Execute(ctx, `memo add "第一条记录"`)
	shell.Execute(ctx, `memo add "第二条记录"`)

	result := shell.Execute(ctx, "memo today")
	if result.Code != 0 {
		t.Fatalf("memo today failed: %s", result.Output)
	}
	if !strings.Contains(result.Output, "第一条记录") || !strings.Contains(result.Output, "第二条记录") {
		t.Errorf("today's log should contain both entries, got: %s", result.Output)
	}
}

func TestMemo_用户故事_记录到主题(t *testing.T) {
	_, shell := setupMemoEnv(t)
	ctx := context.Background()

	// Agent 使用 memo add --topic 记录到主题文件
	result := shell.Execute(ctx, `memo add --topic projects "开始实现 memory 系统"`)
	if result.Code != 0 {
		t.Fatalf("memo add --topic failed: code=%d output=%s", result.Code, result.Output)
	}
	if !strings.Contains(result.Output, "topic/projects") {
		t.Errorf("expected 'topic/projects', got: %s", result.Output)
	}

	// 验证能通过 memo topic 读回来
	result = shell.Execute(ctx, "memo topic projects")
	if result.Code != 0 {
		t.Fatalf("memo topic failed: %s", result.Output)
	}
	if !strings.Contains(result.Output, "memory 系统") {
		t.Errorf("topic should contain the entry, got: %s", result.Output)
	}
}

// ---------------------------------------------------------------------------
// memo set/get/facts — 结构化事实
// ---------------------------------------------------------------------------

func TestMemo_用户故事_存储和查询事实(t *testing.T) {
	_, shell := setupMemoEnv(t)
	ctx := context.Background()

	// 存储事实
	result := shell.Execute(ctx, `memo set user.timezone Asia/Shanghai`)
	if result.Code != 0 {
		t.Fatalf("memo set failed: %s", result.Output)
	}
	if !strings.Contains(result.Output, "user.timezone") {
		t.Errorf("expected key in output, got: %s", result.Output)
	}

	// 查询事实
	result = shell.Execute(ctx, "memo get user.timezone")
	if result.Code != 0 {
		t.Fatalf("memo get failed: %s", result.Output)
	}
	if !strings.Contains(result.Output, "Asia/Shanghai") {
		t.Errorf("expected 'Asia/Shanghai', got: %s", result.Output)
	}
}

func TestMemo_用户故事_查询不存在的事实(t *testing.T) {
	_, shell := setupMemoEnv(t)
	ctx := context.Background()

	result := shell.Execute(ctx, "memo get nonexistent.key")
	if result.Code != 0 {
		t.Fatalf("memo get should not error: %s", result.Output)
	}
	if !strings.Contains(result.Output, "not found") {
		t.Errorf("expected 'not found', got: %s", result.Output)
	}
}

func TestMemo_用户故事_列出所有事实(t *testing.T) {
	_, shell := setupMemoEnv(t)
	ctx := context.Background()

	// 先存几个
	shell.Execute(ctx, "memo set user.name Alice")
	shell.Execute(ctx, "memo set user.lang zh-CN")

	result := shell.Execute(ctx, "memo facts")
	if result.Code != 0 {
		t.Fatalf("memo facts failed: %s", result.Output)
	}
	if !strings.Contains(result.Output, "user.name") || !strings.Contains(result.Output, "user.lang") {
		t.Errorf("should list all facts, got: %s", result.Output)
	}
}

func TestMemo_用户故事_前缀查询事实(t *testing.T) {
	_, shell := setupMemoEnv(t)
	ctx := context.Background()

	shell.Execute(ctx, "memo set user.name Alice")
	shell.Execute(ctx, "memo set user.lang zh-CN")
	shell.Execute(ctx, "memo set project.name jack-fish")

	// 使用前缀 "user" 查询，应返回 user.* 的所有事实
	result := shell.Execute(ctx, "memo get user")
	if result.Code != 0 {
		t.Fatalf("memo get prefix failed: %s", result.Output)
	}
	if !strings.Contains(result.Output, "user.name") || !strings.Contains(result.Output, "user.lang") {
		t.Errorf("prefix query should return user.* facts, got: %s", result.Output)
	}
}

// ---------------------------------------------------------------------------
// memo topics — 列出主题
// ---------------------------------------------------------------------------

func TestMemo_用户故事_列出主题(t *testing.T) {
	_, shell := setupMemoEnv(t)
	ctx := context.Background()

	// 先创建几个主题
	shell.Execute(ctx, `memo add --topic projects "项目笔记"`)
	shell.Execute(ctx, `memo add --topic preferences "偏好记录"`)

	result := shell.Execute(ctx, "memo topics")
	if result.Code != 0 {
		t.Fatalf("memo topics failed: %s", result.Output)
	}
	if !strings.Contains(result.Output, "projects") || !strings.Contains(result.Output, "preferences") {
		t.Errorf("should list both topics, got: %s", result.Output)
	}
}

// ---------------------------------------------------------------------------
// memo search — 搜索
// ---------------------------------------------------------------------------

func TestMemo_用户故事_全文搜索(t *testing.T) {
	_, shell := setupMemoEnv(t)
	ctx := context.Background()

	// 写入一些内容
	shell.Execute(ctx, `memo add "讨论了向量数据库的选型"`)
	shell.Execute(ctx, `memo add --topic tech "SQLite 用于结构化存储"`)
	shell.Execute(ctx, `memo set db.engine SQLite`)

	// 搜索 SQLite
	result := shell.Execute(ctx, "memo search SQLite")
	if result.Code != 0 {
		t.Fatalf("memo search failed: %s", result.Output)
	}
	// 至少应找到 facts 中的匹配
	if !strings.Contains(result.Output, "SQLite") {
		t.Errorf("search should find SQLite, got: %s", result.Output)
	}
}

// ---------------------------------------------------------------------------
// memo summary — 概览
// ---------------------------------------------------------------------------

func TestMemo_用户故事_记忆概览(t *testing.T) {
	_, shell := setupMemoEnv(t)
	ctx := context.Background()

	// 写入一些数据
	shell.Execute(ctx, `memo add "测试日志"`)
	shell.Execute(ctx, `memo add --topic projects "测试主题"`)
	shell.Execute(ctx, `memo set test.key test-value`)

	result := shell.Execute(ctx, "memo summary")
	if result.Code != 0 {
		t.Fatalf("memo summary failed: %s", result.Output)
	}
	if !strings.Contains(result.Output, "Daily logs:") {
		t.Errorf("summary should contain 'Daily logs:', got: %s", result.Output)
	}
	if !strings.Contains(result.Output, "Topics:") {
		t.Errorf("summary should contain 'Topics:', got: %s", result.Output)
	}
	if !strings.Contains(result.Output, "Facts:") {
		t.Errorf("summary should contain 'Facts:', got: %s", result.Output)
	}
}

// ---------------------------------------------------------------------------
// memo today 空日志
// ---------------------------------------------------------------------------

func TestMemo_用户故事_今日无日志时提示(t *testing.T) {
	_, shell := setupMemoEnv(t)
	ctx := context.Background()

	result := shell.Execute(ctx, "memo today")
	if result.Code != 0 {
		t.Fatalf("memo today failed: %s", result.Output)
	}
	if !strings.Contains(result.Output, "no entries") {
		t.Errorf("expected 'no entries' hint, got: %s", result.Output)
	}
}

// ---------------------------------------------------------------------------
// memo recent — 读取最近 N 天
// ---------------------------------------------------------------------------

func TestMemo_用户故事_读取最近日志(t *testing.T) {
	_, shell := setupMemoEnv(t)
	ctx := context.Background()

	// 只写今天的
	shell.Execute(ctx, `memo add "今天的记录"`)

	result := shell.Execute(ctx, "memo recent 3")
	if result.Code != 0 {
		t.Fatalf("memo recent failed: %s", result.Output)
	}
	if !strings.Contains(result.Output, "今天的记录") {
		t.Errorf("recent should include today, got: %s", result.Output)
	}
}

// ---------------------------------------------------------------------------
// memo help
// ---------------------------------------------------------------------------

func TestMemo_用户故事_帮助信息(t *testing.T) {
	_, shell := setupMemoEnv(t)
	ctx := context.Background()

	result := shell.Execute(ctx, "memo --help")
	if result.Code != 0 {
		t.Fatalf("memo --help failed: %s", result.Output)
	}
	if !strings.Contains(result.Output, "memo") && !strings.Contains(result.Output, "add") {
		t.Errorf("help should describe commands, got: %s", result.Output)
	}
}

// ---------------------------------------------------------------------------
// memo 错误处理
// ---------------------------------------------------------------------------

func TestMemo_用户故事_未知子命令报错(t *testing.T) {
	_, shell := setupMemoEnv(t)
	ctx := context.Background()

	result := shell.Execute(ctx, "memo unknown")
	if result.Code == 0 {
		t.Error("unknown subcommand should return non-zero exit code")
	}
}

func TestMemo_用户故事_add_无内容报错(t *testing.T) {
	_, shell := setupMemoEnv(t)
	ctx := context.Background()

	result := shell.Execute(ctx, "memo add")
	if result.Code == 0 {
		t.Error("memo add without text should fail")
	}
}

func TestMemo_用户故事_set_参数不足报错(t *testing.T) {
	_, shell := setupMemoEnv(t)
	ctx := context.Background()

	result := shell.Execute(ctx, "memo set onlykey")
	if result.Code == 0 {
		t.Error("memo set with only key should fail")
	}
}

// ---------------------------------------------------------------------------
// memo session — 对话历史
// ---------------------------------------------------------------------------

func TestMemo_用户故事_读取今日对话记录(t *testing.T) {
	v, shell := setupMemoEnv(t)
	ctx := context.Background()

	// 模拟写入 session 日志（Agent.saveSessionLog 做的事）
	today := time.Now().Format("2006-01-02")
	sessPath := "/home/testbot/memory/sessions/" + today + ".md"
	sessContent := "# Sessions " + today + "\n\n" +
		"## [14:30]\n\n" +
		"**User:** 你好，帮我看看天气\n\n" +
		"**Assistant:** 今天天气不错，25度晴天。\n\n" +
		"---\n\n" +
		"## [15:00]\n\n" +
		"**User:** 帮我写封邮件\n\n" +
		"**Tools:** (1 calls)\n" +
		"- `read /tools/email`\n\n" +
		"**Assistant:** 邮件已发送。\n\n" +
		"---\n\n"
	v.Write(ctx, sessPath, strings.NewReader(sessContent))

	// memo session 应读取今日对话
	result := shell.Execute(ctx, "memo session")
	if result.Code != 0 {
		t.Fatalf("memo session failed: code=%d output=%s", result.Code, result.Output)
	}
	if !strings.Contains(result.Output, "14:30") {
		t.Errorf("should contain session timestamp, got: %s", result.Output)
	}
	if !strings.Contains(result.Output, "帮我看看天气") {
		t.Errorf("should contain user message, got: %s", result.Output)
	}
	if !strings.Contains(result.Output, "帮我写封邮件") {
		t.Errorf("should contain second session, got: %s", result.Output)
	}
}

func TestMemo_用户故事_读取指定日期对话(t *testing.T) {
	v, shell := setupMemoEnv(t)
	ctx := context.Background()

	// 写入一个历史日期的 session
	sessPath := "/home/testbot/memory/sessions/2026-01-15.md"
	v.Write(ctx, sessPath, strings.NewReader("# Sessions 2026-01-15\n\n## [10:00]\n\n**User:** 旧的对话\n\n---\n\n"))

	result := shell.Execute(ctx, "memo session 2026-01-15")
	if result.Code != 0 {
		t.Fatalf("memo session date failed: %s", result.Output)
	}
	if !strings.Contains(result.Output, "旧的对话") {
		t.Errorf("should contain old session, got: %s", result.Output)
	}
}

func TestMemo_用户故事_无对话时提示(t *testing.T) {
	_, shell := setupMemoEnv(t)
	ctx := context.Background()

	result := shell.Execute(ctx, "memo session 2020-01-01")
	if result.Code != 0 {
		t.Fatalf("memo session empty failed: %s", result.Output)
	}
	if !strings.Contains(result.Output, "no sessions") {
		t.Errorf("expected 'no sessions' hint, got: %s", result.Output)
	}
}

func TestMemo_用户故事_列出对话日期(t *testing.T) {
	v, shell := setupMemoEnv(t)
	ctx := context.Background()

	// 写入多个日期
	v.Write(ctx, "/home/testbot/memory/sessions/2026-02-15.md", strings.NewReader("# Sessions\n"))
	v.Write(ctx, "/home/testbot/memory/sessions/2026-02-16.md", strings.NewReader("# Sessions\n"))
	v.Write(ctx, "/home/testbot/memory/sessions/2026-02-17.md", strings.NewReader("# Sessions\n"))

	result := shell.Execute(ctx, "memo sessions")
	if result.Code != 0 {
		t.Fatalf("memo sessions failed: %s", result.Output)
	}
	if !strings.Contains(result.Output, "2026-02-15") || !strings.Contains(result.Output, "2026-02-17") {
		t.Errorf("should list all dates, got: %s", result.Output)
	}
	if !strings.Contains(result.Output, "3 days") {
		t.Errorf("should show count, got: %s", result.Output)
	}
}

func TestMemo_用户故事_最近N天对话(t *testing.T) {
	v, shell := setupMemoEnv(t)
	ctx := context.Background()

	// 写入今日 session
	today := time.Now().Format("2006-01-02")
	sessPath := "/home/testbot/memory/sessions/" + today + ".md"
	v.Write(ctx, sessPath, strings.NewReader("# Sessions "+today+"\n\n## [10:00]\n\n**User:** 今天的对话\n\n---\n\n"))

	result := shell.Execute(ctx, "memo session recent 3")
	if result.Code != 0 {
		t.Fatalf("memo session recent failed: %s", result.Output)
	}
	if !strings.Contains(result.Output, "今天的对话") {
		t.Errorf("recent sessions should include today, got: %s", result.Output)
	}
}

func TestMemo_用户故事_summary包含sessions统计(t *testing.T) {
	v, shell := setupMemoEnv(t)
	ctx := context.Background()

	// 写入 session 数据
	v.Write(ctx, "/home/testbot/memory/sessions/2026-02-17.md", strings.NewReader("# Sessions\n"))

	result := shell.Execute(ctx, "memo summary")
	if result.Code != 0 {
		t.Fatalf("memo summary failed: %s", result.Output)
	}
	if !strings.Contains(result.Output, "Sessions:") {
		t.Errorf("summary should contain 'Sessions:', got: %s", result.Output)
	}
}

func TestMemo_用户故事_search搜索sessions内容(t *testing.T) {
	v, shell := setupMemoEnv(t)
	ctx := context.Background()

	// 写入 session 包含特定关键词
	today := time.Now().Format("2006-01-02")
	sessPath := "/home/testbot/memory/sessions/" + today + ".md"
	v.Write(ctx, sessPath, strings.NewReader("# Sessions\n\n## [10:00]\n\n**User:** 讨论了 Kubernetes 部署方案\n\n---\n\n"))

	result := shell.Execute(ctx, "memo search Kubernetes")
	if result.Code != 0 {
		t.Fatalf("memo search sessions failed: %s", result.Output)
	}
	if !strings.Contains(result.Output, "Kubernetes") {
		t.Errorf("search should find content in sessions, got: %s", result.Output)
	}
}
