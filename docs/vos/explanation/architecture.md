# 架构设计

本文档解释 VOS 的内部架构和设计理念。

## 整体架构

```
┌─────────────────────────────────────────────────────────────┐
│                        应用层                                │
│    (AI Agent, CLI, Web Server, etc.)                        │
└──────────────────────────┬──────────────────────────────────┘
                           │
                           ▼
┌─────────────────────────────────────────────────────────────┐
│                       Shell                                 │
│     (ls, read, write, stat, search, cd, pwd, mount)        │
└──────────────────────────┬──────────────────────────────────┘
                           │
                           ▼
┌─────────────────────────────────────────────────────────────┐
│                    VirtualOS                                │
│     Mount, Stat, List, Open, Write, Exec, Search           │
└──────────────────────────┬──────────────────────────────────┘
                           │
                           ▼
┌─────────────────────────────────────────────────────────────┐
│                    MountTable                               │
│           (路径解析, 子挂载点合并, 虚拟目录)                  │
└──────────────────────────┬──────────────────────────────────┘
                           │
    ┌──────────────┬───────┴───────┬──────────────┐
    ▼              ▼               ▼              ▼
┌────────┐    ┌────────┐     ┌────────┐     ┌────────┐
│ MemFS │    │LocalFS │     │FuncFS  │     │  ...   │
└────────┘    └────────┘     └────────┘     └────────┘
```

## 核心组件

### 1. VirtualOS

顶层协调器，拥有挂载表并提供统一操作：

- **挂载管理**: Mount, Unmount
- **文件操作**: Stat, List, Open, Write
- **执行**: Exec (执行工具)
- **搜索**: Search (跨挂载点搜索)

### 2. MountTable

挂载表管理，负责：

- **路径解析**: 最长前缀匹配
- **虚拟目录**: 子挂载点自动显示
- **并发安全**: 使用 sync.RWMutex

### 3. Provider 接口

存储提供者的最小接口：

```go
type Provider interface {
    Stat(ctx context.Context, path string) (*Entry, error)
    List(ctx context.Context, path string, opts ListOpts) ([]Entry, error)
}
```

### 4. 能力接口 (可选)

通过运行时类型断言检测：

```go
type Readable   interface { Open(ctx, path) (io.ReadCloser, error) }
type Writable   interface { Write(ctx, path, io.Reader) error }
type Executable interface { Exec(ctx, path, args, stdin) (io.ReadCloser, error) }
type Searchable interface { Search(ctx, query, opts) ([]SearchResult, error) }
```

### 5. Shell

命令行界面：

- **内置命令**: ls, cd, pwd, read, write, stat, search, mount
- **路径执行**: 直接执行 /bin/xxx
- **管道**: cmd1 | cmd2

## 设计哲学

### 1. Unix 哲学: Everything is a file

VOS 将所有资源统一为文件系统接口：

- 文件 → 数据内容
- 目录 → 资源集合
- 可执行文件 → 函数/工具
- 搜索结果 → 动态生成

### 2. 能力检测

运行时类型断言，无需 stub 方法：

```go
// 检查是否可读
if r, ok := provider.(vos.Readable); ok {
    reader, _ := r.Open(ctx, path)
    // ...
}
```

### 3. 最小接口

Provider 只需实现 Stat 和 List，其他能力按需添加：

```go
// 最小实现
type MinimalProvider struct{}
func (p *MinimalProvider) Stat(ctx, path) (*Entry, error) { ... }
func (p *MinimalProvider) List(ctx, path, opts) ([]Entry, error) { ... }

// 按需扩展
func (p *MinimalProvider) Open(ctx, path) (io.ReadCloser, error) { ... }
```

### 4. 路径为王

所有资源通过路径访问：

```
/docs/readme.md      - 文件
/tools/greet         - 可执行函数
/mcp/tools/github    - MCP 工具
/db/data.json        - SQLite 数据
```

## 路径解析机制

### 最长前缀匹配

挂载点按路径长度降序排列，优先匹配最具体的路径：

```
挂载表:
  /tools/github  → ProviderA
  /tools         → ProviderB

解析 /tools/github/create-issue:
  1. 检查 /tools/github (匹配) → ProviderA, inner="create-issue"
  2. 不会匹配 /tools (较短)
```

### 路径规范化

`CleanPath()` 处理：

- Windows 反斜杠 → 正斜杠
- 开头/结尾斜杠
- . 和 .. 解析
- 始终以 / 开头

### 虚拟目录

当路径下有子挂载点时，自动生成虚拟目录：

```
挂载:
  /docs      → MemFS
  /tools    → FuncFS

根目录列表:
  /         → 虚拟目录 (无 Provider)
  /docs    → MemFS
  /tools   → FuncFS
```

## 并发模型

- **MountTable**: 使用 sync.RWMutex
- **MemFS**: 使用 sync.RWMutex
- **VirtualOS**: 无锁，委托给 MountTable

```go
type MountTable struct {
    mu        sync.RWMutex
    mounts    []*mountEntry  // 有序（路径长度降序）
}
```

## 扩展性

### 添加新 Provider

1. 实现 `Provider` 接口 (Stat + List)
2. 按需实现能力接口 (Readable, Writable, etc.)
3. 挂载到 VOS

### 自定义 Shell 命令

通过 FuncFS 实现：

```go
funcfs := mounts.NewFuncFS()
funcfs.RegisterFunc("mycommand", myHandler, mounts.FuncMeta{})
v.Mount("/bin", funcfs)
```

## 错误处理

标准错误类型：

| 错误 | 场景 |
|------|------|
| ErrNotFound | 路径/挂载点不存在 |
| ErrNotReadable | 无读权限 |
| ErrNotWritable | 无写权限 |
| ErrNotExecutable | 无执行权限 |
| ErrAlreadyMounted | 挂载点已存在 |

## 与传统文件系统对比

| 特性 | 传统 FS | VOS |
|------|---------|-----|
| 数据源 | 磁盘 | 任意 (内存/DB/API/函数) |
| 接口 | syscall | Go interface |
| 权限 | Unix permission | 自定义 Perm |
| 扩展性 | 需内核模块 | 纯用户态 |
| 工具 | bin/* | /path/func |
