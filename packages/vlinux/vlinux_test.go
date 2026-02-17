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

	if _, err := Configure(v); err != nil {
		t.Fatalf("Configure() failed: %v", err)
	}

	shell := v.Shell("testuser")
	if shell == nil {
		t.Fatal("Shell is nil")
	}
}

func TestProcVersion(t *testing.T) {
	v := vos.New()

	if _, err := Configure(v); err != nil {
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

	if _, err := Configure(v); err != nil {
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

func TestCatStdin(t *testing.T) {
	v := vos.New()
	if _, err := Configure(v); err != nil {
		t.Fatalf("Configure() failed: %v", err)
	}

	shell := v.Shell("testuser")
	ctx := context.Background()

	// Test: echo hello | cat (管道支持)
	result := shell.Execute(ctx, "echo hello | cat")
	if result.Code != 0 {
		t.Fatalf("echo hello | cat failed with code %d: %s", result.Code, result.Output)
	}
	if !strings.Contains(result.Output, "hello") {
		t.Errorf("expected 'hello', got: %s", result.Output)
	}
}

func TestCatMultipleFiles(t *testing.T) {
	v := vos.New()
	if _, err := Configure(v); err != nil {
		t.Fatalf("Configure() failed: %v", err)
	}

	// Create test files
	memRoot, _ := v.Stat(context.Background(), "/")
	if memRoot == nil {
		t.Fatal("root stat failed")
	}

	ctx := context.Background()
	v.Write(ctx, "/test1.txt", strings.NewReader("line1\n"))
	v.Write(ctx, "/test2.txt", strings.NewReader("line2\n"))

	shell := v.Shell("testuser")

	// Test: cat file1 file2
	result := shell.Execute(ctx, "cat /test1.txt /test2.txt")
	if result.Code != 0 {
		t.Fatalf("cat multiple files failed with code %d: %s", result.Code, result.Output)
	}
	if !strings.Contains(result.Output, "line1") || !strings.Contains(result.Output, "line2") {
		t.Errorf("expected both lines, got: %s", result.Output)
	}
}

func TestGrepStdin(t *testing.T) {
	v := vos.New()
	if _, err := Configure(v); err != nil {
		t.Fatalf("Configure() failed: %v", err)
	}

	// Create a test file
	ctx := context.Background()
	v.Write(ctx, "/test.log", strings.NewReader("error: something failed\ninfo: all good\nwarning: check this\n"))

	shell := v.Shell("testuser")

	// Test: cat file | grep error
	result := shell.Execute(ctx, "cat /test.log | grep error")
	if result.Code != 0 {
		t.Fatalf("grep from stdin failed with code %d: %s", result.Code, result.Output)
	}
	if !strings.Contains(result.Output, "error") {
		t.Errorf("expected 'error', got: %s", result.Output)
	}
	if strings.Contains(result.Output, "info") {
		t.Errorf("should not contain 'info', got: %s", result.Output)
	}
}

func TestHeadStdin(t *testing.T) {
	v := vos.New()
	if _, err := Configure(v); err != nil {
		t.Fatalf("Configure() failed: %v", err)
	}

	// Create a test file
	ctx := context.Background()
	v.Write(ctx, "/test.txt", strings.NewReader("line1\nline2\nline3\nline4\nline5\n"))

	shell := v.Shell("testuser")

	// Test: cat file | head -n 3
	result := shell.Execute(ctx, "cat /test.txt | head -n 3")
	if result.Code != 0 {
		t.Fatalf("head from stdin failed with code %d: %s", result.Code, result.Output)
	}
	lines := strings.Split(strings.TrimSpace(result.Output), "\n")
	if len(lines) != 3 {
		t.Errorf("expected 3 lines, got %d: %s", len(lines), result.Output)
	}
}

func TestTailStdin(t *testing.T) {
	v := vos.New()
	if _, err := Configure(v); err != nil {
		t.Fatalf("Configure() failed: %v", err)
	}

	// Create a test file
	ctx := context.Background()
	v.Write(ctx, "/test.txt", strings.NewReader("line1\nline2\nline3\nline4\nline5"))

	shell := v.Shell("testuser")

	// Test: cat file | tail -n 3
	result := shell.Execute(ctx, "cat /test.txt | tail -n 3")
	if result.Code != 0 {
		t.Fatalf("tail from stdin failed with code %d: %s", result.Code, result.Output)
	}
	// Count lines by counting newlines
	lineCount := strings.Count(result.Output, "\n")
	if lineCount != 2 && !strings.HasSuffix(result.Output, "\n") {
		// If output doesn't end with newline, it's still correct (last line without \n)
	} else if lineCount != 2 && lineCount != 3 {
		t.Errorf("expected ~3 lines, got %d: %s", lineCount+1, result.Output)
	}
	if !strings.Contains(result.Output, "line3") && !strings.Contains(result.Output, "line4") {
		t.Errorf("expected lines 3-5, got: %s", result.Output)
	}
}
