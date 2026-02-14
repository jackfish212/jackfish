// Package mounts provides built-in Mount implementations for VOS.
package mounts

import "strings"

// normPath strips leading/trailing slashes from a mount-internal path.
// Within a mount, paths are always relative (no leading "/").
func normPath(p string) string {
	p = strings.TrimPrefix(p, "/")
	p = strings.TrimSuffix(p, "/")
	return p
}

// baseName returns the last component of a path.
func baseName(p string) string {
	if p == "" || p == "/" {
		return "/"
	}
	idx := strings.LastIndexByte(p, '/')
	if idx < 0 {
		return p
	}
	return p[idx+1:]
}
