// Package vlinux provides configuration functions for a virtual Linux filesystem built on VOS.
// It initializes a standard Linux directory structure (/bin, /usr, /etc, /home, etc.)
// and registers standard Linux commands as builtins.
package vlinux

import (
	"log/slog"

	"github.com/jackfish212/jackfish/vlinux/builtins"
	"github.com/jackfish212/jackfish/vos"
	"github.com/jackfish212/jackfish/vos/mounts"
)

// Default PATH for the shell
const defaultPath = "/usr/bin:/sbin"

// MountRootFS mounts a root filesystem with standard Linux directory structure
// at "/" on the given VirtualOS. Returns the MemFS provider for further customization.
func MountRootFS(v *vos.VirtualOS) (*mounts.MemFS, error) {
	memRoot := mounts.NewMemFS(vos.PermRW)

	// Mount root filesystem (/)
	if err := v.Mount("/", memRoot); err != nil {
		return nil, err
	}

	// Create standard Linux directories using MemFS AddDir
	dirs := []string{
		"bin",
		"sbin",
		"usr",
		"usr/bin",
		"usr/sbin",
		"usr/local/bin",
		"etc",
		"etc/cron.d",
		"home",
		"root",
		"tmp",
		"run",
		"var",
		"var/log",
		"var/tmp",
		"var/spool",
		"var/spool/cron",
		"dev",
		"sys",
		"proc",
	}

	for _, dir := range dirs {
		memRoot.AddDir(dir)
	}

	// Create /etc/profile with default PATH
	profileContent := "export PATH=" + defaultPath + "\n"
	memRoot.AddFile("etc/profile", []byte(profileContent), vos.PermRO)

	return memRoot, nil
}

// RegisterBuiltins registers standard Linux commands as builtins at /bin.
func RegisterBuiltins(v *vos.VirtualOS) error {
	return builtins.RegisterBuiltins(v, "/usr/bin")
}

// Configure configures a VirtualOS with standard Linux filesystem structure
// and registers builtins. This is a convenience function that combines
// MountRootFS, MountProc, and RegisterBuiltins.
// Returns the root MemFS for further customization.
func Configure(v *vos.VirtualOS) (*mounts.MemFS, error) {
	slog.Debug("vlinux: starting configuration")
	rootFS, err := MountRootFS(v)
	if err != nil {
		slog.Error("vlinux: failed to mount root filesystem", "error", err)
		return nil, err
	}
	slog.Info("vlinux: root filesystem mounted successfully")

	if err := MountProc(v); err != nil {
		slog.Error("vlinux: failed to mount /proc", "error", err)
		return nil, err
	}
	slog.Info("vlinux: /proc mounted successfully")

	if err := RegisterBuiltins(v); err != nil {
		slog.Error("vlinux: failed to register builtins", "error", err)
		return nil, err
	}
	slog.Info("vlinux: builtins registered successfully")
	slog.Debug("vlinux: configuration complete")
	return rootFS, nil
}
