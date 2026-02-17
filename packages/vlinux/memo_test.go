package vlinux

import (
	"context"
	"strings"
	"testing"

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
