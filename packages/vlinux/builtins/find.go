package builtins

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/jackfish212/jackfish/vos"
	"github.com/jackfish212/jackfish/vos/mounts"
)

// builtinFind creates an ExecFunc for the find command.
func builtinFind(v *vos.VirtualOS) mounts.ExecFunc {
	return func(ctx context.Context, args []string, _ io.Reader) (io.ReadCloser, error) {
		if hasFlag(args, "-h", "--help") {
			return io.NopCloser(strings.NewReader(`find — search for files in a directory hierarchy
Usage: find [path...] [expression]

Expressions:
  -name PATTERN   File name matches glob pattern (supports * and ?)
  -type c         File type: f (regular file), d (directory)
  -path PATTERN   Path matches glob pattern
  -maxdepth N     Descend at most N levels
  -mindepth N     Descend at least N levels

Examples:
  find . -name "*.md"
  find /docs -type d
  find . -type f -name "*.go" -maxdepth 2
`)), nil
		}

		cwd := vos.Env(ctx, "PWD")
		if cwd == "" {
			cwd = "/"
		}

		// Parse find options
		opts := findOptions{
			name:     "",
			fileType: "",
			path:     "",
			maxDepth: -1,
			minDepth: 0,
		}

		// Determine search path (first non-flag argument)
		searchPath := cwd
		var remainingArgs []string

		for i := 0; i < len(args); i++ {
			arg := args[i]
			if strings.HasPrefix(arg, "-") && arg != "-" && arg != "--" {
				// Combined flags like -name
				switch arg {
				case "-name":
					if i+1 < len(args) {
						i++
						opts.name = args[i]
					}
				case "-type":
					if i+1 < len(args) {
						i++
						opts.fileType = args[i]
					}
				case "-path":
					if i+1 < len(args) {
						i++
						opts.path = args[i]
					}
				case "-maxdepth":
					if i+1 < len(args) {
						i++
						fmt.Sscanf(args[i], "%d", &opts.maxDepth)
					}
				case "-mindepth":
					if i+1 < len(args) {
						i++
						fmt.Sscanf(args[i], "%d", &opts.minDepth)
					}
				}
			} else if !strings.HasPrefix(arg, "-") {
				// This is the search path
				searchPath = resolvePath(cwd, arg)
				// Everything after this is expression (but we handle expressions inline)
				remainingArgs = args[i+1:]
				break
			}
		}

		// Parse remaining args as expressions
		for i := 0; i < len(remainingArgs); i++ {
			arg := remainingArgs[i]
			switch arg {
			case "-name":
				if i+1 < len(remainingArgs) {
					i++
					opts.name = remainingArgs[i]
				}
			case "-type":
				if i+1 < len(remainingArgs) {
					i++
					opts.fileType = remainingArgs[i]
				}
			case "-path":
				if i+1 < len(remainingArgs) {
					i++
					opts.path = remainingArgs[i]
				}
			case "-maxdepth":
				if i+1 < len(remainingArgs) {
					i++
					fmt.Sscanf(remainingArgs[i], "%d", &opts.maxDepth)
				}
			case "-mindepth":
				if i+1 < len(remainingArgs) {
					i++
					fmt.Sscanf(remainingArgs[i], "%d", &opts.minDepth)
				}
			}
		}

		// Perform the search
		var results []string
		err := findRecursive(ctx, v, searchPath, 0, opts, &results)
		if err != nil {
			return nil, fmt.Errorf("find: %w", err)
		}

		if len(results) == 0 {
			return io.NopCloser(strings.NewReader("")), nil
		}

		return io.NopCloser(strings.NewReader(strings.Join(results, "\n") + "\n")), nil
	}
}

type findOptions struct {
	name     string
	fileType string
	path     string
	maxDepth int
	minDepth int
}

// findRecursive recursively searches the directory tree
func findRecursive(ctx context.Context, v *vos.VirtualOS, dir string, depth int, opts findOptions, results *[]string) error {
	// Check depth constraints
	if opts.maxDepth >= 0 && depth > opts.maxDepth {
		return nil
	}
	if depth < opts.minDepth {
		// Still descend, but don't add to results
	} else if depth >= opts.minDepth {
		// Check if current entry matches criteria
		entry, err := v.Stat(ctx, dir)
		if err != nil {
			// Can't stat this entry, skip
			return nil
		}

		if matchesFindCriteria(entry, opts) {
			*results = append(*results, dir)
		}
	}

	// If it's a directory, list children
	if entry, err := v.Stat(ctx, dir); err == nil && entry.IsDir {
		entries, err := v.List(ctx, dir, vos.ListOpts{})
		if err != nil {
			return nil
		}

		for _, e := range entries {
			childPath := dir
			if !strings.HasSuffix(dir, "/") {
				childPath += "/"
			}
			childPath += e.Name

			if err := findRecursive(ctx, v, childPath, depth+1, opts, results); err != nil {
				return err
			}
		}
	}

	return nil
}

// matchesFindCriteria checks if an entry matches the find options
func matchesFindCriteria(entry *vos.Entry, opts findOptions) bool {
	// Check -type
	if opts.fileType != "" {
		switch opts.fileType {
		case "f":
			if entry.IsDir {
				return false
			}
		case "d":
			if !entry.IsDir {
				return false
			}
		}
	}

	// Check -name (matches against basename)
	if opts.name != "" {
		matched, err := filepath.Match(opts.name, entry.Name)
		if err != nil {
			// Invalid pattern
			return false
		}
		if !matched {
			return false
		}
	}

	// Check -path (matches against full path)
	if opts.path != "" {
		matched, err := filepath.Match(opts.path, entry.Path)
		if err != nil {
			return false
		}
		if !matched {
			return false
		}
	}

	return true
}
