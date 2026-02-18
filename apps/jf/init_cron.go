package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"

	"github.com/jackfish212/jackfish/bus"
	"github.com/jackfish212/jackfish/cron"
	vos "github.com/jackfish212/jackfish/vos"
	"github.com/jackfish212/jackfish/vos/mounts"
)

// cron 约定路径（遵循 Linux cron 标准）
const (
	cronDropInDir = "/etc/cron.d"
	cronSpoolDir  = "/var/spool/cron"
)

// initCron 初始化 Cron 引擎。
//
// 与传统 Linux cron 类似：
//   - 从 /etc/cron.d/ 和 /var/spool/cron/ 加载已有的 crontab 文件
//   - 注册 /bin/crontab 和 /bin/cronlog 命令
//
// cron 包本身不依赖 VOS，所有文件系统交互由本函数（应用层）完成。
func initCron(v *vos.VirtualOS, msgBus *bus.MessageBus, rootFS *mounts.MemFS) (*cron.Engine, error) {
	slog.Info("初始化 Cron 引擎...")

	// 创建 Engine，executor 通过 VOS Shell 执行命令
	// 若 Job 设置了 Channel + To，执行结果会通过 MessageBus 推送到对应聊天
	engine := cron.NewEngine(func(ctx context.Context, job cron.Job) error {
		user := job.User
		if user == "" {
			user = "cron"
		}
		shell := v.Shell(user)
		result := shell.Execute(ctx, job.Command)
		if result.Code != 0 {
			if job.Channel != "" && job.To != "" {
				msgBus.PublishOutbound(bus.OutboundMessage{
					Channel: job.Channel,
					ChatID:  job.To,
					Content: fmt.Sprintf("[cron] %s\n错误 (exit %d): %s", job.Command, result.Code, result.Output),
				})
				slog.Info("cron job error sent to channel", "job", job.ID, "channel", job.Channel, "chat_id", job.To)
			}
			return &cron.ExecError{
				Code:   result.Code,
				Output: result.Output,
			}
		}

		if job.Channel != "" && job.To != "" && result.Output != "" {
			msgBus.PublishOutbound(bus.OutboundMessage{
				Channel: job.Channel,
				ChatID:  job.To,
				Content: result.Output,
			})
			slog.Info("cron job output sent to channel", "job", job.ID, "channel", job.Channel, "chat_id", job.To)
		}

		slog.Debug("cron job output", "job", job.ID, "output", result.Output)
		return nil
	})

	// 设置回调：当 crontab 变更时同步到 VOS
	engine.SetOnChange(func(source, content string) {
		ctx := context.Background()
		syncSourceToVOS(ctx, v, source, content)
	})

	// 从 VOS 约定路径加载已有 crontab 文件
	ctx := context.Background()
	loadCrontabDir(ctx, v, engine, cronDropInDir, "cron.d")
	loadCrontabDir(ctx, v, engine, cronSpoolDir, "spool")

	// 注册 /bin/crontab 命令
	rootFS.AddFunc("bin/crontab", makeCrontabCmd(engine), mounts.FuncMeta{
		Description: "管理定时任务",
		Usage:       "crontab [--list|--append LINE|--remove|--run N|--all] [--user NAME]",
	})
	slog.Debug("registered /bin/crontab command")

	// 注册 /bin/cronlog 命令
	rootFS.AddFunc("bin/cronlog", makeCronlogCmd(engine), mounts.FuncMeta{
		Description: "查看定时任务执行日志",
		Usage:       "cronlog [N]",
	})
	slog.Debug("registered /bin/cronlog command")

	slog.Info("Cron 引擎初始化完成")
	return engine, nil
}

// syncSourceToVOS 将 cron source 的变更同步到 VOS 文件系统。
// source 格式: "spool/<user>" 或 "cron.d/<file>"
func syncSourceToVOS(ctx context.Context, v *vos.VirtualOS, source, content string) {
	parts := strings.SplitN(source, "/", 2)
	if len(parts) != 2 {
		slog.Warn("cron sync: invalid source format", "source", source)
		return
	}
	prefix, name := parts[0], parts[1]

	var targetPath string
	switch prefix {
	case "spool":
		targetPath = cronSpoolDir + "/" + name
	case "cron.d":
		targetPath = cronDropInDir + "/" + name
	default:
		slog.Warn("cron sync: unknown source prefix", "source", source)
		return
	}

	if content == "" {
		if err := v.Remove(ctx, targetPath); err != nil {
			slog.Debug("cron sync: file removed or not found", "path", targetPath)
		} else {
			slog.Info("cron sync: removed file", "path", targetPath)
		}
		return
	}

	if err := v.Write(ctx, targetPath, strings.NewReader(content)); err != nil {
		slog.Error("cron sync: failed to write file", "path", targetPath, "error", err)
	} else {
		slog.Info("cron sync: wrote file", "path", targetPath)
	}
}

// loadCrontabDir 扫描 VOS 目录，将每个文件作为 crontab source 加载到 engine。
// vosDir: VOS 路径，如 "/etc/cron.d"
// prefix: engine source 前缀，如 "cron.d"
func loadCrontabDir(ctx context.Context, v *vos.VirtualOS, engine *cron.Engine, vosDir, prefix string) {
	entries, err := v.List(ctx, vosDir, vos.ListOpts{})
	if err != nil {
		slog.Debug("cron: directory not found or empty, skipping", "path", vosDir, "error", err)
		return
	}

	loaded := 0
	for _, e := range entries {
		if e.IsDir {
			continue
		}
		content := readVOSFile(ctx, v, vosDir+"/"+e.Name)
		if content == "" {
			continue
		}
		source := prefix + "/" + e.Name
		if err := engine.LoadSource(source, content); err != nil {
			slog.Warn("cron: failed to load source", "source", source, "error", err)
			continue
		}
		loaded++
	}

	if loaded > 0 {
		slog.Info("cron: loaded crontab files", "path", vosDir, "count", loaded)
	}
}

// readVOSFile 从 VOS 读取文件内容，出错返回空字符串。
func readVOSFile(ctx context.Context, v *vos.VirtualOS, path string) string {
	f, err := v.Open(ctx, path)
	if err != nil {
		return ""
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}
