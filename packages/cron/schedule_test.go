package cron

import (
	"testing"
	"time"
)

func TestParseSchedule_标准五字段表达式(t *testing.T) {
	tests := []struct {
		name    string
		expr    string
		wantErr bool
	}{
		{"每分钟", "* * * * *", false},
		{"每小时整点", "0 * * * *", false},
		{"每天9点", "0 9 * * *", false},
		{"每周一凌晨", "0 0 * * 1", false},
		{"每月1号", "0 0 1 * *", false},
		{"复杂表达式", "0,30 9-17 * * 1-5", false},
		{"带步进", "*/5 * * * *", false},
		{"范围加步进", "0-30/10 * * * *", false},
		{"字段不足", "* * *", true},
		{"字段过多", "* * * * * *", true},
		{"空字符串", "", true},
		{"超出范围的分钟", "60 * * * *", true},
		{"超出范围的小时", "* 25 * * *", true},
		{"超出范围的星期", "* * * * 7", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseSchedule(tt.expr)
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseSchedule(%q) error = %v, wantErr %v", tt.expr, err, tt.wantErr)
			}
		})
	}
}

func TestParseSchedule_特殊语法(t *testing.T) {
	tests := []struct {
		name string
		expr string
	}{
		{"@reboot", "@reboot"},
		{"@yearly", "@yearly"},
		{"@annually", "@annually"},
		{"@monthly", "@monthly"},
		{"@weekly", "@weekly"},
		{"@daily", "@daily"},
		{"@midnight", "@midnight"},
		{"@hourly", "@hourly"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sched, err := ParseSchedule(tt.expr)
			if err != nil {
				t.Fatalf("ParseSchedule(%q) error = %v", tt.expr, err)
			}
			if sched.Raw != tt.expr {
				t.Errorf("Raw = %q, want %q", sched.Raw, tt.expr)
			}
		})
	}
}

func TestParseSchedule_未知特殊语法应报错(t *testing.T) {
	_, err := ParseSchedule("@unknown")
	if err == nil {
		t.Error("expected error for @unknown")
	}
}

func TestSchedule_Match_每天9点(t *testing.T) {
	sched, err := ParseSchedule("0 9 * * *")
	if err != nil {
		t.Fatal(err)
	}

	// 2026-02-17 09:00 是周二
	match := time.Date(2026, 2, 17, 9, 0, 0, 0, time.Local)
	noMatch := time.Date(2026, 2, 17, 10, 0, 0, 0, time.Local)

	if !sched.Match(match) {
		t.Error("expected 09:00 to match")
	}
	if sched.Match(noMatch) {
		t.Error("expected 10:00 not to match")
	}
}

func TestSchedule_Match_工作日9到17点每半小时(t *testing.T) {
	sched, err := ParseSchedule("0,30 9-17 * * 1-5")
	if err != nil {
		t.Fatal(err)
	}

	// 周二 09:30 应匹配
	if !sched.Match(time.Date(2026, 2, 17, 9, 30, 0, 0, time.Local)) {
		t.Error("expected Tue 09:30 to match")
	}

	// 周六 09:00 不应匹配
	if sched.Match(time.Date(2026, 2, 21, 9, 0, 0, 0, time.Local)) {
		t.Error("expected Sat 09:00 not to match")
	}

	// 周二 09:15 不应匹配（分钟不对）
	if sched.Match(time.Date(2026, 2, 17, 9, 15, 0, 0, time.Local)) {
		t.Error("expected Tue 09:15 not to match")
	}
}

func TestSchedule_Match_步进表达式(t *testing.T) {
	sched, err := ParseSchedule("*/15 * * * *")
	if err != nil {
		t.Fatal(err)
	}

	for _, min := range []int{0, 15, 30, 45} {
		if !sched.Match(time.Date(2026, 1, 1, 0, min, 0, 0, time.Local)) {
			t.Errorf("expected minute %d to match */15", min)
		}
	}

	for _, min := range []int{1, 14, 16, 29, 31, 44, 46, 59} {
		if sched.Match(time.Date(2026, 1, 1, 0, min, 0, 0, time.Local)) {
			t.Errorf("expected minute %d not to match */15", min)
		}
	}
}

func TestSchedule_Match_reboot不匹配任何时间(t *testing.T) {
	sched, err := ParseSchedule("@reboot")
	if err != nil {
		t.Fatal(err)
	}

	if sched.Match(time.Now()) {
		t.Error("@reboot should never match")
	}
	if !sched.Reboot {
		t.Error("Reboot flag should be true")
	}
}

func TestField_Values_排序(t *testing.T) {
	f, err := parseField("5,1,3", 0, 59)
	if err != nil {
		t.Fatal(err)
	}

	vals := f.Values()
	expected := []int{1, 3, 5}
	if len(vals) != len(expected) {
		t.Fatalf("got %v, want %v", vals, expected)
	}
	for i, v := range vals {
		if v != expected[i] {
			t.Errorf("vals[%d] = %d, want %d", i, v, expected[i])
		}
	}
}

func TestParseField_范围加步进(t *testing.T) {
	f, err := parseField("0-30/10", 0, 59)
	if err != nil {
		t.Fatal(err)
	}

	vals := f.Values()
	expected := []int{0, 10, 20, 30}
	if len(vals) != len(expected) {
		t.Fatalf("got %v, want %v", vals, expected)
	}
	for i, v := range vals {
		if v != expected[i] {
			t.Errorf("vals[%d] = %d, want %d", i, v, expected[i])
		}
	}
}
