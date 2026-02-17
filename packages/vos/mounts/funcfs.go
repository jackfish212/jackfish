// Package mounts provides various filesystem providers for VOS.
//
// This file contains backward compatibility for FuncFS.
// Deprecated: Use MemFS instead, which now supports function registration.
package mounts

import "github.com/jackfish212/jackfish/vos/types"

// FuncFS is deprecated. Use MemFS instead which now supports function registration.
// This type is kept for backward compatibility.
type FuncFS = MemFS

// NewFuncFS creates a new function filesystem.
// Deprecated: Use NewMemFS instead and call RegisterFunc/RegisterExecFunc to add functions.
func NewFuncFS() *FuncFS {
	return NewMemFS(types.PermRW)
}
