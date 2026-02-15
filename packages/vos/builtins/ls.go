package builtins

import (
	"context"
	"fmt"
	"io"
	"strings"

	"jack-fish/vos"
	"jack-fish/vos/mounts"
)

// builtinLs creates an ExecFunc for the ls command.
func builtinLs(v *vos.VirtualOS) mounts.ExecFunc {
	return func(ctx context.Context, args []string, _ io.Reader) (io.ReadCloser, error) {
		if hasFlag(args, "-h", "--help") {
			return io.NopCloser(strings.NewReader("ls — list directory entries\nUsage: ls [path]\n")), nil
		}

		// Parse -l and -a flags (currently parsed but not used in output)
		_, _, filteredArgs := parseLsFlags(args)

		cwd := vos.Env(ctx, "CWD")
		if cwd == "" {
			cwd = "/"
		}
		target := cwd
		if len(filteredArgs) > 0 {
			target = resolvePath(cwd, filteredArgs[0])
		}
		entries, err := v.List(ctx, target, vos.ListOpts{})
		if err != nil {
			return nil, fmt.Errorf("ls: %w", err)
		}
		var buf strings.Builder
		for _, e := range entries {
			buf.WriteString(e.String())
			buf.WriteByte('\n')
		}
		return io.NopCloser(strings.NewReader(buf.String())), nil
	}
}
