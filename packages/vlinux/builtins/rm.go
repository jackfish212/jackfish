package builtins

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/jackfish212/jackfish/vos"
	"github.com/jackfish212/jackfish/vos/mounts"
)

// builtinRm creates an ExecFunc for the rm command.
func builtinRm(v *vos.VirtualOS) mounts.ExecFunc {
	return func(ctx context.Context, args []string, stdin io.Reader) (io.ReadCloser, error) {
		if hasFlag(args, "-h", "--help") {
			return io.NopCloser(strings.NewReader("rm — remove files or directories\nUsage: rm [-r|-rf] <path>...\n")), nil
		}

		// Filter out flags.
		var paths []string
		for _, arg := range args {
			if strings.HasPrefix(arg, "-") {
				continue
			}
			paths = append(paths, arg)
		}

		if len(paths) == 0 {
			return nil, fmt.Errorf("rm: missing operand")
		}

		cwd := vos.Env(ctx, "PWD")
		if cwd == "" {
			cwd = "/"
		}

		var out strings.Builder
		for _, p := range paths {
			target := resolvePath(cwd, p)
			if err := v.Remove(ctx, target); err != nil {
				fmt.Fprintf(&out, "rm: %v\n", err)
			}
		}
		return io.NopCloser(strings.NewReader(out.String())), nil
	}
}
