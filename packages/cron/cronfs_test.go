package cron

import (
	"bytes"
	"context"
	"io"
	"testing"

	"github.com/jackfish212/jackfish/vos/types"
)

func TestCronFS_写文件注册任务(t *testing.T) {
	engine := NewEngine(func(ctx context.Context, job Job) error {
		return nil
	})
	fs := NewCronFS(engine, "cron.d")
	ctx := context.Background()

	// 写入一个 crontab 文件
	content := "0 9 * * * /bin/report\n0 * * * * /bin/check"
	err := fs.Write(ctx, "daily", bytes.NewReader([]byte(content)))
	if err != nil {
		t.Fatal(err)
	}

	// 验证引擎中已注册
	jobs := engine.JobsBySource("cron.d/daily")
	if len(jobs) != 2 {
		t.Fatalf("expected 2 jobs, got %d", len(jobs))
	}
}

func TestCronFS_读文件返回crontab内容(t *testing.T) {
	engine := NewEngine(func(ctx context.Context, job Job) error {
		return nil
	})
	fs := NewCronFS(engine, "cron.d")
	ctx := context.Background()

	// 写入
	fs.Write(ctx, "daily", bytes.NewReader([]byte("0 9 * * * /bin/report")))

	// 读取
	file, err := fs.Open(ctx, "daily")
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(file)
	if err != nil {
		t.Fatal(err)
	}
	file.Close()

	content := string(data)
	if content == "" {
		t.Error("expected non-empty content")
	}
}

func TestCronFS_删除文件反注册任务(t *testing.T) {
	engine := NewEngine(func(ctx context.Context, job Job) error {
		return nil
	})
	fs := NewCronFS(engine, "cron.d")
	ctx := context.Background()

	// 写入
	fs.Write(ctx, "daily", bytes.NewReader([]byte("0 9 * * * /bin/report")))

	// 删除
	err := fs.Remove(ctx, "daily")
	if err != nil {
		t.Fatal(err)
	}

	// 验证已清除
	jobs := engine.AllJobs()
	if len(jobs) != 0 {
		t.Fatalf("expected 0 jobs after remove, got %d", len(jobs))
	}
}

func TestCronFS_列出目录(t *testing.T) {
	engine := NewEngine(func(ctx context.Context, job Job) error {
		return nil
	})
	fs := NewCronFS(engine, "cron.d")
	ctx := context.Background()

	fs.Write(ctx, "report", bytes.NewReader([]byte("0 9 * * * /bin/report")))
	fs.Write(ctx, "health", bytes.NewReader([]byte("0 * * * * /bin/health")))

	entries, err := fs.List(ctx, "", types.ListOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(entries))
	}

	names := make(map[string]bool)
	for _, e := range entries {
		names[e.Name] = true
	}
	if !names["report"] || !names["health"] {
		t.Errorf("expected report and health, got %v", names)
	}
}

func TestCronFS_Stat根目录是目录(t *testing.T) {
	engine := NewEngine(func(ctx context.Context, job Job) error {
		return nil
	})
	fs := NewCronFS(engine, "cron.d")
	ctx := context.Background()

	entry, err := fs.Stat(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if !entry.IsDir {
		t.Error("root should be a directory")
	}
}

func TestCronFS_Stat文件(t *testing.T) {
	engine := NewEngine(func(ctx context.Context, job Job) error {
		return nil
	})
	fs := NewCronFS(engine, "cron.d")
	ctx := context.Background()

	fs.Write(ctx, "daily", bytes.NewReader([]byte("0 9 * * * /bin/report")))

	entry, err := fs.Stat(ctx, "daily")
	if err != nil {
		t.Fatal(err)
	}
	if entry.IsDir {
		t.Error("file should not be a directory")
	}
	if entry.Name != "daily" {
		t.Errorf("Name = %q, want daily", entry.Name)
	}
}

func TestCronFS_Stat不存在的文件(t *testing.T) {
	engine := NewEngine(func(ctx context.Context, job Job) error {
		return nil
	})
	fs := NewCronFS(engine, "cron.d")
	ctx := context.Background()

	_, err := fs.Stat(ctx, "nonexistent")
	if err == nil {
		t.Error("expected error for nonexistent file")
	}
}

func TestCronFS_写空内容等同删除(t *testing.T) {
	engine := NewEngine(func(ctx context.Context, job Job) error {
		return nil
	})
	fs := NewCronFS(engine, "cron.d")
	ctx := context.Background()

	// 写入
	fs.Write(ctx, "daily", bytes.NewReader([]byte("0 9 * * * /bin/report")))

	// 写空内容
	fs.Write(ctx, "daily", bytes.NewReader([]byte("")))

	jobs := engine.AllJobs()
	if len(jobs) != 0 {
		t.Fatalf("expected 0 jobs after empty write, got %d", len(jobs))
	}
}

func TestCronFS_Rename重命名(t *testing.T) {
	engine := NewEngine(func(ctx context.Context, job Job) error {
		return nil
	})
	fs := NewCronFS(engine, "cron.d")
	ctx := context.Background()

	fs.Write(ctx, "old-name", bytes.NewReader([]byte("0 9 * * * /bin/report")))

	err := fs.Rename(ctx, "old-name", "new-name")
	if err != nil {
		t.Fatal(err)
	}

	// 旧名称应该不存在了
	oldJobs := engine.JobsBySource("cron.d/old-name")
	if len(oldJobs) != 0 {
		t.Error("old source should be empty after rename")
	}

	// 新名称应该有 jobs
	newJobs := engine.JobsBySource("cron.d/new-name")
	if len(newJobs) != 1 {
		t.Fatalf("expected 1 job under new name, got %d", len(newJobs))
	}
}

func TestCronLogProvider_读取日志(t *testing.T) {
	engine := NewEngine(func(ctx context.Context, job Job) error {
		return nil
	})

	// 执行一个任务生成日志
	engine.LoadSource("src", "0 9 * * * /bin/cmd")
	jobs := engine.JobsBySource("src")
	engine.RunJob(context.Background(), jobs[0])

	// 读取日志
	logProvider := NewCronLogProvider(engine)
	ctx := context.Background()

	file, err := logProvider.Open(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(file)
	if err != nil {
		t.Fatal(err)
	}
	file.Close()

	if len(data) == 0 {
		t.Error("expected non-empty log content")
	}
}
