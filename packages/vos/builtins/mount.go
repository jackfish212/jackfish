package builtins

import (
	"context"
	"fmt"
	"io"
	"strings"

	"jack-fish/vos"
	"jack-fish/vos/mounts"
)

// builtinMount creates an ExecFunc for the mount command.
func builtinMount(v *vos.VirtualOS) mounts.ExecFunc {
	return func(ctx context.Context, args []string, _ io.Reader) (io.ReadCloser, error) {
		if hasFlag(args, "-h", "--help") {
			return io.NopCloser(strings.NewReader("mount — list mount points\nUsage: mount\n")), nil
		}
		paths := v.MountTable().All()
		if len(paths) == 0 {
			return io.NopCloser(strings.NewReader("(no mounts)\n")), nil
		}
		var buf strings.Builder
		for _, p := range paths {
			fmt.Fprintf(&buf, "  %s\n", p)
		}
		return io.NopCloser(strings.NewReader(buf.String())), nil
	}
}
