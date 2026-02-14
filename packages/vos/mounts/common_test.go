package mounts

import (
	"testing"
)

// TestNormPath 验证路径规范化功能。
// 用户故事：用户在处理不同格式的路径时，希望系统自动去除多余的分隔符，
// 使路径在不同环境下保持一致的格式。
func TestNormPath(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
		userStory string // 用户故事
	}{
		{
			name:     "去除前导斜杠",
			input:    "/foo/bar",
			expected: "foo/bar",
			userStory: "用户输入了一个以斜杠开头的路径，系统应该去除前导斜杠",
		},
		{
			name:     "去除尾随斜杠",
			input:    "foo/bar/",
			expected: "foo/bar",
			userStory: "用户输入了一个以斜杠结尾的路径，系统应该去除尾随斜杠",
		},
		{
			name:     "去除两端斜杠",
			input:    "/foo/bar/",
			expected: "foo/bar",
			userStory: "用户输入的路径两端都有斜杠，系统应该同时去除",
		},
		{
			name:     "空字符串处理",
			input:    "",
			expected: "",
			userStory: "用户输入了空路径，系统应该保持为空",
		},
		{
			name:     "单个斜杠",
			input:    "/",
			expected: "",
			userStory: "用户输入了单个斜杠，系统应该将其规范化为空",
		},
		{
			name:     "无斜杠的普通路径",
			input:    "foo",
			expected: "foo",
			userStory: "用户输入了普通路径，系统应该保持不变",
		},
		{
			name:     "嵌套路径",
			input:    "foo/bar/baz",
			expected: "foo/bar/baz",
			userStory: "用户输入了多层嵌套路径，系统应该保持完整结构",
		},
		{
			name:     "多个前导斜杠",
			input:    "///foo",
			expected: "//foo",
			userStory: "用户输入了多个前导斜杠，系统只去除一个",
		},
		{
			name:     "多个尾随斜杠",
			input:    "foo///",
			expected: "foo//",
			userStory: "用户输入了多个尾随斜杠，系统只去除一个",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := normPath(tt.input)
			if result != tt.expected {
				t.Errorf("%s: normPath(%q) = %q, want %q", tt.userStory, tt.input, result, tt.expected)
			}
		})
	}
}

// TestBaseName 验证提取路径基本名称的功能。
// 用户故事：用户在遍历文件系统时，需要从完整路径中提取文件或目录的基本名称，
// 用于显示或处理单个项目。
func TestBaseName(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
		userStory string // 用户故事
	}{
		{
			name:     "简单路径提取",
			input:    "foo/bar",
			expected: "bar",
			userStory: "用户有一个两层路径，需要提取最后的部分",
		},
		{
			name:     "嵌套路径提取",
			input:    "foo/bar/baz",
			expected: "baz",
			userStory: "用户有多层嵌套路径，需要提取最深层的文件名",
		},
		{
			name:     "无斜杠的路径",
			input:    "foo",
			expected: "foo",
			userStory: "用户只有一个文件名，应该直接返回",
		},
		{
			name:     "空字符串",
			input:    "",
			expected: "/",
			userStory: "用户输入空路径，系统返回根目录标识",
		},
		{
			name:     "单个斜杠",
			input:    "/",
			expected: "/",
			userStory: "用户输入根目录，应该返回根目录标识",
		},
		{
			name:     "尾随斜杠的路径",
			input:    "foo/bar/",
			expected: "",
			userStory: "用户路径以斜杠结尾，返回空表示这是目录路径本身",
		},
		{
			name:     "多个斜杠的路径",
			input:    "foo/bar/baz/qux",
			expected: "qux",
			userStory: "用户有深层嵌套路径，需要提取最后的文件名",
		},
		{
			name:     "根目录",
			input:    "/",
			expected: "/",
			userStory: "用户查询根目录的基本名称",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := baseName(tt.input)
			if result != tt.expected {
				t.Errorf("%s: baseName(%q) = %q, want %q", tt.userStory, tt.input, result, tt.expected)
			}
		})
	}
}
