package builtins

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/jackfish212/jackfish/vos"
	"github.com/jackfish212/jackfish/vos/mounts"
)

// builtinTail creates an ExecFunc for the tail command.
func builtinTail(v *vos.VirtualOS) mounts.ExecFunc {
	return func(ctx context.Context, args []string, stdin io.Reader) (io.ReadCloser, error) {
		if hasFlag(args, "-h", "--help") {
			return io.NopCloser(strings.NewReader(`tail — output the last part of files
Usage: tail [OPTION]... [FILE]...

Options:
  -n, --lines=NUMBER   Number of lines to output (default: 10)
  -c, --bytes=NUMBER   Number of bytes to output

Examples:
  tail file.txt        Output last 10 lines
  tail -n 5 file.txt   Output last 5 lines
  tail -c 100 file.txt Output last 100 bytes
`)), nil
		}

		cwd := vos.Env(ctx, "PWD")
		if cwd == "" {
			cwd = "/"
		}

		// Parse options
		var lines int = 10
		var bytes int64 = -1
		var files []string

		for i := 0; i < len(args); i++ {
			arg := args[i]
			if arg == "-n" || arg == "--lines" {
				if i+1 < len(args) {
					i++
					n, err := strconv.Atoi(args[i])
					if err != nil {
						return nil, fmt.Errorf("tail: invalid number of lines: %s", args[i])
					}
					lines = n
				}
			} else if strings.HasPrefix(arg, "--lines=") {
				n, err := strconv.Atoi(strings.TrimPrefix(arg, "--lines="))
				if err != nil {
					return nil, fmt.Errorf("tail: invalid number of lines: %s", arg)
				}
				lines = n
			} else if arg == "-c" || arg == "--bytes" {
				if i+1 < len(args) {
					i++
					n, err := strconv.ParseInt(args[i], 10, 64)
					if err != nil {
						return nil, fmt.Errorf("tail: invalid number of bytes: %s", args[i])
					}
					bytes = n
				}
			} else if strings.HasPrefix(arg, "--bytes=") {
				n, err := strconv.ParseInt(strings.TrimPrefix(arg, "--bytes="), 10, 64)
				if err != nil {
					return nil, fmt.Errorf("tail: invalid number of bytes: %s", arg)
				}
				bytes = n
			} else if !strings.HasPrefix(arg, "-") {
				files = append(files, resolvePath(cwd, arg))
			}
		}

		// If no files specified, read from stdin
		if len(files) == 0 {
			if stdin == nil {
				return nil, fmt.Errorf("tail: missing file operand")
			}
			// Read from stdin
			data, err := io.ReadAll(stdin)
			if err != nil {
				return nil, fmt.Errorf("tail: read error: %w", err)
			}
			content := string(data)
			if bytes >= 0 {
				// Byte mode: take last n bytes
				start := int64(len(content)) - bytes
				if start < 0 {
					start = 0
				}
				content = content[start:]
			} else {
				// Line mode: take last n lines
				allLines := strings.Split(content, "\n")
				start := len(allLines) - lines
				if start < 0 {
					start = 0
				}
				lastLines := allLines[start:]
				if len(lastLines) > 0 {
					content = strings.Join(lastLines, "\n")
					if !strings.HasSuffix(content, "\n") {
						content += "\n"
					}
				}
			}
			return io.NopCloser(strings.NewReader(content)), nil
		}

		var results []string
		for idx, file := range files {
			rc, err := v.Open(ctx, file)
			if err != nil {
				return nil, fmt.Errorf("tail: %w", err)
			}
			defer rc.Close()

			var content string
			if bytes >= 0 {
				// Byte mode: read all and take last bytes
				data, err := io.ReadAll(rc)
				if err != nil {
					return nil, fmt.Errorf("tail: read error: %w", err)
				}
				start := int64(len(data)) - bytes
				if start < 0 {
					start = 0
				}
				content = string(data[start:])
			} else {
				// Line mode: read all lines and take last n
				scanner := bufio.NewScanner(rc)
				var allLines []string
				for scanner.Scan() {
					allLines = append(allLines, scanner.Text())
				}
				if err := scanner.Err(); err != nil {
					return nil, fmt.Errorf("tail: read error: %w", err)
				}

				start := len(allLines) - lines
				if start < 0 {
					start = 0
				}
				lastLines := allLines[start:]
				if len(lastLines) > 0 {
					content = strings.Join(lastLines, "\n") + "\n"
				}
			}

			if len(files) > 1 {
				results = append(results, fmt.Sprintf("==> %s <==", file))
			}
			results = append(results, content)
			if idx < len(files)-1 && len(files) > 1 {
				results = append(results, "")
			}
		}

		return io.NopCloser(strings.NewReader(strings.Join(results, ""))), nil
	}
}
