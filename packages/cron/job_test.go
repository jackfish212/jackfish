package cron

import (
	"strings"
	"testing"
)

func TestParseJobMetadata_格式解析(t *testing.T) {
	tests := []struct {
		name     string
		line     string
		wantMeta JobMetadata
		wantOk   bool
	}{
		{
			name:     "完整元数据",
			line:     "# @job uuid=abc123 channel=feishu to=oc_xxx",
			wantMeta: JobMetadata{UUID: "abc123", Channel: "feishu", To: "oc_xxx"},
			wantOk:   true,
		},
		{
			name:     "只有UUID",
			line:     "# @job uuid=def456",
			wantMeta: JobMetadata{UUID: "def456"},
			wantOk:   true,
		},
		{
			name:     "UUID和Channel",
			line:     "# @job uuid=xyz789 channel=slack",
			wantMeta: JobMetadata{UUID: "xyz789", Channel: "slack"},
			wantOk:   true,
		},
		{
			name:     "带引号的值",
			line:     `# @job uuid="abc123" channel="feishu" to="oc_xxx"`,
			wantMeta: JobMetadata{UUID: "abc123", Channel: "feishu", To: "oc_xxx"},
			wantOk:   true,
		},
		{
			name:     "多余空格",
			line:     "#  @job   uuid=abc123   channel=feishu  ",
			wantMeta: JobMetadata{UUID: "abc123", Channel: "feishu"},
			wantOk:   true,
		},
		{
			name:     "普通注释",
			line:     "# 这是一个普通注释",
			wantMeta: JobMetadata{},
			wantOk:   false,
		},
		{
			name:     "空行",
			line:     "",
			wantMeta: JobMetadata{},
			wantOk:   false,
		},
		{
			name:     "不是注释",
			line:     "0 9 * * * echo hello",
			wantMeta: JobMetadata{},
			wantOk:   false,
		},
		{
			name:     "@job前缀缺少",
			line:     "# uuid=abc123",
			wantMeta: JobMetadata{},
			wantOk:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			meta, ok := parseJobMetadata(tt.line)
			if ok != tt.wantOk {
				t.Errorf("parseJobMetadata(%q) ok = %v, want %v", tt.line, ok, tt.wantOk)
			}
			if ok && meta != tt.wantMeta {
				t.Errorf("parseJobMetadata(%q) = %+v, want %+v", tt.line, meta, tt.wantMeta)
			}
		})
	}
}

func TestFormatJobMetadata_格式化(t *testing.T) {
	tests := []struct {
		name string
		job  Job
		want string
	}{
		{
			name: "完整元数据",
			job:  Job{UUID: "abc123", Channel: "feishu", To: "oc_xxx"},
			want: "# @job uuid=abc123 channel=feishu to=oc_xxx",
		},
		{
			name: "只有UUID",
			job:  Job{UUID: "def456"},
			want: "# @job uuid=def456",
		},
		{
			name: "UUID和Channel",
			job:  Job{UUID: "xyz789", Channel: "slack"},
			want: "# @job uuid=xyz789 channel=slack",
		},
		{
			name: "无元数据",
			job:  Job{},
			want: "",
		},
		{
			name: "只有Channel和To",
			job:  Job{Channel: "feishu", To: "oc_xxx"},
			want: "# @job channel=feishu to=oc_xxx",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := formatJobMetadata(tt.job)
			if got != tt.want {
				t.Errorf("formatJobMetadata(%+v) = %q, want %q", tt.job, got, tt.want)
			}
		})
	}
}

func TestFormatJobWithMetadata_完整输出(t *testing.T) {
	sched, _ := ParseSchedule("0 9 * * *")
	job := Job{
		UUID:     "abc123",
		Schedule: sched,
		Command:  "echo hello",
		Channel:  "feishu",
		To:       "oc_xxx",
	}

	got := FormatJobWithMetadata(job)
	expected := "# @job uuid=abc123 channel=feishu to=oc_xxx\n0 9 * * * echo hello"
	if got != expected {
		t.Errorf("FormatJobWithMetadata() = %q, want %q", got, expected)
	}
}

func TestParseCrontab_WithMetadata(t *testing.T) {
	content := `# @job uuid=morning channel=feishu to=oc_morning
0 9 * * * echo "good morning"

# @job uuid=evening
30 18 * * * echo "good evening"

15 12 * * * echo "noon"
`

	jobs, err := ParseCrontab("test", content)
	if err != nil {
		t.Fatal(err)
	}

	if len(jobs) != 3 {
		t.Fatalf("expected 3 jobs, got %d", len(jobs))
	}

	// Job 1: 有完整元数据
	if jobs[0].UUID != "morning" {
		t.Errorf("job[0].UUID = %q, want morning", jobs[0].UUID)
	}
	if jobs[0].Channel != "feishu" {
		t.Errorf("job[0].Channel = %q, want feishu", jobs[0].Channel)
	}
	if jobs[0].To != "oc_morning" {
		t.Errorf("job[0].To = %q, want oc_morning", jobs[0].To)
	}
	if jobs[0].Command != `echo "good morning"` {
		t.Errorf("job[0].Command = %q, want echo \"good morning\"", jobs[0].Command)
	}

	// Job 2: 只有 UUID
	if jobs[1].UUID != "evening" {
		t.Errorf("job[1].UUID = %q, want evening", jobs[1].UUID)
	}
	if jobs[1].Channel != "" {
		t.Errorf("job[1].Channel = %q, want empty", jobs[1].Channel)
	}
	if jobs[1].Command != `echo "good evening"` {
		t.Errorf("job[1].Command = %q, want echo \"good evening\"", jobs[1].Command)
	}

	// Job 3: 无元数据，应自动生成 UUID
	if jobs[2].UUID == "" {
		t.Error("job[2].UUID should be auto-generated, got empty")
	}
	if len(jobs[2].UUID) != 16 {
		t.Errorf("job[2].UUID length = %d, want 16", len(jobs[2].UUID))
	}
	if jobs[2].Command != "echo \"noon\"" {
		t.Errorf("job[2].Command = %q, want echo \"noon\"", jobs[2].Command)
	}
}

func TestParseCrontab_BackwardCompat(t *testing.T) {
	// 测试旧格式（使用 CHANNEL= 和 TO= 环境变量）仍然有效
	content := `CHANNEL=feishu
TO=oc_xxx
0 9 * * * echo hello

CHANNEL=slack
30 18 * * * echo goodbye
`

	jobs, err := ParseCrontab("test", content)
	if err != nil {
		t.Fatal(err)
	}

	if len(jobs) != 2 {
		t.Fatalf("expected 2 jobs, got %d", len(jobs))
	}

	// Job 1: 使用 CHANNEL 和 TO 环境变量
	if jobs[0].Channel != "feishu" {
		t.Errorf("job[0].Channel = %q, want feishu", jobs[0].Channel)
	}
	if jobs[0].To != "oc_xxx" {
		t.Errorf("job[0].To = %q, want oc_xxx", jobs[0].To)
	}
	// UUID 应该自动生成
	if jobs[0].UUID == "" {
		t.Error("job[0].UUID should be auto-generated")
	}

	// Job 2: 使用不同的 CHANNEL
	if jobs[1].Channel != "slack" {
		t.Errorf("job[1].Channel = %q, want slack", jobs[1].Channel)
	}
	if jobs[1].To != "oc_xxx" {
		t.Errorf("job[1].To = %q, want oc_xxx (inherited)", jobs[1].To)
	}
}

func TestParseCrontab_MetadataOverridesEnv(t *testing.T) {
	// @job 元数据应该覆盖环境变量
	content := `CHANNEL=feishu
TO=oc_default
# @job uuid=abc123 channel=slack to=oc_override
0 9 * * * echo hello
`

	jobs, err := ParseCrontab("test", content)
	if err != nil {
		t.Fatal(err)
	}

	if len(jobs) != 1 {
		t.Fatalf("expected 1 job, got %d", len(jobs))
	}

	// 元数据应该覆盖环境变量
	if jobs[0].UUID != "abc123" {
		t.Errorf("job[0].UUID = %q, want abc123", jobs[0].UUID)
	}
	if jobs[0].Channel != "slack" {
		t.Errorf("job[0].Channel = %q, want slack (from metadata)", jobs[0].Channel)
	}
	if jobs[0].To != "oc_override" {
		t.Errorf("job[0].To = %q, want oc_override (from metadata)", jobs[0].To)
	}
}

func TestParseCrontab_EmptyLineClearsMetadata(t *testing.T) {
	// 空行应该清除待绑定的元数据
	content := `# @job uuid=abc123
0 9 * * * echo first

0 10 * * * echo second
`

	jobs, err := ParseCrontab("test", content)
	if err != nil {
		t.Fatal(err)
	}

	if len(jobs) != 2 {
		t.Fatalf("expected 2 jobs, got %d", len(jobs))
	}

	// Job 1: 有 UUID
	if jobs[0].UUID != "abc123" {
		t.Errorf("job[0].UUID = %q, want abc123", jobs[0].UUID)
	}

	// Job 2: 元数据被空行清除，应自动生成 UUID
	if jobs[1].UUID == "abc123" {
		t.Error("job[1].UUID should not be abc123 (cleared by empty line)")
	}
	if jobs[1].UUID == "" {
		t.Error("job[1].UUID should be auto-generated")
	}
}

func TestRoundTrip(t *testing.T) {
	// 测试往返一致性：解析 -> 格式化 -> 再解析
	original := `# @job uuid=morning channel=feishu to=oc_morning
0 9 * * * echo "good morning"

# @job uuid=evening
30 18 * * * echo "good evening"
`

	// 第一次解析
	jobs1, err := ParseCrontab("test", original)
	if err != nil {
		t.Fatal(err)
	}

	// 格式化输出
	var lines []string
	for _, j := range jobs1 {
		lines = append(lines, FormatJobWithMetadata(j))
	}
	output := strings.Join(lines, "\n") + "\n"

	// 第二次解析
	jobs2, err := ParseCrontab("test", output)
	if err != nil {
		t.Fatal(err)
	}

	// 比较
	if len(jobs1) != len(jobs2) {
		t.Fatalf("round-trip: job count mismatch, %d vs %d", len(jobs1), len(jobs2))
	}

	for i := range jobs1 {
		if jobs1[i].UUID != jobs2[i].UUID {
			t.Errorf("job[%d].UUID mismatch: %s vs %s", i, jobs1[i].UUID, jobs2[i].UUID)
		}
		if jobs1[i].Channel != jobs2[i].Channel {
			t.Errorf("job[%d].Channel mismatch: %s vs %s", i, jobs1[i].Channel, jobs2[i].Channel)
		}
		if jobs1[i].To != jobs2[i].To {
			t.Errorf("job[%d].To mismatch: %s vs %s", i, jobs1[i].To, jobs2[i].To)
		}
		if jobs1[i].Command != jobs2[i].Command {
			t.Errorf("job[%d].Command mismatch: %s vs %s", i, jobs1[i].Command, jobs2[i].Command)
		}
	}
}

func TestGenerateUUID(t *testing.T) {
	// 测试 UUID 生成
	uuid1 := generateUUID()
	uuid2 := generateUUID()

	// 长度应为 16 (8 字节 hex 编码)
	if len(uuid1) != 16 {
		t.Errorf("UUID length = %d, want 16", len(uuid1))
	}

	// 两次生成的 UUID 应该不同
	if uuid1 == uuid2 {
		t.Error("two generated UUIDs should be different")
	}

	// 应该只包含 hex 字符
	for _, c := range uuid1 {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			t.Errorf("UUID contains non-hex character: %c", c)
		}
	}
}

func TestFormatJobWithMetadata_OnlyChannel(t *testing.T) {
	// 测试只有 channel 没有 to 的情况
	sched, _ := ParseSchedule("0 9 * * *")
	job := Job{
		UUID:     "abc123",
		Schedule: sched,
		Command:  "echo hello",
		Channel:  "feishu",
		// To 为空
	}

	got := FormatJobWithMetadata(job)
	expected := "# @job uuid=abc123 channel=feishu\n0 9 * * * echo hello"
	if got != expected {
		t.Errorf("FormatJobWithMetadata() = %q, want %q", got, expected)
	}
}

func TestFormatJobWithMetadata_OnlyTo(t *testing.T) {
	// 测试只有 to 没有 channel 的情况
	sched, _ := ParseSchedule("0 9 * * *")
	job := Job{
		UUID:     "abc123",
		Schedule: sched,
		Command:  "echo hello",
		// Channel 为空
		To: "oc_xxx",
	}

	got := FormatJobWithMetadata(job)
	expected := "# @job uuid=abc123 to=oc_xxx\n0 9 * * * echo hello"
	if got != expected {
		t.Errorf("FormatJobWithMetadata() = %q, want %q", got, expected)
	}
}
