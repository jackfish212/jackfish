package builtins

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/jackfish212/jackfish/vos"
	"github.com/jackfish212/jackfish/vos/mounts"
)

// builtinSearch creates an ExecFunc for the search/grep command.
func builtinSearch(v *vos.VirtualOS) mounts.ExecFunc {
	return func(ctx context.Context, args []string, stdin io.Reader) (io.ReadCloser, error) {
		if hasFlag(args, "-h", "--help") {
			return io.NopCloser(strings.NewReader(`search — cross-mount search
Usage: search <query> [--scope <path>] [--max N]
       grep <pattern> [FILE]... (reads from stdin when no file specified)

Examples:
  search myfile              Search all mounts
  grep error /var/log        Search in specific path
  cat log.txt | grep error  Read from stdin
`)), nil
		}

		// Check if query is provided as first arg
		if len(args) == 0 && stdin == nil {
			return nil, fmt.Errorf("search: missing query")
		}

		// If stdin is provided without query arg, just pass through
		if stdin != nil && len(args) == 0 {
			data, err := io.ReadAll(stdin)
			if err != nil {
				return nil, fmt.Errorf("grep: read error: %w", err)
			}
			return io.NopCloser(strings.NewReader(string(data))), nil
		}

		// If query is provided and stdin is provided, filter stdin lines
		if len(args) > 0 && stdin != nil {
			data, err := io.ReadAll(stdin)
			if err != nil {
				return nil, fmt.Errorf("grep: read error: %w", err)
			}
			pattern := args[0]
			lines := strings.Split(string(data), "\n")
			var matched []string
			for _, line := range lines {
				if strings.Contains(line, pattern) {
					matched = append(matched, line)
				}
			}
			return io.NopCloser(strings.NewReader(strings.Join(matched, "\n") + "\n")), nil
		}

		if len(args) == 0 {
			return nil, fmt.Errorf("search: missing query")
		}
		cwd := vos.Env(ctx, "PWD")
		if cwd == "" {
			cwd = "/"
		}
		opts := vos.SearchOpts{MaxResults: 20}
		query := args[0]
		for i := 1; i < len(args); i++ {
			switch args[i] {
			case "--scope":
				if i+1 < len(args) {
					i++
					opts.Scope = resolvePath(cwd, args[i])
				}
			case "--max":
				if i+1 < len(args) {
					i++
					fmt.Sscanf(args[i], "%d", &opts.MaxResults)
				}
			}
		}
		results, err := v.Search(ctx, query, opts)
		if err != nil {
			return nil, fmt.Errorf("search: %w", err)
		}
		if len(results) == 0 {
			return io.NopCloser(strings.NewReader("no results\n")), nil
		}
		var buf strings.Builder
		for _, r := range results {
			if r.Snippet != "" {
				fmt.Fprintf(&buf, "%s  %s\n", r.Entry.Path, r.Snippet)
			} else {
				fmt.Fprintf(&buf, "%s\n", r.Entry.Path)
			}
		}
		return io.NopCloser(strings.NewReader(buf.String())), nil
	}
}
