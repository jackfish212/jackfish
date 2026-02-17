package builtins

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/jackfish212/jackfish/vlinux/version"
	"github.com/jackfish212/jackfish/vos/mounts"
)

// builtinUname implements the uname command
func builtinUname() mounts.ExecFunc {
	return func(ctx context.Context, args []string, _ io.Reader) (io.ReadCloser, error) {
		if hasFlag(args, "-h", "--help") {
			return io.NopCloser(strings.NewReader(`uname — print system information

Usage: uname [OPTION]...

Print certain system information.

Options:
  -a, --all       print all information
  -s, --kernel-name    print the kernel name
  -n, --nodename       print the network node hostname
  -r, --kernel-release print the kernel release
  -v, --kernel-version print the kernel version
  -m, --machine        print the machine hardware name

`)), nil
		}

		info := version.GetVersion().Uname()

		// Parse flags
		showAll := hasFlag(args, "-a", "--all")
		showSysName := hasFlag(args, "-s", "--kernel-name")
		showNodeName := hasFlag(args, "-n", "--nodename")
		showRelease := hasFlag(args, "-r", "--kernel-release")
		showVersion := hasFlag(args, "-v", "--kernel-version")
		showMachine := hasFlag(args, "-m", "--machine")

		// Default behavior: if no flags specified, show sysname (like Linux uname)
		noFlags := !showAll && !showSysName && !showNodeName && !showRelease && !showVersion && !showMachine
		if noFlags {
			showSysName = true
		}

		var parts []string

		if showAll {
			// -a shows everything in order: sysname nodename release version machine
			parts = []string{
				info.SysName,
				info.NodeName,
				info.Release,
				info.Version,
				info.Machine,
			}
		} else {
			if showSysName {
				parts = append(parts, info.SysName)
			}
			if showNodeName {
				parts = append(parts, info.NodeName)
			}
			if showRelease {
				parts = append(parts, info.Release)
			}
			if showVersion {
				parts = append(parts, info.Version)
			}
			if showMachine {
				parts = append(parts, info.Machine)
			}
		}

		return io.NopCloser(strings.NewReader(fmt.Sprintf("%s\n", strings.Join(parts, " ")))), nil
	}
}
