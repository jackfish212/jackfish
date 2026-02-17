package main

import (
	"context"
	"log/slog"

	"github.com/jackfish212/jackfish/cron"
	vos "github.com/jackfish212/jackfish/vos"
	"github.com/jackfish212/jackfish/vos/mounts"
)

// initCron 初始化 Cron 引擎并挂载到 VOS
// 挂载路径遵循 Linux cron 标准：
//   - /etc/cron.d/           drop-in crontab 文件
//   - /var/spool/cron/       per-agent crontab
//   - /var/log/cron          执行日志（只读）
//   - /bin/crontab           管理命令（注册到 rootFS 的 bin/crontab）
func initCron(v *vos.VirtualOS, rootFS *mounts.MemFS) (*cron.Engine, error) {
	slog.Info("初始化 Cron 引擎...")

	// 创建 Engine，executor 通过 VOS Shell 执行命令
	engine := cron.NewEngine(func(ctx context.Context, job cron.Job) error {
		user := job.User
		if user == "" {
			user = "cron"
		}
		shell := v.Shell(user)
		result := shell.Execute(ctx, job.Command)
		if result.Code != 0 {
			return &cron.ExecError{
				Code:   result.Code,
				Output: result.Output,
			}
		}
		slog.Debug("cron job output", "job", job.ID, "output", result.Output)
		return nil
	})

	// 挂载 /etc/cron.d — drop-in crontab 文件目录
	cronDropIn := cron.NewCronFS(engine, "cron.d")
	if err := v.Mount("/etc/cron.d", cronDropIn); err != nil {
		return nil, err
	}
	slog.Debug("mounted /etc/cron.d")

	// 挂载 /var/spool/cron — per-agent crontab 目录
	cronSpool := cron.NewCronFS(engine, "spool")
	if err := v.Mount("/var/spool/cron", cronSpool); err != nil {
		return nil, err
	}
	slog.Debug("mounted /var/spool/cron")

	// 挂载 /var/log/cron — 执行日志（只读）
	cronLog := cron.NewCronLogProvider(engine)
	if err := v.Mount("/var/log/cron", cronLog); err != nil {
		return nil, err
	}
	slog.Debug("mounted /var/log/cron")

	// 注册 /bin/crontab 命令到 rootFS
	// rootFS 挂载在 /，所以 bin/crontab 对应 VOS 路径 /bin/crontab
	// PATH 已包含 /bin（在 initVOS 中设置）
	rootFS.RegisterFunc("bin/crontab", cron.CrontabCmd(engine), mounts.FuncMeta{
		Description: "管理定时任务",
		Usage:       "crontab [--list|--append LINE|--remove|--run N|--all] [--user NAME]",
	})
	slog.Debug("registered /bin/crontab command")

	slog.Info("Cron 引擎初始化完成")
	return engine, nil
}
