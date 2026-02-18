package cron

import (
	"fmt"
	"strings"
)

// Job represents a single cron job.
type Job struct {
	ID       string   // unique identifier, e.g., "cron.d/daily-report:1"
	UUID     string   // stable unique identifier, persists across file edits
	Schedule Schedule // parsed cron expression
	Command  string   // shell command to execute
	Source   string   // source file path, e.g., "cron.d/daily-report"
	Line     int      // line number in source (1-based)
	User     string   // user/agent to execute as (optional)

	// 投递目标
	Channel string // 渠道类型，如 "feishu"
	To      string // 聊天 ID，如 "oc_xxx"
}

// JobMetadata holds the parsed metadata from a # @job comment.
type JobMetadata struct {
	UUID    string
	Channel string
	To      string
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
// 支持以下环境变量行，为后续 Job 设置投递目标：
//
//	CHANNEL=feishu    # 设置渠道类型
//	TO=oc_xxx         # 设置聊天 ID
//	*/5 * * * * echo hello
//
// 支持 # @job 元数据注释：
//
//	# @job uuid=abc123 channel=feishu to=oc_xxx
//	0 9 * * * echo "good morning"
//
// The source parameter is used to set the Source field and generate Job IDs.
func ParseCrontab(source, content string) ([]Job, error) {
	var jobs []Job
	lines := strings.Split(content, "\n")

	// 当前作用域的投递目标，由 CHANNEL=xxx 和 TO=xxx 行设置
	channel := ""
	to := ""

	// 待绑定的 @job 元数据（来自上一行注释）
	pendingMeta := JobMetadata{}
	hasPendingMeta := false

	for i, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			// 空行清除待绑定的元数据
			hasPendingMeta = false
			pendingMeta = JobMetadata{}
			continue
		}

		// 检查是否是 # @job 元数据注释
		if meta, ok := parseJobMetadata(line); ok {
			pendingMeta = meta
			hasPendingMeta = true
			continue
		}

		if line[0] == '#' {
			// 普通注释，跳过但不清除待绑定元数据（允许普通注释在 @job 和 job 之间）
			continue
		}

		// 解析环境变量行：CHANNEL=xxx 或 TO=xxx
		if k, v, ok := parseEnvLine(line); ok {
			switch k {
			case "CHANNEL":
				channel = v
			case "TO":
				to = v
			}
			continue
		}

		job, err := parseCrontabLine(source, i+1, line)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}

		// 应用环境变量设置的投递目标
		job.Channel = channel
		job.To = to

		// 应用 @job 元数据（优先级高于环境变量）
		if hasPendingMeta {
			if pendingMeta.UUID != "" {
				job.UUID = pendingMeta.UUID
			}
			if pendingMeta.Channel != "" {
				job.Channel = pendingMeta.Channel
			}
			if pendingMeta.To != "" {
				job.To = pendingMeta.To
			}
			hasPendingMeta = false
			pendingMeta = JobMetadata{}
		}

		// 如果没有 UUID，自动生成一个
		if job.UUID == "" {
			job.UUID = generateUUID()
		}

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

// FormatJobFull formats a Job including the CHANNEL and TO directives if set.
func FormatJobFull(j Job) string {
	var directives []string
	if j.Channel != "" {
		directives = append(directives, fmt.Sprintf("CHANNEL=%s", j.Channel))
	}
	if j.To != "" {
		directives = append(directives, fmt.Sprintf("TO=%s", j.To))
	}
	if len(directives) > 0 {
		return strings.Join(directives, "\n") + "\n" + FormatJob(j)
	}
	return FormatJob(j)
}

// parseJobMetadata parses a # @job comment line into JobMetadata.
// Format: # @job uuid=abc123 channel=feishu to=oc_xxx
// Returns the metadata and true if the line is a valid @job comment.
func parseJobMetadata(line string) (JobMetadata, bool) {
	// Remove leading # and whitespace
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "#") {
		return JobMetadata{}, false
	}
	line = strings.TrimSpace(line[1:])

	// Check for @job prefix
	if !strings.HasPrefix(line, "@job") {
		return JobMetadata{}, false
	}
	line = strings.TrimSpace(line[4:]) // skip "@job"

	var meta JobMetadata

	// Parse key=value pairs
	for line != "" {
		// Skip leading whitespace
		line = strings.TrimSpace(line)
		if line == "" {
			break
		}

		// Find the key
		eqIdx := strings.IndexByte(line, '=')
		if eqIdx < 0 {
			break
		}
		key := line[:eqIdx]
		line = line[eqIdx+1:]

		// Parse the value (may be quoted)
		var value string
		if len(line) > 0 && line[0] == '"' {
			// Quoted value
			endQuote := strings.IndexByte(line[1:], '"')
			if endQuote < 0 {
				break
			}
			value = line[1 : 1+endQuote]
			line = line[1+endQuote+1:]
		} else {
			// Unquoted value - ends at whitespace
			spaceIdx := strings.IndexByte(line, ' ')
			if spaceIdx < 0 {
				value = line
				line = ""
			} else {
				value = line[:spaceIdx]
				line = line[spaceIdx:]
			}
		}

		// Assign to metadata
		switch key {
		case "uuid":
			meta.UUID = value
		case "channel":
			meta.Channel = value
		case "to":
			meta.To = value
		}
	}

	return meta, true
}

// formatJobMetadata formats job metadata as a # @job comment line.
// Only non-empty fields are included.
func formatJobMetadata(j Job) string {
	var parts []string
	if j.UUID != "" {
		parts = append(parts, fmt.Sprintf("uuid=%s", j.UUID))
	}
	if j.Channel != "" {
		parts = append(parts, fmt.Sprintf("channel=%s", j.Channel))
	}
	if j.To != "" {
		parts = append(parts, fmt.Sprintf("to=%s", j.To))
	}
	if len(parts) == 0 {
		return ""
	}
	return "# @job " + strings.Join(parts, " ")
}

// FormatJobWithMetadata formats a Job with its metadata as a # @job comment.
// The output includes the metadata comment line followed by the job line.
func FormatJobWithMetadata(j Job) string {
	var lines []string
	if meta := formatJobMetadata(j); meta != "" {
		lines = append(lines, meta)
	}
	lines = append(lines, FormatJob(j))
	return strings.Join(lines, "\n")
}
