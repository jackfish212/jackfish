package vlinux

import (
	"context"
	"testing"

	"github.com/jackfish212/jackfish/vos"
)

func TestVLinux_New(t *testing.T) {
	vlinux, err := New()
	if err != nil {
		t.Fatalf("New() failed: %v", err)
	}

	if vlinux.vos == nil {
		t.Fatal("VirtualOS is nil")
	}

	// Check root directory exists
	ctx := context.Background()
	entries, err := vlinux.vos.List(ctx, "/", vos.ListOpts{})
	if err != nil {
		t.Fatalf("List / failed: %v", err)
	}

	// Should have at least bin, etc, tmp, etc.
	var dirs []string
	for _, e := range entries {
		dirs = append(dirs, e.Name)
	}

	// Check for expected directories
	expected := map[string]bool{
		"bin": true, "etc": true, "home": true, "tmp": true, "usr": true,
	}
	for _, dir := range dirs {
		delete(expected, dir)
	}
	if len(expected) > 0 {
		t.Errorf("Missing directories: %v", expected)
	}
}

func TestVLinux_Shell(t *testing.T) {
	vlinux, err := New()
	if err != nil {
		t.Fatalf("New() failed: %v", err)
	}

	shell := vlinux.Shell("testuser")
	if shell == nil {
		t.Fatal("Shell is nil")
	}
}
