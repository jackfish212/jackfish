# 跨挂载点搜索

本指南展示如何使用 VOS 的搜索功能。

## 基本用法

```go
import vos "jack-fish/vos"

func main() {
    v := vos.New()
    // ... 设置挂载 ...

    ctx := context.Background()

    // 简单搜索
    results, err := v.Search(ctx, "config", vos.SearchOpts{})
    if err != nil {
        fmt.Println("搜索错误:", err)
    }

    for _, r := range results {
        fmt.Printf("%s (score: %.2f)\n", r.Entry.Path, r.Score)
    }
}
```

## 搜索选项

```go
type SearchOpts struct {
    Scope      string // 搜索范围路径
    MaxResults int    // 最大结果数
}
```

### 限制结果数量

```go
// 限制返回 10 个结果
results, _ := v.Search(ctx, "config", vos.SearchOpts{
    MaxResults: 10,
})
```

### 限定搜索范围

```go
// 只在 /docs 目录下搜索
results, _ := v.Search(ctx, "guide", vos.SearchOpts{
    Scope: "/docs",
})
```

## 使用 Shell 搜索

```go
shell := v.Shell()

// 使用 search 命令
result := shell.Execute(ctx, "search readme")
result = shell.Execute(ctx, "search .md")
result = shell.Execute(ctx, "search config --scope /docs --max 5")

// 使用 grep 命令（别名）
result = shell.Execute(ctx, "grep error --scope /logs")
```

## 搜索结果

```go
type SearchResult struct {
    Entry   Entry      // 匹配的条目
    Snippet string     // 匹配上下文片段
    Score   float64    // 相关度分数
}
```

### 处理结果

```go
results, _ := v.Search(ctx, "tutorial", vos.SearchOpts{})

for _, r := range results {
    fmt.Printf("路径: %s\n", r.Entry.Path)
    fmt.Printf("类型: %s\n", map[bool]string{true: "目录", false: "文件"}[r.Entry.IsDir])
    fmt.Printf("分数: %.2f\n", r.Score)
    if r.Snippet != "" {
        fmt.Printf("片段: %s\n", r.Snippet)
    }
    fmt.Println()
}
```

## 支持搜索的 Provider

| Provider | 搜索能力 | 说明 |
|----------|----------|------|
| LocalFS | ✅ | 递归搜索本地文件 |
| MemFS | ❌ | 不支持搜索 |
| SQLiteFS | ❌ | 不支持搜索 |
| FuncFS | ❌ | 不支持搜索 |
| MCP | ✅ | 支持 MCP resources 搜索 |

## 实现搜索 Provider

如果需要自定义搜索，实现 `Searchable` 接口：

```go
import "strings"

type MySearchableProvider struct {
    // 你的数据
}

func (p *MySearchableProvider) Search(ctx context.Context, query string, opts vos.SearchOpts) ([]vos.SearchResult, error) {
    var results []vos.SearchResult

    // 遍历你的数据，找到匹配项
    for _, item := range p.items {
        if strings.Contains(strings.ToLower(item.Name), strings.ToLower(query)) {
            results = append(results, vos.SearchResult{
                Entry: vos.Entry{
                    Name: item.Name,
                    Path: item.Path,
                },
                Score: 1.0, // 计算相关度
            })
        }
    }

    // 应用限制
    if opts.MaxResults > 0 && len(results) > opts.MaxResults {
        results = results[:opts.MaxResults]
    }

    return results, nil
}

// 同时实现基本 Provider 接口
func (p *MySearchableProvider) Stat(ctx context.Context, path string) (*vos.Entry, error) {
    // ...
}

func (p *MySearchableProvider) List(ctx context.Context, path string, opts vos.ListOpts) ([]vos.Entry, error) {
    // ...
}
```

## 全文搜索示例

```go
type FullTextSearchProvider struct {
    documents map[string]string // path -> content
}

func (p *FullTextSearchProvider) Search(ctx context.Context, query string, opts vos.SearchOpts) ([]vos.SearchResult, error) {
    query = strings.ToLower(query)
    var results []vos.SearchResult

    for path, content := range p.documents {
        contentLower := strings.ToLower(content)
        if strings.Contains(contentLower, query) {
            // 计算简单的相关度分数
            score := float64(strings.Count(contentLower, query))

            // 生成上下文片段
            idx := strings.Index(contentLower, query)
            start := max(0, idx-50)
            end := min(len(content), idx+len(query)+50)
            snippet := "..." + content[start:end] + "..."

            results = append(results, vos.SearchResult{
                Entry: vos.Entry{
                    Name: path[strings.LastIndex(path, "/")+1:],
                    Path: path,
                },
                Snippet: snippet,
                Score:   score,
            })
        }
    }

    // 按分数排序
    sort.Slice(results, func(i, j int) bool {
        return results[i].Score > results[j].Score
    })

    return results, nil
}
```

## 搜索与 Shell 集成

```go
// 注册搜索工具
tools := mounts.NewFuncFS()

tools.RegisterFunc("search", func(ctx context.Context, args []string, stdin string error) {
    query := strings.Join(args, ") (string, ")
    if query == "" {
        return "Usage: search <query>", nil
    }

    results, err := v.Search(ctx, query, vos.SearchOpts{MaxResults: 10})
    if err != nil {
        return "", err
    }

    if len(results) == 0 {
        return "No results found", nil
    }

    var buf strings.Builder
    buf.WriteString(fmt.Sprintf("Found %d results:\n\n", len(results)))
    for _, r := range results {
        buf.WriteString(fmt.Sprintf("  %s (%.2f)\n", r.Entry.Path, r.Score))
        if r.Snippet != "" {
            buf.WriteString(fmt.Sprintf("    %s\n", r.Snippet))
        }
    }

    return buf.String(), nil
}, mounts.FuncMeta{
    Description: "搜索文件和内容",
    Usage:       "search <query>",
})

v.Mount("/cmd", tools)

// 使用
result := shell.Execute(ctx, "/cmd/search config")
```

## 性能优化

### 1. 使用 Scope 限制范围

```go
// 只在需要的挂载点搜索
results, _ := v.Search(ctx, "query", vos.SearchOpts{
    Scope: "/docs",  // 避免搜索整个 VOS
})
```

### 2. 限制结果数量

```go
results, _ := v.Search(ctx, "query", vos.SearchOpts{
    MaxResults: 20,  // 避免返回过多结果
})
```

### 3. 异步搜索（对于大挂载点）

```go
func asyncSearch(ctx context.Context, v *vos.VirtualOS, query string) <-chan []vos.SearchResult {
    resultChan := make(chan []vos.SearchResult)

    go func() {
        results, _ := v.Search(ctx, query, vos.SearchOpts{})
        resultChan <- results
    }()

    return resultChan
}

// 使用
select {
case results := <-asyncSearch(ctx, v, "query"):
    // 处理结果
case <-time.After(5 * time.Second):
    // 超时处理
}
```

## 注意事项

1. **Provider 支持**: 只有实现 Searchable 接口的 Provider 支持搜索
2. **并发搜索**: VOS 并发查询所有支持搜索的 Provider
3. **结果排序**: 按相关度分数降序排列
4. **路径重写**: Provider 返回的路径会自动重写为 VOS 绝对路径
