package cron

import (
	"fmt"
	"strings"
)

// Job represents a single cron job.
type Job struct {
	ID       string   // unique identifier, e.g., "cron.d/daily-report:1"
	Schedule Schedule // parsed cron expression
	Command  string   // shell command to execute
	Source   string   // source file path, e.g., "cron.d/daily-report"
	Line     int      // line number in source (1-based)
	User     string   // user/agent to execute as (optional)

	// ChannelKey 指定执行结果投递的目标聊天，如 "feishu:oc_xxx"。
	// 为空时不主动投递，仅记录日志。
	ChannelKey string
}

// ParseCrontab parses crontab-format text and returns a list of Jobs.
// Each non-empty, non-comment line is parsed as:
//
//	minute hour day_of_month month day_of_week command
//
// or:
//
//	@special command
//
// 支持 CHANNEL=xxx 环境变量行，为后续 Job 设置 ChannelKey：
//
//	CHANNEL=feishu:oc_xxx
//	*/5 * * * * echo hello
//
// The source parameter is used to set the Source field and generate Job IDs.
func ParseCrontab(source, content string) ([]Job, error) {
	var jobs []Job
	lines := strings.Split(content, "\n")

	// 当前作用域的 channelKey，由 CHANNEL=xxx 行设置
	channelKey := ""

	for i, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}

		// 解析环境变量行：CHANNEL=xxx
		if k, v, ok := parseEnvLine(line); ok {
			if k == "CHANNEL" {
				channelKey = v
			}
			continue
		}

		job, err := parseCrontabLine(source, i+1, line)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}
		job.ChannelKey = channelKey
		jobs = append(jobs, job)
	}

	return jobs, nil
}

// parseEnvLine 尝试解析 KEY=VALUE 格式的环境变量行。
// 仅识别全大写字母+下划线的 key。
func parseEnvLine(line string) (key, value string, ok bool) {
	idx := strings.IndexByte(line, '=')
	if idx <= 0 {
		return "", "", false
	}
	key = line[:idx]
	// key 必须全为大写字母或下划线
	for _, c := range key {
		if !((c >= 'A' && c <= 'Z') || c == '_') {
			return "", "", false
		}
	}
	value = strings.TrimSpace(line[idx+1:])
	return key, value, true
}

// parseCrontabLine parses a single crontab line into a Job.
func parseCrontabLine(source string, lineNum int, line string) (Job, error) {
	var schedExpr string
	var command string

	if line[0] == '@' {
		// Special schedule: @daily command args...
		idx := strings.IndexByte(line, ' ')
		if idx < 0 {
			idx = strings.IndexByte(line, '\t')
		}
		if idx < 0 {
			return Job{}, fmt.Errorf("missing command after %s", line)
		}
		schedExpr = line[:idx]
		command = strings.TrimSpace(line[idx+1:])
	} else {
		// Standard: min hour dom month dow command args...
		fields := strings.Fields(line)
		if len(fields) < 6 {
			return Job{}, fmt.Errorf("expected at least 6 fields (5 schedule + command), got %d", len(fields))
		}
		schedExpr = strings.Join(fields[:5], " ")
		// Reconstruct command from original line to preserve spacing
		remainder := line
		for i := 0; i < 5; i++ {
			remainder = strings.TrimSpace(remainder)
			remainder = strings.TrimPrefix(remainder, fields[i])
		}
		command = strings.TrimSpace(remainder)
	}

	sched, err := ParseSchedule(schedExpr)
	if err != nil {
		return Job{}, fmt.Errorf("schedule %q: %w", schedExpr, err)
	}

	return Job{
		ID:       fmt.Sprintf("%s:%d", source, lineNum),
		Schedule: sched,
		Command:  command,
		Source:   source,
		Line:     lineNum,
	}, nil
}

// FormatJob formats a Job back into a crontab line.
func FormatJob(j Job) string {
	return fmt.Sprintf("%s %s", j.Schedule.Raw, j.Command)
}

// FormatJobFull formats a Job including the CHANNEL directive if set.
func FormatJobFull(j Job) string {
	if j.ChannelKey != "" {
		return fmt.Sprintf("CHANNEL=%s\n%s %s", j.ChannelKey, j.Schedule.Raw, j.Command)
	}
	return FormatJob(j)
}
