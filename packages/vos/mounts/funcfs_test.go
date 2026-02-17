package mounts

import (
	"context"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/jackfish212/jackfish/vos"
	"github.com/jackfish212/jackfish/vos/types"
)

// TestFuncFS_RegisterAndExecuteFunction 验证用户希望注册一个 Go 函数为 binary 并执行它。
// 用户故事：用户想要直接在 VOS 中注册自己的 Go 函数，以便通过命令行调用它们。
func TestFuncFS_RegisterAndExecuteFunction(t *testing.T) {
	ctx := context.Background()

	// 用户创建一个 FuncFS provider
	fs := NewFuncFS()

	// 用户注册一个简单的函数用于打招呼
	greetFn := func(ctx context.Context, args []string, stdin string) (string, error) {
		name := "World"
		if len(args) > 0 {
			name = strings.Join(args, " ")
		}
		return "Hello, " + name + "!\n", nil
	}

	fs.RegisterFunc("greet", greetFn, FuncMeta{
		Description: "Greet someone",
	})

	// 用户希望这个函数出现在列表中
	entries, err := fs.List(ctx, "", types.ListOpts{})
	if err != nil {
		t.Fatalf("列出函数失败: %v", err)
	}
	if len(entries) != 1 {
		t.Errorf("期望1个函数，实际 %d", len(entries))
	}
	if entries[0].Name != "greet" {
		t.Errorf("函数名错误，期望 greet，实际 %q", entries[0].Name)
	}
	if !entries[0].Perm.CanExec() {
		t.Error("函数应该是可执行的")
	}
	if entries[0].Meta["kind"] != "func" {
		t.Errorf("kind 应该是 func，实际 %q", entries[0].Meta["kind"])
	}

	// 用户希望可以查询函数的元数据
	entry, err := fs.Stat(ctx, "greet")
	if err != nil {
		t.Fatalf("查询函数失败: %v", err)
	}
	if entry.Name != "greet" {
		t.Errorf("函数名错误，期望 greet，实际 %q", entry.Name)
	}
	if !entry.Perm.CanExec() {
		t.Error("函数应该是可执行的")
	}

	// 用户希望可以执行不带参数的函数
	rc, err := fs.Exec(ctx, "greet", []string{}, nil)
	if err != nil {
		t.Fatalf("执行函数失败: %v", err)
	}
	result, err := io.ReadAll(rc)
	rc.Close()
	if err != nil {
		t.Fatalf("读取结果失败: %v", err)
	}
	if string(result) != "Hello, World!\n" {
		t.Errorf("结果错误，期望 'Hello, World!\\n'，实际 %q", string(result))
	}

	// 用户希望可以执行带参数的函数
	rc, err = fs.Exec(ctx, "greet", []string{"Alice", "Bob"}, nil)
	if err != nil {
		t.Fatalf("执行函数失败: %v", err)
	}
	result, err = io.ReadAll(rc)
	rc.Close()
	if err != nil {
		t.Fatalf("读取结果失败: %v", err)
	}
	if string(result) != "Hello, Alice Bob!\n" {
		t.Errorf("结果错误，期望 'Hello, Alice Bob!\\n'，实际 %q", string(result))
	}
}

// TestFuncFS_ReadBinaryForHelp 验证用户希望读取 binary 获取帮助信息。
// 用户故事：用户想要了解某个函数的用途和使用方法。
func TestFuncFS_ReadBinaryForHelp(t *testing.T) {
	ctx := context.Background()

	fs := NewFuncFS()

	// 用户注册一个带有元数据的函数
	fs.RegisterFunc("calculate", func(ctx context.Context, args []string, stdin string) (string, error) {
		return "42\n", nil
	}, FuncMeta{
		Description: "Calculate the answer to life",
		Usage:       "calculate [--verbose]",
	})

	// 用户希望读取函数获取帮助文本
	rc, err := fs.Open(ctx, "calculate")
	if err != nil {
		t.Fatalf("打开函数失败: %v", err)
	}
	result, err := io.ReadAll(rc)
	rc.Close()
	if err != nil {
		t.Fatalf("读取帮助失败: %v", err)
	}
	help := string(result)

	if !strings.Contains(help, "calculate") {
		t.Errorf("帮助文本应该包含函数名 'calculate'，实际: %q", help)
	}
	if !strings.Contains(help, "Calculate the answer to life") {
		t.Errorf("帮助文本应该包含描述，实际: %q", help)
	}
	if !strings.Contains(help, "Usage: calculate [--verbose]") {
		t.Errorf("帮助文本应该包含用法，实际: %q", help)
	}
}

// TestFuncFS_RegisterMultipleFunctionsViaVOS 验证用户希望注册多个函数并通过 VOS 执行。
// 用户故事：用户想要注册一组相关的工具函数，并通过统一的 VOS 接口调用它们。
func TestFuncFS_RegisterMultipleFunctionsViaVOS(t *testing.T) {
	ctx := context.Background()

	v, _ := vos.StartVOS()
	fs := NewFuncFS()

	// 用户注册多个函数
	fs.RegisterFunc("echo", func(ctx context.Context, args []string, stdin string) (string, error) {
		return strings.Join(args, " ") + "\n", nil
	}, FuncMeta{
		Description: "Echo arguments back",
	})

	fs.RegisterFunc("reverse", func(ctx context.Context, args []string, stdin string) (string, error) {
		input := strings.Join(args, " ")
		runes := []rune(input)
		for i, j := 0, len(runes)-1; i < j; i, j = i+1, j-1 {
			runes[i], runes[j] = runes[j], runes[i]
		}
		return string(runes) + "\n", nil
	}, FuncMeta{
		Description: "Reverse the input",
	})

	// 用户通过 VOS 挂载并执行
	if err := v.Mount("/bin", fs); err != nil {
		t.Fatalf("挂载失败: %v", err)
	}

	sh := v.Shell("test")

	// 测试 echo 命令
	result := sh.Execute(ctx, "/bin/echo hello world")
	if result.Output != "hello world\n" {
		t.Errorf("echo 结果错误，期望 'hello world\\n'，实际 %q", result.Output)
	}

	// 测试 reverse 命令
	result = sh.Execute(ctx, "/bin/reverse hello world")
	if result.Output != "dlrow olleh\n" {
		t.Errorf("reverse 结果错误，期望 'dlrow olleh\\n'，实际 %q", result.Output)
	}
}

// TestFuncFS_FunctionReadsStdin 验证用户希望函数能读取 stdin。
// 用户故事：用户想要通过管道传递数据给函数处理。
func TestFuncFS_FunctionReadsStdin(t *testing.T) {
	ctx := context.Background()

	fs := NewFuncFS()

	// 用户注册一个处理 stdin 的函数
	fs.RegisterFunc("count", func(ctx context.Context, args []string, stdin string) (string, error) {
		if stdin == "" {
			return "0\n", nil
		}
		lines := strings.Split(stdin, "\n")
		// 移除末尾的空元素（如果 stdin 以换行符结尾）
		if len(lines) > 0 && lines[len(lines)-1] == "" {
			lines = lines[:len(lines)-1]
		}
		return fmt.Sprintf("%d\n", len(lines)), nil
	}, FuncMeta{
		Description: "Count lines from stdin",
	})

	// 用户通过 stdin 传递数据
	stdin := strings.NewReader("line1\nline2\nline3\n")
	rc, err := fs.Exec(ctx, "count", []string{}, stdin)
	if err != nil {
		t.Fatalf("执行函数失败: %v", err)
	}
	result, err := io.ReadAll(rc)
	rc.Close()
	if err != nil {
		t.Fatalf("读取结果失败: %v", err)
	}
	if string(result) != "3\n" {
		t.Errorf("结果错误，期望 '3\\n'，实际 %q", string(result))
	}
}

// TestFuncFS_FunctionReturnsError 验证用户希望函数返回错误时能看到错误信息。
// 用户故事：用户想要知道函数执行失败的原因。
func TestFuncFS_FunctionReturnsError(t *testing.T) {
	ctx := context.Background()

	fs := NewFuncFS()

	// 用户注册一个可能失败的函数
	fs.RegisterFunc("fail", func(ctx context.Context, args []string, stdin string) (string, error) {
		return "", ErrFuncFailed("something went wrong")
	}, FuncMeta{
		Description: "A function that fails",
	})

	// 用户希望错误信息出现在输出中
	rc, err := fs.Exec(ctx, "fail", []string{}, nil)
	if err != nil {
		t.Fatalf("执行函数失败: %v", err)
	}
	result, err := io.ReadAll(rc)
	rc.Close()
	if err != nil {
		t.Fatalf("读取结果失败: %v", err)
	}
	output := string(result)

	if !strings.Contains(output, "error:") {
		t.Errorf("错误输出应该包含 'error:'，实际: %q", output)
	}
	if !strings.Contains(output, "something went wrong") {
		t.Errorf("错误输出应该包含错误信息，实际: %q", output)
	}
}

// TestFuncFS_NonExistentFunction 验证用户希望查询不存在的函数返回错误。
// 用户故事：用户尝试访问一个不存在的函数，应该收到明确的错误提示。
func TestFuncFS_NonExistentFunction(t *testing.T) {
	ctx := context.Background()

	fs := NewFuncFS()

	// 用户查询不存在的函数
	_, err := fs.Stat(ctx, "nonexistent")
	if err == nil {
		t.Error("查询不存在的函数应该返回错误")
	} else if !strings.Contains(err.Error(), types.ErrNotFound.Error()) {
		t.Errorf("错误类型不正确，期望包含 %q，实际 %q", types.ErrNotFound, err)
	}

	// 用户执行不存在的函数
	_, err = fs.Exec(ctx, "nonexistent", []string{}, nil)
	if err == nil {
		t.Error("执行不存在的函数应该返回错误")
	} else if !strings.Contains(err.Error(), types.ErrNotExecutable.Error()) {
		t.Errorf("错误类型不正确，期望包含 %q，实际 %q", types.ErrNotExecutable, err)
	}

	// 用户读取不存在的函数
	_, err = fs.Open(ctx, "nonexistent")
	if err == nil {
		t.Error("打开不存在的函数应该返回错误")
	} else if !strings.Contains(err.Error(), types.ErrNotFound.Error()) {
		t.Errorf("错误类型不正确，期望包含 %q，实际 %q", types.ErrNotFound, err)
	}
}

// TestFuncFS_OverrideRegisteredFunction 验证用户希望覆盖已注册的函数。
// 用户故事：用户想要更新某个函数的实现。
func TestFuncFS_OverrideRegisteredFunction(t *testing.T) {
	ctx := context.Background()

	fs := NewFuncFS()

	// 用户注册初始函数
	fs.RegisterFunc("test", func(ctx context.Context, args []string, stdin string) (string, error) {
		return "v1\n", nil
	}, FuncMeta{
		Description: "Version 1",
	})

	// 用户覆盖新函数
	fs.RegisterFunc("test", func(ctx context.Context, args []string, stdin string) (string, error) {
		return "v2\n", nil
	}, FuncMeta{
		Description: "Version 2",
	})

	// 用户希望执行的是新版本
	rc, err := fs.Exec(ctx, "test", []string{}, nil)
	if err != nil {
		t.Fatalf("执行函数失败: %v", err)
	}
	result, err := io.ReadAll(rc)
	rc.Close()
	if err != nil {
		t.Fatalf("读取结果失败: %v", err)
	}
	if string(result) != "v2\n" {
		t.Errorf("结果错误，期望 'v2\\n'，实际 %q", string(result))
	}

	// 用户希望元数据也已更新
	entry, err := fs.Stat(ctx, "test")
	if err != nil {
		t.Fatalf("查询函数失败: %v", err)
	}
	if entry.Meta["description"] != "Version 2" {
		t.Errorf("描述未更新，期望 'Version 2'，实际 %q", entry.Meta["description"])
	}
}

// TestFuncFS_UnregisterFunc 验证用户希望注销已注册的函数。
// 用户故事：用户不再需要某个函数，希望将其移除。
func TestFuncFS_UnregisterFunc(t *testing.T) {
	ctx := context.Background()

	fs := NewFuncFS()

	// 用户注册一个函数
	fs.RegisterFunc("temp", func(ctx context.Context, args []string, stdin string) (string, error) {
		return "temp\n", nil
	}, FuncMeta{
		Description: "Temporary function",
	})

	// 验证函数存在
	_, err := fs.Stat(ctx, "temp")
	if err != nil {
		t.Fatalf("查询函数失败: %v", err)
	}

	// 用户注销函数
	removed := fs.UnregisterFunc("temp")
	if !removed {
		t.Error("注销函数应该返回 true")
	}

	// 验证函数已不存在
	_, err = fs.Stat(ctx, "temp")
	if err == nil {
		t.Error("注销后函数应该不存在")
	}

	// 再次注销应该返回 false
	removed = fs.UnregisterFunc("temp")
	if removed {
		t.Error("注销不存在的函数应该返回 false")
	}
}

// TestFuncFS_ListEmpty 验证用户希望列出空的函数列表。
// 用户故事：用户刚创建 FuncFS，还没有注册任何函数。
func TestFuncFS_ListEmpty(t *testing.T) {
	ctx := context.Background()

	fs := NewFuncFS()

	// 用户列出函数列表
	entries, err := fs.List(ctx, "", types.ListOpts{})
	if err != nil {
		t.Fatalf("列出函数失败: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("期望0个函数，实际 %d", len(entries))
	}
}
