package builtins

import (
	"context"
	"fmt"
	"io"
	"strings"

	"jack-fish/vos"
	"jack-fish/vos/mounts"
)

// builtinRead creates an ExecFunc for the read/cat command.
func builtinRead(v *vos.VirtualOS) mounts.ExecFunc {
	return func(ctx context.Context, args []string, _ io.Reader) (io.ReadCloser, error) {
		if hasFlag(args, "-h", "--help") {
			return io.NopCloser(strings.NewReader("read — read file content\nUsage: read <path>\n")), nil
		}
		if len(args) == 0 {
			return nil, fmt.Errorf("read: missing path")
		}
		cwd := vos.Env(ctx, "CWD")
		if cwd == "" {
			cwd = "/"
		}
		target := resolvePath(cwd, args[0])
		rc, err := v.Open(ctx, target)
		if err != nil {
			return nil, fmt.Errorf("read: %w", err)
		}
		return rc, nil
	}
}
