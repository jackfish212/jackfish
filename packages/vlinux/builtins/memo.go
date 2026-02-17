package builtins

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/jackfish212/jackfish/vos"
	"github.com/jackfish212/jackfish/vos/mounts"
)

// builtinMemo creates an ExecFunc for the memo command.
// memo is the unified memory management tool for agents.
func builtinMemo(v *vos.VirtualOS) mounts.ExecFunc {
	return func(ctx context.Context, args []string, stdin io.Reader) (io.ReadCloser, error) {
		if len(args) == 0 || hasFlag(args, "-h", "--help") {
			return io.NopCloser(strings.NewReader(memoHelp)), nil
		}

		home := vos.Env(ctx, "HOME")
		if home == "" {
			return nil, fmt.Errorf("memo: HOME not set")
		}
		memDir := home + "/memory"

		sub := args[0]
		rest := args[1:]

		switch sub {
		case "add":
			return memoAdd(ctx, v, memDir, rest, stdin)
		case "today":
			return memoToday(ctx, v, memDir)
		case "recent":
			return memoRecent(ctx, v, memDir, rest)
		case "topic":
			return memoTopic(ctx, v, memDir, rest)
		case "topics":
			return memoTopics(ctx, v, memDir)
		case "set":
			return memoSet(ctx, v, memDir, rest)
		case "get":
			return memoGet(ctx, v, memDir, rest)
		case "facts":
			return memoFacts(ctx, v, memDir)
		case "search":
			return memoSearch(ctx, v, memDir, rest)
		case "summary":
			return memoSummary(ctx, v, memDir)
		case "session":
			return memoSession(ctx, v, memDir, rest)
		case "sessions":
			return memoSessions(ctx, v, memDir)
		default:
			return nil, fmt.Errorf("memo: unknown subcommand %q (run memo --help)", sub)
		}
	}
}

const memoHelp = `memo — agent memory management

Usage: memo <subcommand> [args...]

Write:
  memo add "text"               Append to today's daily log
  memo add --topic NAME "text"  Append to a topic file
  memo set KEY VALUE            Store a structured fact
  
Read:
  memo today                    Read today's daily log
  memo recent [N]               Read last N days (default 3)
  memo topic NAME               Read a topic file
  memo get KEY                  Get a structured fact
  memo facts                    List all structured facts

Sessions (conversation history):
  memo session                  Read today's conversation sessions
  memo session YYYY-MM-DD       Read sessions for a specific date
  memo session recent [N]       Read last N days of sessions (default 3)
  memo sessions                 List available session dates

Search:
  memo search QUERY             Full-text search across memory

Overview:
  memo topics                   List all topics
  memo summary                  Memory overview (days, topics, sessions, facts)
`

// ---------------------------------------------------------------------------
// Subcommands
// ---------------------------------------------------------------------------

// memoAdd appends text to today's daily log or a topic file.
func memoAdd(ctx context.Context, v *vos.VirtualOS, memDir string, args []string, stdin io.Reader) (io.ReadCloser, error) {
	// Parse --topic flag
	var topicName string
	var textArgs []string
	for i := 0; i < len(args); i++ {
		if args[i] == "--topic" && i+1 < len(args) {
			topicName = args[i+1]
			i++
		} else {
			textArgs = append(textArgs, args[i])
		}
	}

	// Get text from args or stdin
	var text string
	if len(textArgs) > 0 {
		text = strings.Join(textArgs, " ")
	} else if stdin != nil {
		data, err := io.ReadAll(stdin)
		if err != nil {
			return nil, fmt.Errorf("memo add: read stdin: %w", err)
		}
		text = strings.TrimSpace(string(data))
	}
	if text == "" {
		return nil, fmt.Errorf("memo add: no text provided")
	}

	// Determine target file
	var targetPath string
	if topicName != "" {
		targetPath = memDir + "/topics/" + topicName + ".md"
		slog.Debug("memo add to topic", "topic", topicName, "path", targetPath)
	} else {
		today := time.Now().Format("2006-01-02")
		targetPath = memDir + "/daily/" + today + ".md"
		slog.Debug("memo add to daily", "date", today, "path", targetPath)
	}

	// Read existing content (if any)
	existing := ""
	if f, err := v.Open(ctx, targetPath); err == nil {
		data, readErr := io.ReadAll(f)
		f.Close()
		if readErr == nil {
			existing = string(data)
		}
	}

	// Build new content: append with timestamp
	ts := time.Now().Format("15:04")
	entry := fmt.Sprintf("- [%s] %s\n", ts, text)

	var newContent string
	if existing == "" {
		// Create new file with header
		if topicName != "" {
			newContent = fmt.Sprintf("# %s\n\n%s", topicName, entry)
		} else {
			today := time.Now().Format("2006-01-02")
			newContent = fmt.Sprintf("# %s\n\n%s", today, entry)
		}
	} else {
		newContent = existing + entry
	}

	if err := v.Write(ctx, targetPath, strings.NewReader(newContent)); err != nil {
		return nil, fmt.Errorf("memo add: write: %w", err)
	}

	label := "daily"
	if topicName != "" {
		label = "topic/" + topicName
	}
	slog.Info("memo: added entry", "target", label, "text_len", len(text))
	return io.NopCloser(strings.NewReader(fmt.Sprintf("added to %s\n", label))), nil
}

// memoToday reads today's daily log.
func memoToday(ctx context.Context, v *vos.VirtualOS, memDir string) (io.ReadCloser, error) {
	today := time.Now().Format("2006-01-02")
	path := memDir + "/daily/" + today + ".md"
	slog.Debug("memo today", "path", path)

	f, err := v.Open(ctx, path)
	if err != nil {
		return io.NopCloser(strings.NewReader(fmt.Sprintf("(no entries for %s)\n", today))), nil
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, fmt.Errorf("memo today: %w", err)
	}
	return io.NopCloser(strings.NewReader(string(data))), nil
}

// memoRecent reads the last N days of daily logs.
func memoRecent(ctx context.Context, v *vos.VirtualOS, memDir string, args []string) (io.ReadCloser, error) {
	n := 3
	if len(args) > 0 {
		fmt.Sscanf(args[0], "%d", &n)
	}
	if n <= 0 {
		n = 3
	}
	slog.Debug("memo recent", "days", n)

	var buf strings.Builder
	found := 0
	now := time.Now()
	for i := 0; i < n; i++ {
		date := now.AddDate(0, 0, -i)
		dateStr := date.Format("2006-01-02")
		path := memDir + "/daily/" + dateStr + ".md"
		f, err := v.Open(ctx, path)
		if err != nil {
			continue
		}
		data, readErr := io.ReadAll(f)
		f.Close()
		if readErr != nil {
			continue
		}
		if found > 0 {
			buf.WriteString("\n---\n\n")
		}
		buf.WriteString(string(data))
		found++
	}

	if found == 0 {
		return io.NopCloser(strings.NewReader(fmt.Sprintf("(no daily logs in the last %d days)\n", n))), nil
	}
	return io.NopCloser(strings.NewReader(buf.String())), nil
}

// memoTopic reads a topic file.
func memoTopic(ctx context.Context, v *vos.VirtualOS, memDir string, args []string) (io.ReadCloser, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("memo topic: missing topic name")
	}
	name := args[0]
	path := memDir + "/topics/" + name + ".md"
	slog.Debug("memo topic read", "topic", name, "path", path)

	f, err := v.Open(ctx, path)
	if err != nil {
		return io.NopCloser(strings.NewReader(fmt.Sprintf("(topic %q not found)\n", name))), nil
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, fmt.Errorf("memo topic: %w", err)
	}
	return io.NopCloser(strings.NewReader(string(data))), nil
}

// memoTopics lists all topic files.
func memoTopics(ctx context.Context, v *vos.VirtualOS, memDir string) (io.ReadCloser, error) {
	topicsDir := memDir + "/topics"
	slog.Debug("memo topics list", "path", topicsDir)

	entries, err := v.List(ctx, topicsDir, vos.ListOpts{})
	if err != nil {
		return io.NopCloser(strings.NewReader("(no topics)\n")), nil
	}

	var buf strings.Builder
	count := 0
	for _, e := range entries {
		if e.IsDir || !strings.HasSuffix(e.Name, ".md") {
			continue
		}
		name := strings.TrimSuffix(e.Name, ".md")
		buf.WriteString(fmt.Sprintf("  %s\n", name))
		count++
	}

	if count == 0 {
		return io.NopCloser(strings.NewReader("(no topics)\n")), nil
	}
	return io.NopCloser(strings.NewReader(fmt.Sprintf("topics (%d):\n%s", count, buf.String()))), nil
}

// memoSet stores a structured key-value fact in facts.json.
func memoSet(ctx context.Context, v *vos.VirtualOS, memDir string, args []string) (io.ReadCloser, error) {
	if len(args) < 2 {
		return nil, fmt.Errorf("memo set: usage: memo set KEY VALUE")
	}
	key := args[0]
	value := strings.Join(args[1:], " ")

	factsPath := memDir + "/facts.json"
	facts, err := loadFacts(ctx, v, factsPath)
	if err != nil {
		return nil, fmt.Errorf("memo set: %w", err)
	}

	facts[key] = value
	slog.Info("memo: set fact", "key", key, "value", value)

	if err := saveFacts(ctx, v, factsPath, facts); err != nil {
		return nil, fmt.Errorf("memo set: %w", err)
	}
	return io.NopCloser(strings.NewReader(fmt.Sprintf("set %s = %s\n", key, value))), nil
}

// memoGet retrieves a structured fact.
func memoGet(ctx context.Context, v *vos.VirtualOS, memDir string, args []string) (io.ReadCloser, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("memo get: missing key")
	}
	key := args[0]
	factsPath := memDir + "/facts.json"

	facts, err := loadFacts(ctx, v, factsPath)
	if err != nil {
		return nil, fmt.Errorf("memo get: %w", err)
	}

	val, ok := facts[key]
	if !ok {
		// Try prefix match for nested keys
		var matches []string
		for k, v := range facts {
			if strings.HasPrefix(k, key+".") || strings.HasPrefix(k, key) {
				matches = append(matches, fmt.Sprintf("%s = %s", k, v))
			}
		}
		if len(matches) > 0 {
			sort.Strings(matches)
			return io.NopCloser(strings.NewReader(strings.Join(matches, "\n") + "\n")), nil
		}
		return io.NopCloser(strings.NewReader(fmt.Sprintf("(key %q not found)\n", key))), nil
	}
	return io.NopCloser(strings.NewReader(val + "\n")), nil
}

// memoFacts lists all structured facts.
func memoFacts(ctx context.Context, v *vos.VirtualOS, memDir string) (io.ReadCloser, error) {
	factsPath := memDir + "/facts.json"
	facts, err := loadFacts(ctx, v, factsPath)
	if err != nil {
		return nil, fmt.Errorf("memo facts: %w", err)
	}

	if len(facts) == 0 {
		return io.NopCloser(strings.NewReader("(no facts stored)\n")), nil
	}

	// Sort keys for stable output
	keys := make([]string, 0, len(facts))
	for k := range facts {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var buf strings.Builder
	buf.WriteString(fmt.Sprintf("facts (%d):\n", len(facts)))
	for _, k := range keys {
		buf.WriteString(fmt.Sprintf("  %s = %s\n", k, facts[k]))
	}
	return io.NopCloser(strings.NewReader(buf.String())), nil
}

// memoSearch performs full-text search across all memory files.
func memoSearch(ctx context.Context, v *vos.VirtualOS, memDir string, args []string) (io.ReadCloser, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("memo search: missing query")
	}
	query := strings.Join(args, " ")
	lowerQuery := strings.ToLower(query)
	slog.Debug("memo search", "query", query, "scope", memDir)

	// 1. Search structured facts first
	factsPath := memDir + "/facts.json"
	facts, _ := loadFacts(ctx, v, factsPath)
	var factMatches []string
	for k, val := range facts {
		if strings.Contains(strings.ToLower(k), lowerQuery) || strings.Contains(strings.ToLower(val), lowerQuery) {
			factMatches = append(factMatches, fmt.Sprintf("  [fact] %s = %s", k, val))
		}
	}

	// 2. Use VOS cross-mount search for files
	results, err := v.Search(ctx, query, vos.SearchOpts{Scope: memDir, MaxResults: 10})
	var fileMatches []string
	if err == nil {
		for _, r := range results {
			if r.Snippet != "" {
				fileMatches = append(fileMatches, fmt.Sprintf("  [file] %s: %s", r.Entry.Path, r.Snippet))
			} else {
				fileMatches = append(fileMatches, fmt.Sprintf("  [file] %s", r.Entry.Path))
			}
		}
	}

	// 3. Deep content search in daily/ and topics/
	contentMatches := searchFileContents(ctx, v, memDir, lowerQuery)

	// Combine results
	var buf strings.Builder
	total := len(factMatches) + len(fileMatches) + len(contentMatches)
	if total == 0 {
		return io.NopCloser(strings.NewReader(fmt.Sprintf("no results for %q\n", query))), nil
	}

	buf.WriteString(fmt.Sprintf("search results for %q (%d):\n", query, total))
	sort.Strings(factMatches)
	for _, m := range factMatches {
		buf.WriteString(m + "\n")
	}
	for _, m := range fileMatches {
		buf.WriteString(m + "\n")
	}
	for _, m := range contentMatches {
		buf.WriteString(m + "\n")
	}
	return io.NopCloser(strings.NewReader(buf.String())), nil
}

// searchFileContents searches inside memory files for content matching query.
func searchFileContents(ctx context.Context, v *vos.VirtualOS, memDir string, lowerQuery string) []string {
	var matches []string
	seen := make(map[string]bool)

	dirs := []string{memDir + "/daily", memDir + "/topics", memDir + "/sessions"}
	for _, dir := range dirs {
		entries, err := v.List(ctx, dir, vos.ListOpts{})
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir || !strings.HasSuffix(e.Name, ".md") {
				continue
			}
			filePath := dir + "/" + e.Name
			if seen[filePath] {
				continue
			}

			f, err := v.Open(ctx, filePath)
			if err != nil {
				continue
			}
			data, err := io.ReadAll(f)
			f.Close()
			if err != nil {
				continue
			}

			content := string(data)
			if !strings.Contains(strings.ToLower(content), lowerQuery) {
				continue
			}

			// Find matching lines
			lines := strings.Split(content, "\n")
			for _, line := range lines {
				if strings.Contains(strings.ToLower(line), lowerQuery) {
					snippet := strings.TrimSpace(line)
					if len(snippet) > 80 {
						snippet = snippet[:80] + "..."
					}
					matches = append(matches, fmt.Sprintf("  [content] %s: %s", filePath, snippet))
					seen[filePath] = true
					break
				}
			}

			if len(matches) >= 10 {
				break
			}
		}
		if len(matches) >= 10 {
			break
		}
	}
	return matches
}

// ---------------------------------------------------------------------------
// Session subcommands — 对话历史
// ---------------------------------------------------------------------------

// memoSession reads session logs. Supports:
//   - memo session          → today's sessions
//   - memo session YYYY-MM-DD → sessions for a specific date
//   - memo session recent [N] → last N days of sessions
func memoSession(ctx context.Context, v *vos.VirtualOS, memDir string, args []string) (io.ReadCloser, error) {
	sessDir := memDir + "/sessions"

	// memo session recent [N]
	if len(args) > 0 && args[0] == "recent" {
		n := 3
		if len(args) > 1 {
			fmt.Sscanf(args[1], "%d", &n)
		}
		if n <= 0 {
			n = 3
		}
		slog.Debug("memo session recent", "days", n)

		var buf strings.Builder
		found := 0
		now := time.Now()
		for i := 0; i < n; i++ {
			date := now.AddDate(0, 0, -i)
			dateStr := date.Format("2006-01-02")
			path := sessDir + "/" + dateStr + ".md"
			f, err := v.Open(ctx, path)
			if err != nil {
				continue
			}
			data, readErr := io.ReadAll(f)
			f.Close()
			if readErr != nil {
				continue
			}
			if found > 0 {
				buf.WriteString("\n===\n\n")
			}
			buf.WriteString(string(data))
			found++
		}

		if found == 0 {
			return io.NopCloser(strings.NewReader(fmt.Sprintf("(no sessions in the last %d days)\n", n))), nil
		}
		return io.NopCloser(strings.NewReader(buf.String())), nil
	}

	// memo session [YYYY-MM-DD]
	dateStr := time.Now().Format("2006-01-02")
	if len(args) > 0 && args[0] != "" {
		dateStr = args[0]
	}
	path := sessDir + "/" + dateStr + ".md"
	slog.Debug("memo session read", "date", dateStr, "path", path)

	f, err := v.Open(ctx, path)
	if err != nil {
		return io.NopCloser(strings.NewReader(fmt.Sprintf("(no sessions for %s)\n", dateStr))), nil
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, fmt.Errorf("memo session: %w", err)
	}
	return io.NopCloser(strings.NewReader(string(data))), nil
}

// memoSessions lists available session dates.
func memoSessions(ctx context.Context, v *vos.VirtualOS, memDir string) (io.ReadCloser, error) {
	sessDir := memDir + "/sessions"
	slog.Debug("memo sessions list", "path", sessDir)

	entries, err := v.List(ctx, sessDir, vos.ListOpts{})
	if err != nil {
		return io.NopCloser(strings.NewReader("(no sessions)\n")), nil
	}

	var dates []string
	for _, e := range entries {
		if e.IsDir || !strings.HasSuffix(e.Name, ".md") {
			continue
		}
		name := strings.TrimSuffix(e.Name, ".md")
		dates = append(dates, name)
	}

	if len(dates) == 0 {
		return io.NopCloser(strings.NewReader("(no sessions)\n")), nil
	}

	sort.Strings(dates)
	var buf strings.Builder
	buf.WriteString(fmt.Sprintf("sessions (%d days):\n", len(dates)))
	for _, d := range dates {
		buf.WriteString(fmt.Sprintf("  %s\n", d))
	}
	return io.NopCloser(strings.NewReader(buf.String())), nil
}

// memoSummary shows an overview of the memory state.
func memoSummary(ctx context.Context, v *vos.VirtualOS, memDir string) (io.ReadCloser, error) {
	slog.Debug("memo summary", "memDir", memDir)

	var buf strings.Builder
	buf.WriteString("=== Memory Summary ===\n\n")

	// Count daily logs
	dailyDir := memDir + "/daily"
	dailyEntries, err := v.List(ctx, dailyDir, vos.ListOpts{})
	dailyCount := 0
	var oldestDay, newestDay string
	if err == nil {
		for _, e := range dailyEntries {
			if !e.IsDir && strings.HasSuffix(e.Name, ".md") {
				dailyCount++
				name := strings.TrimSuffix(e.Name, ".md")
				if oldestDay == "" || name < oldestDay {
					oldestDay = name
				}
				if newestDay == "" || name > newestDay {
					newestDay = name
				}
			}
		}
	}
	buf.WriteString(fmt.Sprintf("Daily logs: %d", dailyCount))
	if dailyCount > 0 {
		buf.WriteString(fmt.Sprintf(" (%s ~ %s)", oldestDay, newestDay))
	}
	buf.WriteString("\n")

	// Count topics
	topicsDir := memDir + "/topics"
	topicEntries, err := v.List(ctx, topicsDir, vos.ListOpts{})
	var topicNames []string
	if err == nil {
		for _, e := range topicEntries {
			if !e.IsDir && strings.HasSuffix(e.Name, ".md") {
				topicNames = append(topicNames, strings.TrimSuffix(e.Name, ".md"))
			}
		}
	}
	buf.WriteString(fmt.Sprintf("Topics: %d", len(topicNames)))
	if len(topicNames) > 0 {
		sort.Strings(topicNames)
		buf.WriteString(fmt.Sprintf(" [%s]", strings.Join(topicNames, ", ")))
	}
	buf.WriteString("\n")

	// Count sessions
	sessDir := memDir + "/sessions"
	sessEntries, err := v.List(ctx, sessDir, vos.ListOpts{})
	sessCount := 0
	var oldestSess, newestSess string
	if err == nil {
		for _, e := range sessEntries {
			if !e.IsDir && strings.HasSuffix(e.Name, ".md") {
				sessCount++
				name := strings.TrimSuffix(e.Name, ".md")
				if oldestSess == "" || name < oldestSess {
					oldestSess = name
				}
				if newestSess == "" || name > newestSess {
					newestSess = name
				}
			}
		}
	}
	buf.WriteString(fmt.Sprintf("Sessions: %d", sessCount))
	if sessCount > 0 {
		buf.WriteString(fmt.Sprintf(" (%s ~ %s)", oldestSess, newestSess))
	}
	buf.WriteString("\n")

	// Count facts
	factsPath := memDir + "/facts.json"
	facts, _ := loadFacts(ctx, v, factsPath)
	buf.WriteString(fmt.Sprintf("Facts: %d\n", len(facts)))

	// Check MEMORY.md
	home := vos.Env(ctx, "HOME")
	memoryMdPath := home + "/MEMORY.md"
	if entry, err := v.Stat(ctx, memoryMdPath); err == nil {
		buf.WriteString(fmt.Sprintf("MEMORY.md: %d bytes\n", entry.Size))
	} else {
		buf.WriteString("MEMORY.md: (not created)\n")
	}

	return io.NopCloser(strings.NewReader(buf.String())), nil
}

// ---------------------------------------------------------------------------
// facts.json helpers
// ---------------------------------------------------------------------------

// loadFacts reads and parses ~/memory/facts.json.
func loadFacts(ctx context.Context, v *vos.VirtualOS, path string) (map[string]string, error) {
	f, err := v.Open(ctx, path)
	if err != nil {
		slog.Debug("memo: facts.json not found, using empty map", "path", path)
		return make(map[string]string), nil
	}
	defer f.Close()

	data, err := io.ReadAll(f)
	if err != nil {
		return nil, fmt.Errorf("read facts.json: %w", err)
	}

	facts := make(map[string]string)
	if len(data) == 0 || strings.TrimSpace(string(data)) == "" {
		return facts, nil
	}
	if err := json.Unmarshal(data, &facts); err != nil {
		return nil, fmt.Errorf("parse facts.json: %w", err)
	}
	return facts, nil
}

// saveFacts serializes and writes facts to ~/memory/facts.json.
func saveFacts(ctx context.Context, v *vos.VirtualOS, path string, facts map[string]string) error {
	data, err := json.MarshalIndent(facts, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal facts: %w", err)
	}
	data = append(data, '\n')
	return v.Write(ctx, path, strings.NewReader(string(data)))
}
