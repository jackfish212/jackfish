package cron

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestEngine_LoadSource_注册和查询任务(t *testing.T) {
	engine := NewEngine(func(ctx context.Context, job Job) error {
		return nil
	})

	content := `# 每天 9 点生成日报
0 9 * * * /bin/generate-report
# 每小时健康检查
0 * * * * /bin/health-check
`
	if err := engine.LoadSource("cron.d/daily", content); err != nil {
		t.Fatal(err)
	}

	jobs := engine.JobsBySource("cron.d/daily")
	if len(jobs) != 2 {
		t.Fatalf("expected 2 jobs, got %d", len(jobs))
	}

	if jobs[0].Command != "/bin/generate-report" {
		t.Errorf("job[0].Command = %q, want /bin/generate-report", jobs[0].Command)
	}
	if jobs[1].Command != "/bin/health-check" {
		t.Errorf("job[1].Command = %q, want /bin/health-check", jobs[1].Command)
	}
}

func TestEngine_LoadSource_替换已有来源(t *testing.T) {
	engine := NewEngine(func(ctx context.Context, job Job) error {
		return nil
	})

	engine.LoadSource("src", "0 9 * * * /bin/old-cmd")
	engine.LoadSource("src", "0 10 * * * /bin/new-cmd")

	jobs := engine.JobsBySource("src")
	if len(jobs) != 1 {
		t.Fatalf("expected 1 job after replace, got %d", len(jobs))
	}
	if jobs[0].Command != "/bin/new-cmd" {
		t.Errorf("Command = %q, want /bin/new-cmd", jobs[0].Command)
	}
}

func TestEngine_RemoveSource_删除任务(t *testing.T) {
	engine := NewEngine(func(ctx context.Context, job Job) error {
		return nil
	})

	engine.LoadSource("src", "0 9 * * * /bin/cmd")
	engine.RemoveSource("src")

	jobs := engine.AllJobs()
	if len(jobs) != 0 {
		t.Fatalf("expected 0 jobs after remove, got %d", len(jobs))
	}
}

func TestEngine_LoadSource_空内容等同删除(t *testing.T) {
	engine := NewEngine(func(ctx context.Context, job Job) error {
		return nil
	})

	engine.LoadSource("src", "0 9 * * * /bin/cmd")
	engine.LoadSource("src", "")

	jobs := engine.AllJobs()
	if len(jobs) != 0 {
		t.Fatalf("expected 0 jobs after empty load, got %d", len(jobs))
	}
}

func TestEngine_SourceContent_还原crontab文本(t *testing.T) {
	engine := NewEngine(func(ctx context.Context, job Job) error {
		return nil
	})

	engine.LoadSource("src", "0 9 * * * /bin/report\n0 * * * * /bin/check")

	content := engine.SourceContent("src")
	if content == "" {
		t.Fatal("expected non-empty content")
	}

	// 重新解析应该得到相同的 jobs
	jobs, err := ParseCrontab("verify", content)
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 2 {
		t.Fatalf("round-trip: expected 2 jobs, got %d", len(jobs))
	}
}

func TestEngine_Sources_按字母排序(t *testing.T) {
	engine := NewEngine(func(ctx context.Context, job Job) error {
		return nil
	})

	engine.LoadSource("c-source", "0 * * * * /bin/c")
	engine.LoadSource("a-source", "0 * * * * /bin/a")
	engine.LoadSource("b-source", "0 * * * * /bin/b")

	sources := engine.Sources()
	expected := []string{"a-source", "b-source", "c-source"}
	if len(sources) != len(expected) {
		t.Fatalf("got %v, want %v", sources, expected)
	}
	for i, s := range sources {
		if s != expected[i] {
			t.Errorf("sources[%d] = %q, want %q", i, s, expected[i])
		}
	}
}

func TestEngine_SourcesByPrefix(t *testing.T) {
	engine := NewEngine(func(ctx context.Context, job Job) error {
		return nil
	})

	engine.LoadSource("cron.d/report", "0 9 * * * /bin/report")
	engine.LoadSource("cron.d/health", "0 * * * * /bin/health")
	engine.LoadSource("spool/agent1", "30 18 * * * /bin/reminder")

	cronDSources := engine.SourcesByPrefix("cron.d/")
	if len(cronDSources) != 2 {
		t.Fatalf("expected 2 cron.d sources, got %d", len(cronDSources))
	}

	spoolSources := engine.SourcesByPrefix("spool/")
	if len(spoolSources) != 1 {
		t.Fatalf("expected 1 spool source, got %d", len(spoolSources))
	}
}

func TestEngine_RunJob_手动执行(t *testing.T) {
	var executed bool
	var mu sync.Mutex

	engine := NewEngine(func(ctx context.Context, job Job) error {
		mu.Lock()
		executed = true
		mu.Unlock()
		return nil
	})

	engine.LoadSource("src", "0 9 * * * /bin/cmd")
	jobs := engine.JobsBySource("src")
	if len(jobs) == 0 {
		t.Fatal("no jobs")
	}

	if err := engine.RunJob(context.Background(), jobs[0]); err != nil {
		t.Fatal(err)
	}

	mu.Lock()
	if !executed {
		t.Error("job was not executed")
	}
	mu.Unlock()
}

func TestEngine_RecentLogs_记录执行日志(t *testing.T) {
	engine := NewEngine(func(ctx context.Context, job Job) error {
		return nil
	})

	engine.LoadSource("src", "0 9 * * * /bin/cmd")
	jobs := engine.JobsBySource("src")
	engine.RunJob(context.Background(), jobs[0])

	logs := engine.RecentLogs(10)
	if len(logs) != 1 {
		t.Fatalf("expected 1 log entry, got %d", len(logs))
	}
	if logs[0].Err != nil {
		t.Errorf("expected no error, got %v", logs[0].Err)
	}
}

func TestEngine_StartStop_启动和停止(t *testing.T) {
	engine := NewEngine(func(ctx context.Context, job Job) error {
		return nil
	})

	ctx := context.Background()
	engine.Start(ctx)

	// 给调度循环一点时间启动
	time.Sleep(100 * time.Millisecond)

	engine.Stop()
	// Stop 应该正常返回，不死锁
}
