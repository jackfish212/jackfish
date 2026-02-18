package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackfish212/jackfish/cron"
	"github.com/jackfish212/jackfish/vos"
)

// makeCrontabCmd 创建 crontab 命令，注册到 /bin/crontab。
// 实现标准 crontab 命令接口：
//
//	crontab --list                  # 列出当前用户的 crontab
//	crontab --list --user <name>    # 列出指定用户的 crontab
//	crontab --append "expr cmd"     # 追加一条 crontab 记录
//	crontab --remove                # 删除当前用户的 crontab
//	crontab --run N                 # 手动执行第 N 条任务
//	echo "..." | crontab           # 从 stdin 替换 crontab
//	crontab --all                   # 列出所有来源的任务
//
// 当从 Channel 执行时，新添加的任务会自动继承 JF_CHANNEL 和 JF_TO 环境变量作为投递目标。
func makeCrontabCmd(engine *cron.Engine) func(ctx context.Context, args []string, stdin string) (string, error) {
	return func(ctx context.Context, args []string, stdin string) (string, error) {
		user := vos.Env(ctx, "USER")
		if user == "" {
			user = "default"
		}

		// 获取 channel 上下文（用于新任务的默认投递目标）
		defaultChannel := vos.Env(ctx, "JF_CHANNEL")
		defaultTo := vos.Env(ctx, "JF_TO")

		// Parse flags
		var (
			flagList   bool
			flagRemove bool
			flagAppend string
			flagUser   string
			flagRun    int
			flagAll    bool
			flagHelp   bool
		)

		for i := 0; i < len(args); i++ {
			switch args[i] {
			case "--list", "-l":
				flagList = true
			case "--remove", "-r":
				flagRemove = true
			case "--append", "-a":
				if i+1 < len(args) {
					i++
					flagAppend = args[i]
				} else {
					return "error: --append requires an argument", nil
				}
			case "--user", "-u":
				if i+1 < len(args) {
					i++
					flagUser = args[i]
				} else {
					return "error: --user requires an argument", nil
				}
			case "--run":
				if i+1 < len(args) {
					i++
					n, err := strconv.Atoi(args[i])
					if err != nil {
						return fmt.Sprintf("error: --run requires a number, got %q", args[i]), nil
					}
					flagRun = n
				} else {
					return "error: --run requires a number argument", nil
				}
			case "--all":
				flagAll = true
			case "--help", "-h":
				flagHelp = true
			}
		}

		if flagHelp {
			return crontabHelp(), nil
		}

		// Determine target user
		targetUser := user
		if flagUser != "" {
			targetUser = flagUser
		}
		source := "spool/" + targetUser

		// Handle --all: list all jobs from all sources
		if flagAll {
			return listAllJobs(engine), nil
		}

		// Handle --run: manually execute a job
		if flagRun > 0 {
			return runJobN(ctx, engine, source, flagRun)
		}

		// Handle --remove
		if flagRemove {
			engine.RemoveSource(source)
			return fmt.Sprintf("已删除 %s 的 crontab", targetUser), nil
		}

		// Handle --append
		if flagAppend != "" {
			return appendToSource(engine, source, targetUser, flagAppend, defaultChannel, defaultTo)
		}

		// Handle stdin replacement
		if stdin != "" {
			if err := engine.LoadSource(source, stdin); err != nil {
				return fmt.Sprintf("error: %v", err), nil
			}
			return fmt.Sprintf("已更新 %s 的 crontab", targetUser), nil
		}

		// Default: --list
		if flagList || len(args) == 0 {
			return listSource(engine, source, targetUser)
		}

		return crontabHelp(), nil
	}
}

func crontabHelp() string {
	return `crontab — 管理定时任务

用法:
  crontab --list                  列出当前用户的 crontab
  crontab --list --user <name>    列出指定用户的 crontab
  crontab --append "expr cmd"     追加一条 crontab 记录
  crontab --remove                删除当前用户的 crontab
  crontab --run N                 手动执行第 N 条任务
  crontab --all                   列出所有来源的任务
  echo "..." | crontab            从 stdin 替换 crontab`
}

func listSource(engine *cron.Engine, source, user string) (string, error) {
	jobs := engine.JobsBySource(source)
	if len(jobs) == 0 {
		return fmt.Sprintf("%s 的 crontab 为空", user), nil
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("%s 的 crontab (%d 条):\n", user, len(jobs)))
	for i, j := range jobs {
		sb.WriteString(fmt.Sprintf("  %d. %s\n", i+1, cron.FormatJob(j)))
	}
	return sb.String(), nil
}

func listAllJobs(engine *cron.Engine) string {
	sources := engine.Sources()
	if len(sources) == 0 {
		return "无已注册的定时任务"
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("所有定时任务 (%d 个来源):\n", len(sources)))
	for _, src := range sources {
		jobs := engine.JobsBySource(src)
		sb.WriteString(fmt.Sprintf("\n[%s] (%d 条)\n", src, len(jobs)))
		for i, j := range jobs {
			sb.WriteString(fmt.Sprintf("  %d. %s\n", i+1, cron.FormatJob(j)))
		}
	}
	return sb.String()
}

func runJobN(ctx context.Context, engine *cron.Engine, source string, n int) (string, error) {
	jobs := engine.JobsBySource(source)
	if n < 1 || n > len(jobs) {
		allJobs := engine.AllJobs()
		if n < 1 || n > len(allJobs) {
			return fmt.Sprintf("error: 任务序号 %d 超出范围 (共 %d 条)", n, len(allJobs)), nil
		}
		job := allJobs[n-1]
		if err := engine.RunJob(ctx, job); err != nil {
			return fmt.Sprintf("执行失败: %v", err), nil
		}
		return fmt.Sprintf("已执行: %s", cron.FormatJob(job)), nil
	}

	job := jobs[n-1]
	if err := engine.RunJob(ctx, job); err != nil {
		return fmt.Sprintf("执行失败: %v", err), nil
	}
	return fmt.Sprintf("已执行: %s", cron.FormatJob(job)), nil
}

func appendToSource(engine *cron.Engine, source, user, line, defaultChannel, defaultTo string) (string, error) {
	_, err := cron.ParseCrontab("validate", line)
	if err != nil {
		return fmt.Sprintf("error: 无效的 crontab 行: %v", err), nil
	}

	current := engine.SourceContent(source)

	// 如果有默认 channel 上下文，为新任务添加元数据
	// 但只在原行没有设置 channel/to 时才添加
	if defaultChannel != "" || defaultTo != "" {
		// 解析原行看是否已有 channel/to 设置
		jobs, _ := cron.ParseCrontab("validate", line)
		needsMeta := false
		if len(jobs) > 0 && jobs[0].Channel == "" && jobs[0].To == "" {
			needsMeta = true
		}

		if needsMeta {
			// 为新任务添加元数据行
			var metaParts []string
			if defaultChannel != "" {
				metaParts = append(metaParts, fmt.Sprintf("channel=%s", defaultChannel))
			}
			if defaultTo != "" {
				metaParts = append(metaParts, fmt.Sprintf("to=%s", defaultTo))
			}
			if len(metaParts) > 0 {
				metaLine := "# @job " + strings.Join(metaParts, " ")
				line = metaLine + "\n" + line
			}
		}
	}

	newContent := current + line + "\n"

	if err := engine.LoadSource(source, newContent); err != nil {
		return fmt.Sprintf("error: %v", err), nil
	}
	return fmt.Sprintf("已追加到 %s 的 crontab: %s", user, line), nil
}
