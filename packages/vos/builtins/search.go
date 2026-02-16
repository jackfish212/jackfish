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
	return func(ctx context.Context, args []string, _ io.Reader) (io.ReadCloser, error) {
		if hasFlag(args, "-h", "--help") {
			return io.NopCloser(strings.NewReader("search — cross-mount search\nUsage: search <query> [--scope <path>] [--max N]\n")), nil
		}
		if len(args) == 0 {
			return nil, fmt.Errorf("search: missing query")
		}
		cwd := vos.Env(ctx, "CWD")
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
