package vlinux

import (
	"context"
	"testing"

	"github.com/jackfish212/jackfish/vos"
)

func TestMountRootFS(t *testing.T) {
	v := vos.New()

	memRoot, err := MountRootFS(v)
	if err != nil {
		t.Fatalf("MountRootFS() failed: %v", err)
	}

	if memRoot == nil {
		t.Fatal("MemFS is nil")
	}

	// Check root directory exists
	ctx := context.Background()
	entries, err := v.List(ctx, "/", vos.ListOpts{})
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

func TestConfigure(t *testing.T) {
	v := vos.New()

	if err := Configure(v); err != nil {
		t.Fatalf("Configure() failed: %v", err)
	}

	shell := v.Shell("testuser")
	if shell == nil {
		t.Fatal("Shell is nil")
	}
}
