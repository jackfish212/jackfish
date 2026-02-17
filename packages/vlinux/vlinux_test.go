package vlinux

import (
	"context"
	"io"
	"strings"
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

func TestProcVersion(t *testing.T) {
	v := vos.New()

	if err := Configure(v); err != nil {
		t.Fatalf("Configure() failed: %v", err)
	}

	ctx := context.Background()

	// Check /proc exists
	entry, err := v.Stat(ctx, "/proc")
	if err != nil {
		t.Fatalf("Stat /proc failed: %v", err)
	}
	if !entry.IsDir {
		t.Error("/proc should be a directory")
	}

	// Check /proc/version exists
	entry, err = v.Stat(ctx, "/proc/version")
	if err != nil {
		t.Fatalf("Stat /proc/version failed: %v", err)
	}
	if entry.IsDir {
		t.Error("/proc/version should be a file")
	}

	// Read /proc/version
	file, err := v.Open(ctx, "/proc/version")
	if err != nil {
		t.Fatalf("Open /proc/version failed: %v", err)
	}
	defer file.Close()

	content, err := io.ReadAll(file)
	if err != nil {
		t.Fatalf("Read /proc/version failed: %v", err)
	}

	contentStr := string(content)
	if !strings.Contains(contentStr, "Jack-Fish") {
		t.Errorf("/proc/version should contain 'Jack-Fish', got: %s", contentStr)
	}
}

func TestUnameCommand(t *testing.T) {
	v := vos.New()

	if err := Configure(v); err != nil {
		t.Fatalf("Configure() failed: %v", err)
	}

	shell := v.Shell("testuser")
	ctx := context.Background()

	// Test uname -a
	result := shell.Execute(ctx, "uname -a")
	if result.Code != 0 {
		t.Fatalf("uname -a failed with code %d: %s", result.Code, result.Output)
	}

	if !strings.Contains(result.Output, "Jack-Fish") {
		t.Errorf("uname -a should contain 'Jack-Fish', got: %s", result.Output)
	}

	// Test uname -r (kernel release = version)
	result = shell.Execute(ctx, "uname -r")
	if result.Code != 0 {
		t.Fatalf("uname -r failed with code %d: %s", result.Code, result.Output)
	}
}
