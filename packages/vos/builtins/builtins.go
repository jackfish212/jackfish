package builtins

import (
	"context"
	"fmt"
	"io"
	"strings"

	"jack-fish/vos"
	"jack-fish/vos/mounts"
)

func init() {
	// Auto-register this package's RegisterBuiltins function with vos
	vos.RegisterBuiltinFunc(RegisterBuiltins)
}

// ---------------------------------------------------------------------------
// Shared helpers for builtin commands
// ---------------------------------------------------------------------------

func hasFlag(args []string, flags ...string) bool {
	set := make(map[string]bool)
	for _, f := range flags {
		set[f] = true
	}
	for _, a := range args {
		if set[a] {
			return true
		}
	}
	return false
}

func resolvePath(cwd, p string) string {
	if strings.HasPrefix(p, "/") {
		return vos.CleanPath(p)
	}
	p = strings.TrimPrefix(p, "./")
	if cwd == "" || cwd == "/" {
		return vos.CleanPath("/" + p)
	}
	return vos.CleanPath(cwd + "/" + p)
}

// parseLsFlags extracts -l and -a flags from args and returns filtered args.
// Returns (showLongFormat, showAll, filteredArgs).
// Supports: -l, -a, -la, -al, -ll, -aa, etc. (any combination of l and a).
func parseLsFlags(args []string) (bool, bool, []string) {
	var showLong, showAll bool
	var filtered []string

	for _, arg := range args {
		if strings.HasPrefix(arg, "-") && arg != "-" && arg != "--" {
			// Parse flags like -l, -a, -la, -al, -ll, etc.
			flagContent := strings.TrimPrefix(arg, "-")
			for _, ch := range flagContent {
				switch ch {
				case 'l':
					showLong = true
				case 'a':
					showAll = true
				}
			}
		} else {
			filtered = append(filtered, arg)
		}
	}

	return showLong, showAll, filtered
}

// ---------------------------------------------------------------------------
// Builtin command implementations (ExecFunc)
// ---------------------------------------------------------------------------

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

func builtinWrite(v *vos.VirtualOS) mounts.ExecFunc {
	return func(ctx context.Context, args []string, stdin io.Reader) (io.ReadCloser, error) {
		if hasFlag(args, "-h", "--help") {
			return io.NopCloser(strings.NewReader("write — write content to file\nUsage: write <path> [content]\n")), nil
		}
		if len(args) == 0 {
			return nil, fmt.Errorf("write: missing path")
		}
		cwd := vos.Env(ctx, "CWD")
		if cwd == "" {
			cwd = "/"
		}
		target := resolvePath(cwd, args[0])
		var r io.Reader
		if len(args) > 1 {
			r = strings.NewReader(strings.Join(args[1:], " "))
		} else if stdin != nil {
			r = stdin
		} else {
			return nil, fmt.Errorf("write: no content (provide inline or via pipe)")
		}
		if err := v.Write(ctx, target, r); err != nil {
			return nil, fmt.Errorf("write: %w", err)
		}
		return io.NopCloser(strings.NewReader(fmt.Sprintf("wrote: %s\n", target))), nil
	}
}

func builtinStat(v *vos.VirtualOS) mounts.ExecFunc {
	return func(ctx context.Context, args []string, _ io.Reader) (io.ReadCloser, error) {
		if hasFlag(args, "-h", "--help") {
			return io.NopCloser(strings.NewReader("stat — show entry metadata\nUsage: stat <path>\n")), nil
		}
		if len(args) == 0 {
			return nil, fmt.Errorf("stat: missing path")
		}
		cwd := vos.Env(ctx, "CWD")
		if cwd == "" {
			cwd = "/"
		}
		target := resolvePath(cwd, args[0])
		entry, err := v.Stat(ctx, target)
		if err != nil {
			return nil, fmt.Errorf("stat: %w", err)
		}
		var buf strings.Builder
		fmt.Fprintf(&buf, "  Name: %s\n", entry.Name)
		fmt.Fprintf(&buf, "  Path: %s\n", entry.Path)
		fmt.Fprintf(&buf, "  Dir:  %v\n", entry.IsDir)
		fmt.Fprintf(&buf, "  Perm: %s\n", entry.Perm)
		if entry.Size > 0 {
			fmt.Fprintf(&buf, "  Size: %d\n", entry.Size)
		}
		if entry.MimeType != "" {
			fmt.Fprintf(&buf, "  Type: %s\n", entry.MimeType)
		}
		if !entry.Modified.IsZero() {
			fmt.Fprintf(&buf, "  Mod:  %s\n", entry.Modified.Format("2006-01-02 15:04:05"))
		}
		for k, v := range entry.Meta {
			fmt.Fprintf(&buf, "  %s: %s\n", k, v)
		}
		return io.NopCloser(strings.NewReader(buf.String())), nil
	}
}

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

// ---------------------------------------------------------------------------
// RegisterBuiltins
// ---------------------------------------------------------------------------

// RegisterBuiltins mounts standard VOS utilities at the given path (e.g. "/bin").
// These commands are thin wrappers around VOS operations; they read CWD from
// context (vos.Env(ctx, "CWD")) and handle -h/--help themselves.
func RegisterBuiltins(v *vos.VirtualOS, mountPath string) error {
	fs := mounts.NewFuncFS()

	fs.RegisterExecFunc("ls", builtinLs(v), mounts.FuncMeta{
		Description: "List directory entries",
		Usage:       "ls [path]",
	})
	fs.RegisterExecFunc("read", builtinRead(v), mounts.FuncMeta{
		Description: "Read file content",
		Usage:       "read <path>",
	})
	fs.RegisterExecFunc("cat", builtinRead(v), mounts.FuncMeta{
		Description: "Read file content",
		Usage:       "cat <path>",
	})
	fs.RegisterExecFunc("write", builtinWrite(v), mounts.FuncMeta{
		Description: "Write content to file",
		Usage:       "write <path> [content]",
	})
	fs.RegisterExecFunc("stat", builtinStat(v), mounts.FuncMeta{
		Description: "Show entry metadata",
		Usage:       "stat <path>",
	})
	fs.RegisterExecFunc("search", builtinSearch(v), mounts.FuncMeta{
		Description: "Cross-mount search",
		Usage:       "search <query> [--scope <path>] [--max N]",
	})
	fs.RegisterExecFunc("grep", builtinSearch(v), mounts.FuncMeta{
		Description: "Cross-mount search",
		Usage:       "grep <query> [--scope <path>] [--max N]",
	})
	fs.RegisterExecFunc("mount", builtinMount(v), mounts.FuncMeta{
		Description: "List mount points",
		Usage:       "mount",
	})

	return v.Mount(mountPath, fs)
}
