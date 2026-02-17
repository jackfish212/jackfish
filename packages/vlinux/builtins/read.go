package builtins

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/jackfish212/jackfish/vos"
	"github.com/jackfish212/jackfish/vos/mounts"
)

// builtinRead creates an ExecFunc for the read/cat command.
func builtinRead(v *vos.VirtualOS) mounts.ExecFunc {
	return func(ctx context.Context, args []string, stdin io.Reader) (io.ReadCloser, error) {
		if hasFlag(args, "-h", "--help") {
			return io.NopCloser(strings.NewReader(`read — read file content
Usage: read <path>

cat — concatenate files and print to stdout
Usage: cat [FILE]...
       cat (read from stdin when no file specified)

Examples:
  cat file.txt          Output file content
  cat file1 file2       Output multiple files
  cat | some_command   Read from stdin
`)), nil
		}

		// If no args, read from stdin
		if len(args) == 0 {
			if stdin == nil {
				return nil, fmt.Errorf("read: missing path")
			}
			data, err := io.ReadAll(stdin)
			if err != nil {
				return nil, fmt.Errorf("read: %w", err)
			}
			return io.NopCloser(strings.NewReader(string(data))), nil
		}

		cwd := vos.Env(ctx, "PWD")
		if cwd == "" {
			cwd = "/"
		}

		// Handle multiple files (like cat)
		var results []string
		for _, arg := range args {
			target := resolvePath(cwd, arg)
			rc, err := v.Open(ctx, target)
			if err != nil {
				return nil, fmt.Errorf("read: %w", err)
			}
			defer rc.Close()
			data, err := io.ReadAll(rc)
			if err != nil {
				return nil, fmt.Errorf("read: %w", err)
			}
			results = append(results, string(data))
		}
		return io.NopCloser(strings.NewReader(strings.Join(results, ""))), nil
	}
}
