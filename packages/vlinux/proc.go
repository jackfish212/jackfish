package vlinux

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"sync"

	"github.com/jackfish212/jackfish/vlinux/version"
	"github.com/jackfish212/jackfish/vos"
	"github.com/jackfish212/jackfish/vos/types"
)

// ProcProvider implements a dynamic /proc filesystem
type ProcProvider struct {
	mu    sync.RWMutex
	files map[string]*procFile
}

type procFile struct {
	content func() string
	perm    vos.Perm
	entry   *vos.Entry
}

// NewProcProvider creates a new /proc filesystem provider
func NewProcProvider() *ProcProvider {
	p := &ProcProvider{
		files: make(map[string]*procFile),
	}

	// Register standard /proc files
	p.register("version", func() string {
		return version.GetVersion().ProcVersion()
	}, vos.PermRO)

	return p
}

func (p *ProcProvider) register(name string, content func() string, perm vos.Perm) {
	p.files[name] = &procFile{
		content: content,
		perm:    perm,
		entry: &vos.Entry{
			Name: name,
			Perm: perm,
		},
	}
}

// Stat returns file information for a path in /proc
func (p *ProcProvider) Stat(ctx context.Context, path string) (*vos.Entry, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()

	// Root directory
	if path == "" || path == "/" || path == "." {
		return &vos.Entry{
			Name:  "proc",
			IsDir: true,
			Perm:  vos.PermRO,
		}, nil
	}

	// Remove leading slash
	path = trimSlash(path)

	if f, ok := p.files[path]; ok {
		return f.entry, nil
	}

	return nil, fmt.Errorf("proc: %s: no such file", path)
}

// List lists entries in /proc
func (p *ProcProvider) List(ctx context.Context, path string, _ vos.ListOpts) ([]vos.Entry, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()

	// Only root is listable
	if path != "" && path != "/" && path != "." {
		return nil, fmt.Errorf("proc: %s: not a directory", path)
	}

	entries := make([]vos.Entry, 0, len(p.files))
	for name, f := range p.files {
		entries = append(entries, vos.Entry{
			Name: name,
			Perm: f.perm,
		})
	}

	return entries, nil
}

// Open opens a file in /proc
func (p *ProcProvider) Open(ctx context.Context, path string) (vos.File, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()

	path = trimSlash(path)

	if f, ok := p.files[path]; ok {
		content := f.content()
		return types.NewFile(path, f.entry, io.NopCloser(bytes.NewReader([]byte(content)))), nil
	}

	return nil, fmt.Errorf("proc: %s: no such file", path)
}

// MountProc mounts the /proc filesystem on the VirtualOS
func MountProc(v *vos.VirtualOS) error {
	return v.Mount("/proc", NewProcProvider())
}

func trimSlash(s string) string {
	if len(s) > 0 && s[0] == '/' {
		return s[1:]
	}
	return s
}
