package builtins

import (
	"strings"

	"github.com/jackfish212/jackfish/vos"
)

// hasFlag checks if any of the given flags are present in args.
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

// resolvePath resolves a relative path against cwd.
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
