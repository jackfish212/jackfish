package builtins

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/jackfish212/jackfish/vos"
	"github.com/jackfish212/jackfish/vos/mounts"
)

// builtinLs creates an ExecFunc for the ls command.
func builtinLs(v *vos.VirtualOS) mounts.ExecFunc {
	return func(ctx context.Context, args []string, _ io.Reader) (io.ReadCloser, error) {
		if hasFlag(args, "-h", "--help") {
			return io.NopCloser(strings.NewReader("ls — list directory entries\nUsage: ls [path...]\n")), nil
		}

		// Parse -l and -a flags
		showLong, showAll, filteredArgs := parseLsFlags(args)

		cwd := vos.Env(ctx, "PWD")
		if cwd == "" {
			cwd = "/"
		}

		// Use cwd if no args provided, otherwise use provided paths
		targets := []string{cwd}
		if len(filteredArgs) > 0 {
			targets = make([]string, len(filteredArgs))
			for i, arg := range filteredArgs {
				targets[i] = resolvePath(cwd, arg)
			}
		}

		var buf strings.Builder
		for i, target := range targets {
			// Show target header if multiple targets
			if len(targets) > 1 {
				if i > 0 {
					buf.WriteByte('\n')
				}
				buf.WriteString(target)
				buf.WriteString(":\n")
			}
			entries, err := v.List(ctx, target, vos.ListOpts{})
			if err != nil {
				// If List fails, try to stat as a single file
				if entry, statErr := v.Stat(ctx, target); statErr == nil {
					entries = []vos.Entry{*entry}
				} else {
					return nil, fmt.Errorf("ls: %w", err)
				}
			}
			// If entries is empty, try to stat as a single file (Linux behavior)
			if len(entries) == 0 {
				if entry, statErr := v.Stat(ctx, target); statErr == nil {
					entries = []vos.Entry{*entry}
				}
			}
			// Collect filtered entries first
			var filteredEntries []vos.Entry
			for _, e := range entries {
				if !showAll && strings.HasPrefix(e.Name, ".") {
					continue
				}
				filteredEntries = append(filteredEntries, e)
			}
			for j, e := range filteredEntries {
				if showLong {
					// Long format: drwx  notes/
					//             -r-x [tool]  create-issue
					buf.WriteString(e.String())
					buf.WriteByte('\n')
				} else {
					// Short format: just the name, space-separated
					buf.WriteString(e.Name)
					if e.IsDir {
						buf.WriteByte('/')
					}
					if j < len(filteredEntries)-1 {
						buf.WriteByte(' ')
					}
				}
			}
		}
		return io.NopCloser(strings.NewReader(buf.String())), nil
	}
}
