package cron

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Schedule represents a parsed cron expression.
type Schedule struct {
	Minute     Field
	Hour       Field
	DayOfMonth Field
	Month      Field
	DayOfWeek  Field
	Raw        string // original expression
	Reboot     bool   // true for @reboot
}

// Field represents a single field in a cron expression (e.g., minute, hour).
// It holds the set of values that match.
type Field struct {
	values map[int]bool
}

// Contains reports whether the field matches the given value.
func (f Field) Contains(val int) bool {
	return f.values[val]
}

// Values returns all matching values in ascending order.
func (f Field) Values() []int {
	vals := make([]int, 0, len(f.values))
	for v := range f.values {
		vals = append(vals, v)
	}
	sort.Ints(vals)
	return vals
}

// String returns a human-readable representation.
func (f Field) String() string {
	vals := f.Values()
	parts := make([]string, len(vals))
	for i, v := range vals {
		parts[i] = strconv.Itoa(v)
	}
	return strings.Join(parts, ",")
}

// ParseSchedule parses a cron expression string into a Schedule.
// Supported formats:
//   - Standard: "minute hour day_of_month month day_of_week"
//   - Special:  @reboot, @yearly, @annually, @monthly, @weekly, @daily, @midnight, @hourly
func ParseSchedule(expr string) (Schedule, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return Schedule{}, fmt.Errorf("empty cron expression")
	}

	if expr[0] == '@' {
		return parseSpecial(expr)
	}

	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return Schedule{}, fmt.Errorf("expected 5 fields, got %d: %q", len(fields), expr)
	}

	minute, err := parseField(fields[0], 0, 59)
	if err != nil {
		return Schedule{}, fmt.Errorf("minute: %w", err)
	}
	hour, err := parseField(fields[1], 0, 23)
	if err != nil {
		return Schedule{}, fmt.Errorf("hour: %w", err)
	}
	dom, err := parseField(fields[2], 1, 31)
	if err != nil {
		return Schedule{}, fmt.Errorf("day-of-month: %w", err)
	}
	month, err := parseField(fields[3], 1, 12)
	if err != nil {
		return Schedule{}, fmt.Errorf("month: %w", err)
	}
	dow, err := parseField(fields[4], 0, 6)
	if err != nil {
		return Schedule{}, fmt.Errorf("day-of-week: %w", err)
	}

	return Schedule{
		Minute:     minute,
		Hour:       hour,
		DayOfMonth: dom,
		Month:      month,
		DayOfWeek:  dow,
		Raw:        expr,
	}, nil
}

// Match reports whether the schedule matches the given time (truncated to minute).
func (s Schedule) Match(t time.Time) bool {
	if s.Reboot {
		return false
	}
	return s.Minute.Contains(t.Minute()) &&
		s.Hour.Contains(t.Hour()) &&
		s.DayOfMonth.Contains(t.Day()) &&
		s.Month.Contains(int(t.Month())) &&
		s.DayOfWeek.Contains(int(t.Weekday()))
}

func parseSpecial(expr string) (Schedule, error) {
	switch strings.ToLower(expr) {
	case "@reboot":
		return Schedule{Raw: expr, Reboot: true}, nil
	case "@yearly", "@annually":
		s, err := ParseSchedule("0 0 1 1 *")
		if err != nil {
			return s, err
		}
		s.Raw = expr
		return s, nil
	case "@monthly":
		s, err := ParseSchedule("0 0 1 * *")
		if err != nil {
			return s, err
		}
		s.Raw = expr
		return s, nil
	case "@weekly":
		s, err := ParseSchedule("0 0 * * 0")
		if err != nil {
			return s, err
		}
		s.Raw = expr
		return s, nil
	case "@daily", "@midnight":
		s, err := ParseSchedule("0 0 * * *")
		if err != nil {
			return s, err
		}
		s.Raw = expr
		return s, nil
	case "@hourly":
		s, err := ParseSchedule("0 * * * *")
		if err != nil {
			return s, err
		}
		s.Raw = expr
		return s, nil
	default:
		return Schedule{}, fmt.Errorf("unknown special schedule: %q", expr)
	}
}

// parseField parses a single cron field.
// Supported syntax: *, N, N-M, N,M,O, */S, N-M/S
func parseField(field string, min, max int) (Field, error) {
	f := Field{values: make(map[int]bool)}

	parts := strings.Split(field, ",")
	for _, part := range parts {
		if err := parseFieldPart(part, min, max, f.values); err != nil {
			return Field{}, err
		}
	}

	return f, nil
}

func parseFieldPart(part string, min, max int, values map[int]bool) error {
	step := 1
	if idx := strings.IndexByte(part, '/'); idx >= 0 {
		s, err := strconv.Atoi(part[idx+1:])
		if err != nil || s <= 0 {
			return fmt.Errorf("invalid step: %q", part)
		}
		step = s
		part = part[:idx]
	}

	if part == "*" {
		for i := min; i <= max; i += step {
			values[i] = true
		}
		return nil
	}

	if idx := strings.IndexByte(part, '-'); idx >= 0 {
		lo, err := strconv.Atoi(part[:idx])
		if err != nil {
			return fmt.Errorf("invalid range start: %q", part)
		}
		hi, err := strconv.Atoi(part[idx+1:])
		if err != nil {
			return fmt.Errorf("invalid range end: %q", part)
		}
		if lo < min || hi > max || lo > hi {
			return fmt.Errorf("range out of bounds: %d-%d (valid: %d-%d)", lo, hi, min, max)
		}
		for i := lo; i <= hi; i += step {
			values[i] = true
		}
		return nil
	}

	val, err := strconv.Atoi(part)
	if err != nil {
		return fmt.Errorf("invalid value: %q", part)
	}
	if val < min || val > max {
		return fmt.Errorf("value out of range: %d (valid: %d-%d)", val, min, max)
	}
	if step > 1 {
		for i := val; i <= max; i += step {
			values[i] = true
		}
	} else {
		values[val] = true
	}
	return nil
}
