# Provider 实现参考

本文档对比各存储后端实现，帮助选择合适的 Provider。

## Provider 对比

| Provider | 数据源 | 持久化 | 读 | 写 | 搜索 | 适用场景 |
|----------|--------|--------|----|----|------|----------|
| MemFS | 内存 | ❌ | ✅ | ✅ | ❌ | 临时数据、测试 |
| LocalFS | 本地文件 | ✅ | ✅ | ✅ | ✅ | 访问主机文件系统 |
| SQLiteFS | SQLite DB | ✅ | ✅ | ✅ | ❌ | 持久化小数据 |
| FuncFS | Go 函数 | - | ✅ | ❌ | ❌ | 工具/命令 |
| MCP | MCP 服务器 | - | ✅ | ✅ | ✅ | 外部 AI 工具 |

## MemFS

### 特性

- 线程安全（sync.RWMutex）
- 隐式创建目录
- 不持久化，重启丢失
- 适合测试、缓存、临时数据

### API

```go
// 创建（默认 PermRW）
fs := mounts.NewMemFS(vos.PermRW)

// 添加文件
fs.AddFile("readme.md", []byte("content"), vos.PermRO)

// 添加目录
fs.AddDir("logs", vos.PermRW)

// 使用
v.Mount("/tmp", fs)
```

### 示例

```go
docs := mounts.NewMemFS(vos.PermRO)
docs.AddFile("index.html", []byte("<h1>Hello</h1>"), vos.PermRO)
docs.AddFile("style.css", []byte("body {}"), vos.PermRO)

v.Mount("/static", docs)
```

## LocalFS

### 特性

- 映射 VOS 路径到主机文件系统
- 支持递归搜索
- 写入时自动创建父目录
- 支持只读/读写模式

### API

```go
// 只读挂载
fs, err := mounts.NewLocalFS("/path/to/dir", mounts.RO)

// 读写挂载
fs, err := mounts.NewLocalFS("/path/to/dir", mounts.RW)

// 关闭
defer fs.Close()
```

### 示例

```go
// 挂载静态资源（只读）
static, _ := mounts.NewLocalFS("./static", mounts.RO)
v.Mount("/static", static)

// 挂载用户数据（读写）
userdata, _ := mounts.NewLocalFS("/home/user/data", mounts.RW)
v.Mount("/data", userdata)
```

## SQLiteFS

### 特性

- SQLite 数据库持久化
- 自动创建数据库文件
- 支持事务
- 适合中等规模结构化数据

### API

```go
// 创建/打开
fs, err := mounts.NewSQLiteFS("./data.db")
defer fs.Close()

// 添加文件
fs.AddFile("notes.txt", []byte("content"), vos.PermRW)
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

### 示例

```go
// 用户数据持久化
userData, _ := mounts.NewSQLiteFS("./user_data.db")

// 保存用户配置
userData.AddFile("config.json", []byte(`{"theme": "dark"}`), vos.PermRW)

// 保存笔记
notes := `
# My Notes

- Item 1
- Item 2
`
userData.AddFile("notes.md", []byte(notes), vos.PermRW)

v.Mount("/user", userData)
```

## FuncFS

### 特性

- 将 Go 函数注册为可执行文件
- 支持命令行参数
- 支持管道输入（stdin）
- 可返回帮助文本

### API

```go
// 创建
funcfs := mounts.NewFuncFS()

// 注册函数
funcfs.RegisterFunc("greet", func(ctx context.Context, args []string, stdin string) (string, error) {
    return "Hello!", nil
}, mounts.FuncMeta{
    Description: "问候函数",
    Usage:       "greet [name]",
})

// 注册帮助
funcfs.RegisterHelp("greet", "Usage: greet [name]\n\nGreet the user.")

// 挂载
v.Mount("/bin", funcfs)
```

### 函数签名

```go
func(context.Context, []string, string) (string, error)
// 参数:  context, CLI参数, stdin管道输入
// 返回:  输出, 错误
```

### 示例

```go
funcfs := mounts.NewFuncFS()

// 带参数的函数
funcfs.RegisterFunc("add", func(ctx context.Context, args []string, stdin string) (string, error) {
    if len(args) < 2 {
        return "", fmt.Errorf("Usage: add <a> <b>")
    }
    a, _ := strconv.Atoi(args[0])
    b, _ := strconv.Atoi(args[1])
    return fmt.Sprintf("%d", a+b), nil
}, mounts.FuncMeta{Usage: "add <a> <b>"})

// 支持管道的函数
funcfs.RegisterFunc("uppercase", func(ctx context.Context, args []string, stdin string) (string, error) {
    input := stdin
    if len(args) > 0 {
        input = strings.Join(args, " ")
    }
    return strings.ToUpper(input), nil
}, mounts.FuncMeta{Usage: "uppercase [text...]"})

v.Mount("/tools", funcfs)
```

## MCP

### 特性

- 挂载 MCP 服务器的工具和资源
- 工具 → 可执行文件
- 资源 → 可读文件
- 提示 → 可执行文件

### API

```go
// 需要 MCP 客户端
client, err := mcp.NewClient(ctx, mcp.Config{
    Command: "npx",
    Args:    []string{"-y", "@modelcontextprotocol/server-filesystem", "/tmp"},
})

// 挂载
mounts.MountMCP(vosInstance, "/mcp", client)
```

### 生成的路径结构

```
/mcp/
├── tools/       # MCP tools (可执行)
│   ├── create-issue
│   └── ...
├── prompts/     # MCP prompts (可执行)
│   └── ...
└── resources/   # MCP resources (可读)
    └── ...
```

### 示例

```go
// 挂载文件系统 MCP 服务器
fsClient, _ := mcp.NewClient(ctx, mcp.Config{
    Command: "npx",
    Args:    []string{"-y", "@modelcontextprotocol/server-filesystem", "./data"},
})
mounts.MountMCP(v, "/fs", fsClient)

// 挂载 GitHub MCP 服务器
ghClient, _ := mcp.NewClient(ctx, mcp.Config{
    Command: "npx",
    Args:    []string{"-y", "@modelcontextprotocol/server-github"},
    Env:     map[string]string{"GITHUB_TOKEN": "xxx"},
})
mounts.MountMCP(v, "/github", ghClient)
```

## 选择指南

### 测试/开发

```
MemFS (临时数据) + FuncFS (模拟工具)
```

### 简单应用

```
MemFS (配置) + FuncFS (业务逻辑)
```

### 数据持久化

```
LocalFS (文件) + SQLiteFS (结构化数据)
```

### AI Agent

```
LocalFS/MemFS (数据) + FuncFS (工具) + MCP (外部服务)
```

### 生产系统

```
LocalFS (静态资源) + SQLiteFS (用户数据) + FuncFS (API) + MCP (外部集成)
```
