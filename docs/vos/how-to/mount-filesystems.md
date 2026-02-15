# 挂载文件系统

本指南展示如何在 VOS 中使用不同的存储后端。

## 可用 Provider

| Provider | 说明 | 能力 |
|----------|------|------|
| MemFS | 内存文件系统 | R/W |
| LocalFS | 本地文件系统 | R/W/Search |
| SQLiteFS | SQLite 持久化存储 | R/W |
| FuncFS | Go 函数作为可执行文件 | R/Exec |
| MCP | MCP 服务器工具/资源 | R/Exec/Search |

## MemFS (内存文件系统)

适用于临时数据、测试、缓存。

```go
import "jack-fish/vos/mounts"

// 创建读写的内存文件系统
memfs := mounts.NewMemFS(vos.PermRW)

// 添加文件
memfs.AddFile("config.json", []byte(`{"key": "value"}`), vos.PermRO)
memfs.AddFile("data.txt", []byte("Hello"), vos.PermRW)

// 添加目录
memfs.AddDir("logs", vos.PermRW)

// 挂载
v.Mount("/mem", memfs)

// 或使用默认权限
memfs2 := mounts.NewMemFS(vos.PermRW)
memfs2.AddFile("file.txt", []byte("content"))
v.Mount("/tmp", memfs2)
```

### 特性

- 线程安全（sync.RWMutex）
- 隐式创建目录
- 数据不持久化

## LocalFS (本地文件系统)

挂载主机上的真实目录。

```go
// 只读挂载
localfs, err := mounts.NewLocalFS("/path/to/dir", mounts.RO)
if err != nil {
    panic(err)
}
v.Mount("/host", localfs)

// 读写挂载
localfs, err := mounts.NewLocalFS("/path/to/dir", mounts.RW)

// 自定义权限
localfs, err := mounts.NewLocalFS("/path/to/dir", mounts.PermRWX)
```

### 权限常量

```go
const (
    RO  = PermRead  // 只读
    RW  = PermRW    // 读写
    RX  = PermRX    // 读+执行
    RWX = PermRWX   // 读写执行
)
```

### 特性

- 映射 VOS 路径到主机文件系统
- 支持递归搜索
- 写入时自动创建父目录

## SQLiteFS (SQLite 持久化)

适用于需要持久化存储的场景。

```go
// 创建/打开 SQLite 数据库
fs, err := mounts.NewSQLiteFS("/data/vos.db")
if err != nil {
    panic(err)
}
defer fs.Close()

// 挂载
v.Mount("/db", fs)

// 添加文件
fs.AddFile("notes.txt", []byte("Some notes"), vos.PermRW)
fs.AddDir("archive", vos.PermRW)
```

### 数据库结构

```sql
CREATE TABLE files (
    id INTEGER PRIMARY KEY,
    path TEXT UNIQUE NOT NULL,
    content BLOB,
    is_dir BOOLEAN DEFAULT 0,
    perm INTEGER DEFAULT 1,
    modified INTEGER,
    meta TEXT
);
```

## FuncFS (可执行函数)

将 Go 函数注册为可执行命令。

```go
// 创建 FuncFS
funcfs := mounts.NewFuncFS()

// 注册函数
funcfs.RegisterFunc("greet", func(ctx context.Context, args []string, stdin string) (string, error) {
    name := "World"
    if len(args) > 0 {
        name = args[0]
    }
    return fmt.Sprintf("Hello, %s!", name), nil
}, mounts.FuncMeta{
    Description: "向用户问好",
    Usage:       "greet <name>",
})

// 注册带选项的函数
funcfs.RegisterFunc("fetch", func(ctx context.Context, args []string, stdin string) (string, error) {
    // 支持 --flag 格式的参数
    return "fetched data", nil
}, mounts.FuncMeta{
    Description: "获取远程数据",
    Usage:       "fetch [--json] <url>",
})

// 挂载
v.Mount("/bin", funcfs)

// 通过 Shell 调用
result := shell.Execute(ctx, "/bin/greet Alice")
// 输出: Hello, Alice!
```

### 函数签名

```go
func(context.Context, []string, string) (string, error)
// 参数:  context, CLI参数, 管道输入(可选)
```

## MCP (Model Context Protocol)

挂载 MCP 服务器的工具和资源。

```go
import "jack-fish/vos/mounts"

// 需要 MCP 客户端
client, err := mcp.NewClient(ctx, mcp.Config{
    Command: "npx",
    Args:    []string{"-y", "@modelcontextprotocol/server-filesystem", "/tmp"},
})
if err != nil {
    panic(err)
}

// 挂载 MCP 工具和资源
mounts.MountMCP(v, "/mcp", client)

// 结构:
// /mcp/tools/    - MCP 工具 (可执行)
// /mcp/prompts/  - MCP 提示 (可读)
// /mcp/resources/- MCP 资源 (可读)
```

## 多Provider 组合

可以同时挂载多个 Provider：

```go
func setupFullVOS() *vos.VirtualOS {
    v := vos.New()

    // 文档目录 (只读)
    docs := mounts.NewMemFS(vos.PermRO)
    docs.AddFile("readme.md", []byte("# System"))
    v.Mount("/docs", docs)

    // 可写数据目录
    data := mounts.NewMemFS(vos.PermRW)
    v.Mount("/data", data)

    // 本地文件系统 (只读)
    localfs, _ := mounts.NewLocalFS("./static", mounts.RO)
    v.Mount("/static", localfs)

    // 自定义工具
    tools := mounts.NewFuncFS()
    tools.RegisterFunc("date", dateFunc, mounts.FuncMeta{})
    v.Mount("/tools", tools)

    // 持久化存储
    db, _ := mounts.NewSQLiteFS("./data.db")
    v.Mount("/db", db)

    return v
}
```

## 查看挂载点

```go
// 使用 mount 命令
result := shell.Execute(ctx, "mount")
fmt.Println(result.Output)

// 或直接访问
mounts := v.MountTable().All()
for _, m := range mounts {
    fmt.Println(m)
}
```

## 卸载挂载点

```go
err := v.Unmount("/data")
if err != nil {
    fmt.Println("卸载失败:", err)
}
```

## 注意事项

1. **路径冲突**: 挂载点路径不能是另一挂载点的父目录
2. **权限检查**: 写入操作需要对应 Provider 实现 Writable 接口
3. **资源清理**: SQLiteFS 等需要手动调用 Close()
4. **虚拟目录**: 子挂载点会自动在父目录中显示
