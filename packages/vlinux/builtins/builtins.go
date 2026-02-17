package builtins

import (
	"github.com/jackfish212/jackfish/vos"
	"github.com/jackfish212/jackfish/vos/mounts"
)

// RegisterBuiltins mounts standard VOS utilities at the given path (e.g. "/bin").
// These commands are thin wrappers around VOS operations; they read PWD from
// context (vos.Env(ctx, "PWD")) and handle -h/--help themselves.
func RegisterBuiltins(v *vos.VirtualOS, mountPath string) error {
	fs := mounts.NewMemFS(vos.PermRW)

	fs.AddExecFunc("ls", builtinLs(v), mounts.FuncMeta{
		Description: "List directory entries",
		Usage:       "ls [path]",
	})
	fs.AddExecFunc("read", builtinRead(v), mounts.FuncMeta{
		Description: "Read file content",
		Usage:       "read <path>",
	})
	fs.AddExecFunc("cat", builtinRead(v), mounts.FuncMeta{
		Description: "Read file content",
		Usage:       "cat <path>",
	})
	fs.AddExecFunc("write", builtinWrite(v), mounts.FuncMeta{
		Description: "Write content to file",
		Usage:       "write <path> [content]",
	})
	fs.AddExecFunc("stat", builtinStat(v), mounts.FuncMeta{
		Description: "Show entry metadata",
		Usage:       "stat <path>",
	})
	fs.AddExecFunc("search", builtinSearch(v), mounts.FuncMeta{
		Description: "Cross-mount search",
		Usage:       "search <query> [--scope <path>] [--max N]",
	})
	fs.AddExecFunc("grep", builtinSearch(v), mounts.FuncMeta{
		Description: "Cross-mount search",
		Usage:       "grep <query> [--scope <path>] [--max N]",
	})
	fs.AddExecFunc("mount", builtinMount(v), mounts.FuncMeta{
		Description: "List mount points",
		Usage:       "mount",
	})
	fs.AddExecFunc("which", builtinWhich(v), mounts.FuncMeta{
		Description: "Show full path of command",
		Usage:       "which <command>...",
	})
	fs.AddExecFunc("find", builtinFind(v), mounts.FuncMeta{
		Description: "Search for files in a directory hierarchy",
		Usage:       "find [path] [-name PATTERN] [-type f|d] [-maxdepth N]",
	})
	fs.AddExecFunc("head", builtinHead(v), mounts.FuncMeta{
		Description: "Output the first part of files",
		Usage:       "head [-n LINES | -c BYTES] [FILE]...",
	})
	fs.AddExecFunc("tail", builtinTail(v), mounts.FuncMeta{
		Description: "Output the last part of files",
		Usage:       "tail [-n LINES | -c BYTES] [FILE]...",
	})
	fs.AddExecFunc("mkdir", builtinMkdir(v), mounts.FuncMeta{
		Description: "Create directories",
		Usage:       "mkdir [-p] <path>...",
	})
	fs.AddExecFunc("rm", builtinRm(v), mounts.FuncMeta{
		Description: "Remove files or directories",
		Usage:       "rm [-r|-rf] <path>...",
	})
	fs.AddExecFunc("mv", builtinMv(v), mounts.FuncMeta{
		Description: "Move (rename) files",
		Usage:       "mv <source> <dest>",
	})
	fs.AddExecFunc("uname", builtinUname(), mounts.FuncMeta{
		Description: "Print system information",
		Usage:       "uname [-a|-s|-n|-r|-v|-m]",
	})
	fs.AddExecFunc("memo", builtinMemo(v), mounts.FuncMeta{
		Description: "Agent memory management (daily logs, topics, facts, search)",
		Usage:       "memo <add|today|recent|topic|topics|set|get|facts|search|summary> [args...]",
	})

	return v.Mount(mountPath, fs)
}

// RegisterBuiltinsOnFS registers standard VOS utilities on the given MemFS at /usr/bin.
// This is used when you want to register builtins directly on the root filesystem.
func RegisterBuiltinsOnFS(v *vos.VirtualOS, fs *mounts.MemFS) error {
	fs.AddExecFunc("usr/bin/ls", builtinLs(v), mounts.FuncMeta{
		Description: "List directory entries",
		Usage:       "ls [path]",
	})
	fs.AddExecFunc("usr/bin/read", builtinRead(v), mounts.FuncMeta{
		Description: "Read file content",
		Usage:       "read <path>",
	})
	fs.AddExecFunc("usr/bin/cat", builtinRead(v), mounts.FuncMeta{
		Description: "Read file content",
		Usage:       "cat <path>",
	})
	fs.AddExecFunc("usr/bin/write", builtinWrite(v), mounts.FuncMeta{
		Description: "Write content to file",
		Usage:       "write <path> [content]",
	})
	fs.AddExecFunc("usr/bin/stat", builtinStat(v), mounts.FuncMeta{
		Description: "Show entry metadata",
		Usage:       "stat <path>",
	})
	fs.AddExecFunc("usr/bin/search", builtinSearch(v), mounts.FuncMeta{
		Description: "Cross-mount search",
		Usage:       "search <query> [--scope <path>] [--max N]",
	})
	fs.AddExecFunc("usr/bin/grep", builtinSearch(v), mounts.FuncMeta{
		Description: "Cross-mount search",
		Usage:       "grep <query> [--scope <path>] [--max N]",
	})
	fs.AddExecFunc("usr/bin/mount", builtinMount(v), mounts.FuncMeta{
		Description: "List mount points",
		Usage:       "mount",
	})
	fs.AddExecFunc("usr/bin/which", builtinWhich(v), mounts.FuncMeta{
		Description: "Show full path of command",
		Usage:       "which <command>...",
	})
	fs.AddExecFunc("usr/bin/find", builtinFind(v), mounts.FuncMeta{
		Description: "Search for files in a directory hierarchy",
		Usage:       "find [path] [-name PATTERN] [-type f|d] [-maxdepth N]",
	})
	fs.AddExecFunc("usr/bin/head", builtinHead(v), mounts.FuncMeta{
		Description: "Output the first part of files",
		Usage:       "head [-n LINES | -c BYTES] [FILE]...",
	})
	fs.AddExecFunc("usr/bin/tail", builtinTail(v), mounts.FuncMeta{
		Description: "Output the last part of files",
		Usage:       "tail [-n LINES | -c BYTES] [FILE]...",
	})
	fs.AddExecFunc("usr/bin/mkdir", builtinMkdir(v), mounts.FuncMeta{
		Description: "Create directories",
		Usage:       "mkdir [-p] <path>...",
	})
	fs.AddExecFunc("usr/bin/rm", builtinRm(v), mounts.FuncMeta{
		Description: "Remove files or directories",
		Usage:       "rm [-r|-rf] <path>...",
	})
	fs.AddExecFunc("usr/bin/mv", builtinMv(v), mounts.FuncMeta{
		Description: "Move (rename) files",
		Usage:       "mv <source> <dest>",
	})
	fs.AddExecFunc("usr/bin/uname", builtinUname(), mounts.FuncMeta{
		Description: "Print system information",
		Usage:       "uname [-a|-s|-n|-r|-v|-m]",
	})
	fs.AddExecFunc("usr/bin/memo", builtinMemo(v), mounts.FuncMeta{
		Description: "Agent memory management (daily logs, topics, facts, search)",
		Usage:       "memo <add|today|recent|topic|topics|set|get|facts|search|summary> [args...]",
	})

	return nil
}
