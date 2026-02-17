package main

import (
	"context"
	"fmt"
	"strconv"

	"github.com/jackfish212/jackfish/cron"
)

// makeCronlogCmd 创建 cronlog 命令，注册到 /bin/cronlog。
// 显示最近的 cron 执行日志。
//
//	cronlog       # 显示最近 20 条
//	cronlog 50    # 显示最近 50 条
func makeCronlogCmd(engine *cron.Engine) func(ctx context.Context, args []string, stdin string) (string, error) {
	return func(ctx context.Context, args []string, stdin string) (string, error) {
		n := 20
		if len(args) > 0 {
			if parsed, err := strconv.Atoi(args[0]); err == nil && parsed > 0 {
				n = parsed
			}
		}

		logs := engine.RecentLogs(n)
		if len(logs) == 0 {
			return "无执行日志", nil
		}

		result := fmt.Sprintf("最近 %d 条执行日志:\n", len(logs))
		for _, entry := range logs {
			result += entry.String() + "\n"
		}
		return result, nil
	}
}
