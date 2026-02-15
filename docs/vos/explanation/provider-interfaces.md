# Provider 接口系统

本文档解释 VOS 的 Provider 接口设计和能力检测机制。

## 接口层次

```
┌─────────────────────────────────────────────┐
│           应用层 (VirtualOS)                  │
└──────────────────┬──────────────────────────┘
                   │
                   ▼
┌─────────────────────────────────────────────┐
│        Provider (基接口)                      │
│     Stat() + List()                          │
└──────────────────┬──────────────────────────┘
                   │
     ┌─────────────┼─────────────┐
     ▼             ▼             ▼
┌────────┐   ┌────────┐     ┌────────┐
│Readable│   │Writable│     │Executable│
│ Open() │   │Write() │     │ Exec()  │
└────────┘   └────────┘     └────────┘
                   │
                   ▼
            ┌────────────┐
            │Searchable  │
            │ Search()   │
            └────────────┘
```

## 基接口: Provider

所有 Provider 必须实现的基本接口：

```go
type Provider interface {
    // Stat 返回路径的元数据
    Stat(ctx context.Context, path string) (*Entry, error)

    // List 返回目录下的条目列表
    List(ctx context.Context, path string, opts ListOpts) ([]Entry, error)
}
```

### Stat 实现

```go
func (p *MyProvider) Stat(ctx context.Context, path string) (*vos.Entry, error) {
    // 路径为空时列出根目录
    if path == "" || path == "/" {
        return &vos.Entry{
            Name:  "",
            Path:  "/",
            IsDir: true,
            Perm:  vos.PermRX,
        }, nil
    }

    // 检查文件是否存在
    if !p.exists(path) {
        return nil, fmt.Errorf("%w: %s", vos.ErrNotFound, path)
    }

    return &vos.Entry{
        Name:  filepath.Base(path),
        Path:  path,
        IsDir: p.isDir(path),
        Perm:  p.getPerm(path),
        Size:  p.getSize(path),
    }, nil
}
```

### List 实现

```go
func (p *MyProvider) List(ctx context.Context, path string, opts vos.ListOpts) ([]vos.Entry, error) {
    entries, err := p.listDir(path)
    if err != nil {
        return nil, err
    }

    // 转换路径为 VOS 格式
    for i := range entries {
        if !strings.HasPrefix(entries[i].Path, "/") {
            entries[i].Path = path + "/" + entries[i].Name
        }
    }

    return entries, nil
}
```

## 能力接口

### Readable - 可读

```go
type Readable interface {
    Open(ctx context.Context, path string) (io.ReadCloser, error)
}

// 实现示例
func (p *MyProvider) Open(ctx context.Context, path string) (io.ReadCloser, error) {
    if !p.canRead(path) {
        return nil, vos.ErrNotReadable
    }

    content, err := p.readFile(path)
    if err != nil {
        return nil, err
    }

    return io.NopCloser(bytes.NewReader(content)), nil
}
```

### Writable - 可写

```go
type Writable interface {
    Write(ctx context.Context, path string, r io.Reader) error
}

// 实现示例
func (p *MyProvider) Write(ctx context.Context, path string, r io.Reader) error {
    if !p.canWrite(path) {
        return vos.ErrNotWritable
    }

    content, err := io.ReadAll(r)
    if err != nil {
        return err
    }

    return p.writeFile(path, content)
}
```

### Executable - 可执行

```go
type Executable interface {
    Exec(ctx context.Context, path string, args []string, stdin io.Reader) (io.ReadCloser, error)
}

// 实现示例
func (p *MyProvider) Exec(ctx context.Context, path string, args []string, stdin io.Reader) (io.ReadCloser, error) {
    if !p.canExec(path) {
        return nil, vos.ErrNotExecutable
    }

    // 获取函数并执行
    fn := p.getFunc(path)
    stdinContent, _ := io.ReadAll(stdin)

    output, err := fn(ctx, args, stdinContent)
    if err != nil {
        return nil, err
    }

    return strings.NewReader(output), nil
}
```

### Searchable - 可搜索

```go
type Searchable interface {
    Search(ctx context.Context, query string, opts SearchOpts) ([]SearchResult, error)
}

// 实现示例
func (p *MyProvider) Search(ctx context.Context, query string, opts SearchOpts) ([]vos.SearchResult, error) {
    var results []vos.SearchResult

    // 搜索实现...
    for _, match := range p.findMatches(query) {
        results = append(results, vos.SearchResult{
            Entry:  match.entry,
            Score:  match.score,
            Snippet: match.snippet,
        })
    }

    // 排序
    sort.Slice(results, func(i, j int) bool {
        return results[i].Score > results[j].Score
    })

    // 限制数量
    if opts.MaxResults > 0 && len(results) > opts.MaxResults {
        results = results[:opts.MaxResults]
    }

    return results, nil
}
```

## 能力检测

VOS 使用运行时类型断言检测能力：

```go
// VirtualOS 中的 Open 方法
func (v *VirtualOS) Open(ctx context.Context, path string) (io.ReadCloser, error) {
    p, inner, err := v.mounts.Resolve(path)
    if err != nil {
        return nil, vos.ErrNotFound
    }

    // 类型断言检查是否可读
    r, ok := p.(vos.Readable)
    if !ok {
        return nil, fmt.Errorf("%w: %s (provider is not readable)", vos.ErrNotReadable, path)
    }

    // 权限检查
    if entry, statErr := p.Stat(ctx, inner); statErr == nil {
        if !entry.Perm.CanRead() {
            return nil, fmt.Errorf("%w: %s", vos.ErrNotReadable, path)
        }
    }

    return r.Open(ctx, inner)
}
```

## 完整示例: 实现自定义 Provider

```go
package myprovider

import (
    "context"
    "fmt"
    "io"
    "strings"

    "jack-fish/vos"
)

// MyProvider 实现完整的 Provider
type MyProvider struct {
    files map[string][]byte
    perms map[string]vos.Perm
}

func New() *MyProvider {
    return &MyProvider{
        files: make(map[string][]byte),
        perms: make(map[string]vos.Perm),
    }
}

// AddFile 添加文件
func (p *MyProvider) AddFile(path string, content []byte, perm vos.Perm) {
    p.files[path] = content
    p.perms[path] = perm
}

// -----------------
// Provider 接口
// -----------------

func (p *MyProvider) Stat(ctx context.Context, path string) (*vos.Entry, error) {
    // 根目录
    if path == "" || path == "/" {
        return &vos.Entry{
            Name:  "",
            Path:  "/",
            IsDir: true,
            Perm:  vos.PermRX,
        }, nil
    }

    // 检查是否存在
    if _, ok := p.files[path]; !ok {
        return nil, vos.ErrNotFound
    }

    return &vos.Entry{
        Name:  strings.TrimPrefix(path, "/"),
        Path:  path,
        IsDir: false,
        Perm:  p.perms[path],
        Size:  int64(len(p.files[path])),
    }, nil
}

func (p *MyProvider) List(ctx context.Context, path string, opts vos.ListOpts) ([]vos.Entry, error) {
    var entries []vos.Entry
    prefix := strings.TrimSuffix(path, "/") + "/"

    for filePath := range p.files {
        if strings.HasPrefix(filePath, prefix) {
            name := strings.TrimPrefix(filePath, prefix)
            // 只取直接子项
            if strings.Contains(name, "/") {
                continue
            }
            entries = append(entries, vos.Entry{
                Name: name,
                Path: filePath,
                Perm: p.perms[filePath],
            })
        }
    }

    return entries, nil
}

// -----------------
// Readable 接口
// -----------------

func (p *MyProvider) Open(ctx context.Context, path string) (io.ReadCloser, error) {
    if content, ok := p.files[path]; ok {
        return io.NopCloser(strings.NewReader(string(content))), nil
    }
    return nil, vos.ErrNotFound
}

// -----------------
// Writable 接口
// -----------------

func (p *MyProvider) Write(ctx context.Context, path string, r io.Reader) error {
    content, err := io.ReadAll(r)
    if err != nil {
        return err
    }
    p.files[path] = content
    p.perms[path] = vos.PermRW
    return nil
}

// 使用
func main() {
    v := vos.New()
    p := myprovider.New()
    p.AddFile("hello.txt", []byte("Hello!"), vos.PermRO)

    v.Mount("/data", p)

    // 自动使用 Readable 接口
    reader, _ := v.Open(context.Background(), "/data/hello.txt")
    content, _ := io.ReadAll(reader)
    fmt.Println(string(content))
}
```

## 注意事项

1. **无 stub 方法**: 不需要的接口不要写空方法
2. **类型断言**: VOS 依赖运行时类型检测
3. **权限检查**: 能力接口方法内应检查权限
4. **路径处理**: Provider 内部路径是相对的
