// Package vlinux provides a virtual Linux filesystem built on VOS.
// It initializes a standard Linux directory structure (/bin, /usr, /etc, /home, etc.)
// and registers standard Linux commands as builtins.
package vlinux

import (
	"github.com/jackfish212/jackfish/vlinux/builtins"
	"github.com/jackfish212/jackfish/vos"
	"github.com/jackfish212/jackfish/vos/mounts"
)

// VLinux represents a virtual Linux filesystem.
type VLinux struct {
	vos     *vos.VirtualOS
	memRoot *mounts.MemFS
}

// New creates a new VLinux instance with standard Linux directory structure.
func New() (*VLinux, error) {
	v := vos.New()
	memRoot := mounts.NewMemFS(vos.PermRW)

	// Mount root filesystem (/)
	if err := v.Mount("/", memRoot); err != nil {
		return nil, err
	}

	vlinux := &VLinux{
		vos:     v,
		memRoot: memRoot,
	}

	// Initialize standard Linux directory structure
	if err := vlinux.initRootFS(); err != nil {
		return nil, err
	}

	// Register builtins at /bin
	if err := builtins.RegisterBuiltins(v, "/bin"); err != nil {
		return nil, err
	}

	return vlinux, nil
}

// VirtualOS returns the underlying VOS instance.
func (v *VLinux) VirtualOS() *vos.VirtualOS {
	return v.vos
}

// Shell creates a new shell for this VLinux instance.
func (v *VLinux) Shell(user string) *vos.Shell {
	return v.vos.Shell(user)
}

// initRootFS creates the standard Linux directory structure.
func (v *VLinux) initRootFS() error {
	// Create standard Linux directories using MemFS AddDir
	dirs := []string{
		"bin",
		"sbin",
		"usr",
		"usr/bin",
		"usr/sbin",
		"usr/local/bin",
		"etc",
		"home",
		"root",
		"tmp",
		"var",
		"var/log",
		"var/tmp",
		"proc",
		"dev",
		"sys",
	}

	for _, dir := range dirs {
		v.memRoot.AddDir(dir)
	}

	return nil
}
