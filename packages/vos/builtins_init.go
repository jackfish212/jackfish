package vos

import (
	"fmt"
)

// BuiltinRegistrar is a function that registers built-in commands to a VirtualOS.
// This allows external packages (like builtins) to register themselves without
// creating import cycles.
type BuiltinRegistrar func(v *VirtualOS, mountPath string) error

var builtinRegistrar BuiltinRegistrar

// RegisterBuiltinFunc sets the global builtin registration function.
// This is typically called from the init() of an external package.
func RegisterBuiltinFunc(fn BuiltinRegistrar) {
	builtinRegistrar = fn
}

// AutoRegisterBuiltins registers built-in commands if a registrar has been set
// and the path is not already mounted. Returns true if registration was performed.
func (v *VirtualOS) AutoRegisterBuiltins(mountPath string) (bool, error) {
	if builtinRegistrar == nil {
		return false, nil
	}
	mountPath = CleanPath(mountPath)

	// Check if path is already mounted by checking all mount points
	for _, p := range v.mounts.All() {
		if p == mountPath {
			// Already mounted
			return false, nil
		}
	}

	err := builtinRegistrar(v, mountPath)
	if err != nil {
		return false, fmt.Errorf("auto-register builtins: %w", err)
	}
	return true, nil
}

// BuiltinFSRegistrar is a function that registers builtin filesystem (like /run) to a VirtualOS.
// This allows external packages to register /run without creating import cycles.
type BuiltinFSRegistrar func(v *VirtualOS) error

var builtinFSRegistrar BuiltinFSRegistrar

// RegisterBuiltinFSFunc sets the global builtin filesystem registration function.
// This is typically called from the init() of an external package.
func RegisterBuiltinFSFunc(fn BuiltinFSRegistrar) {
	builtinFSRegistrar = fn
}

// AutoRegisterBuiltinFS registers builtin filesystem if a registrar has been set.
// Returns true if registration was performed.
// It skips if /run is already mounted.
func (v *VirtualOS) AutoRegisterBuiltinFS() (bool, error) {
	if builtinFSRegistrar == nil {
		return false, nil
	}
	// Check if /run is already mounted
	for _, p := range v.mounts.All() {
		if p == "/run" {
			// Already mounted
			return false, nil
		}
	}
	err := builtinFSRegistrar(v)
	if err != nil {
		return false, fmt.Errorf("auto-register builtin fs: %w", err)
	}
	return true, nil
}
