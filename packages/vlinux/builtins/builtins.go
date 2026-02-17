package builtins

import (
	"github.com/jackfish212/jackfish/vos"
	"github.com/jackfish212/jackfish/vos/mounts"
)

// RegisterBuiltins mounts standard VOS utilities at the given path (e.g. "/bin").
// These commands are thin wrappers around VOS operations; they read PWD from
// context (vos.Env(ctx, "PWD")) and handle -h/--help themselves.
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
	fs.RegisterExecFunc("which", builtinWhich(v), mounts.FuncMeta{
		Description: "Show full path of command",
		Usage:       "which <command>...",
	})
	fs.RegisterExecFunc("find", builtinFind(v), mounts.FuncMeta{
		Description: "Search for files in a directory hierarchy",
		Usage:       "find [path] [-name PATTERN] [-type f|d] [-maxdepth N]",
	})
	fs.RegisterExecFunc("head", builtinHead(v), mounts.FuncMeta{
		Description: "Output the first part of files",
		Usage:       "head [-n LINES | -c BYTES] [FILE]...",
	})
	fs.RegisterExecFunc("tail", builtinTail(v), mounts.FuncMeta{
		Description: "Output the last part of files",
		Usage:       "tail [-n LINES | -c BYTES] [FILE]...",
	})
	fs.RegisterExecFunc("mkdir", builtinMkdir(v), mounts.FuncMeta{
		Description: "Create directories",
		Usage:       "mkdir [-p] <path>...",
	})
	fs.RegisterExecFunc("rm", builtinRm(v), mounts.FuncMeta{
		Description: "Remove files or directories",
		Usage:       "rm [-r|-rf] <path>...",
	})
	fs.RegisterExecFunc("mv", builtinMv(v), mounts.FuncMeta{
		Description: "Move (rename) files",
		Usage:       "mv <source> <dest>",
	})
	fs.RegisterExecFunc("uname", builtinUname(), mounts.FuncMeta{
		Description: "Print system information",
		Usage:       "uname [-a|-s|-n|-r|-v|-m]",
	})
	fs.RegisterExecFunc("memo", builtinMemo(v), mounts.FuncMeta{
		Description: "Agent memory management (daily logs, topics, facts, search)",
		Usage:       "memo <add|today|recent|topic|topics|set|get|facts|search|summary> [args...]",
	})

	return v.Mount(mountPath, fs)
}
