package vos

import "testing"

// TestCleanPath 验证用户规范化文件路径的场景。
// 用户故事：用户输入的路径格式可能各不相同（带/不带前导斜杠、包含..或.、Windows风格等），系统需要统一处理。
func TestCleanPath(t *testing.T) {
	tests := []struct {
		name      string
		userStory string // 用户故事
		input     string
		expected  string
	}{
		{
			name:      "空路径",
			userStory: "用户输入了一个空字符串，应该被处理为根路径",
			input:     "",
			expected:  "/",
		},
		{
			name:      "当前目录",
			userStory: "用户使用.表示当前目录，应该被处理为根路径",
			input:     ".",
			expected:  "/",
		},
		{
			name:      "不带前导斜杠的简单路径",
			userStory: "用户输入了没有前导斜杠的路径",
			input:     "foo",
			expected:  "/foo",
		},
		{
			name:      "带前导斜杠的简单路径",
			userStory: "用户输入了有前导斜杠的标准路径",
			input:     "/foo",
			expected:  "/foo",
		},
		{
			name:      "带尾部斜杠的路径",
			userStory: "用户输入的路径末尾有斜杠，应该被去除",
			input:     "/foo/",
			expected:  "/foo",
		},
		{
			name:      "不带前导斜杠的嵌套路径",
			userStory: "用户输入了没有前导斜杠的嵌套路径",
			input:     "foo/bar",
			expected:  "/foo/bar",
		},
		{
			name:      "标准嵌套路径",
			userStory: "用户输入了标准的嵌套路径",
			input:     "/foo/bar",
			expected:  "/foo/bar",
		},
		{
			name:      "带尾部斜杠的嵌套路径",
			userStory: "用户输入的嵌套路径末尾有斜杠",
			input:     "/foo/bar/",
			expected:  "/foo/bar",
		},
		{
			name:      "包含连续斜杠",
			userStory: "用户输入的路径中包含连续的斜杠，应该被合并",
			input:     "foo//bar",
			expected:  "/foo/bar",
		},
		{
			name:      "包含父目录引用",
			userStory: "用户使用..表示父目录，应该被正确解析",
			input:     "/foo/../bar",
			expected:  "/bar",
		},
		{
			name:      "包含当前目录引用",
			userStory: "用户使用.表示当前目录，应该被正确处理",
			input:     "foo/./bar",
			expected:  "/foo/bar",
		},
		{
			name:      "Windows风格的反斜杠路径",
			userStory: "Windows用户使用反斜杠作为路径分隔符",
			input:     "\\foo\\bar",
			expected:  "/foo/bar",
		},
		{
			name:      "Windows风格的带盘符路径",
			userStory: "Windows用户输入了带盘符的路径",
			input:     "C:/foo/bar",
			expected:  "/C:/foo/bar",
		},
		{
			name:      "Windows风格的混合路径",
			userStory: "Windows用户混合使用反斜杠和盘符",
			input:     "C:\\foo\\bar",
			expected:  "/C:/foo/bar",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := CleanPath(tt.input)
			if result != tt.expected {
				t.Errorf("%s: CleanPath(%q) = %q, want %q", tt.userStory, tt.input, result, tt.expected)
			}
		})
	}
}
