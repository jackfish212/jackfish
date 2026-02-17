# API 参考

VOS 包的完整 API 文档。

## 常量

### 权限

```go
const (
    PermRead  Perm = 1 << iota  // r — 可读
    PermWrite                  // w — 可写
    PermExec                   // x — 可执行
)

// 常用组合
PermNone = 0
PermRO   = PermRead
PermRW   = PermRead | PermWrite
PermRX   = PermRead | PermExec
PermRWX  = PermRead | PermWrite | PermExec
```

### LocalFS 权限

```go
const (
    RO  = PermRead  // 只读
    RW  = PermRW   // 读写
    RX  = PermRX
    RWX = PermRWX
)
```

## 类型定义

### Perm

```go
type Perm uint8

// 方法
func (p Perm) CanRead() bool
func (p Perm) CanWrite() bool
func (p Perm) CanExec() bool
func (p Perm) String() string // 如 "r-x", "rw-"
```

### Entry

```go
type Entry struct {
    Name     string            // 基础名称
    Path     string            // VOS 完整路径
    IsDir    bool              // 是否目录
    Perm     Perm              // 权限位
    Size     int64             // 大小（字节）
    MimeType string            // MIME 类型提示
    Modified time.Time         // 修改时间
    Meta     map[string]string // 扩展元数据
}

// 方法
func (e Entry) String() string // 如 "-r-x [func]  greet"
```

### ListOpts

```go
type ListOpts struct {
    Recursive bool // 是否递归列出
}
```

### SearchOpts

```go
type SearchOpts struct {
    Scope      string // 搜索范围路径前缀
    MaxResults int    // 最大结果数
}
```

### SearchResult

```go
type SearchResult struct {
    Entry   Entry
    Snippet string  // 匹配上下文
    Score   float64 // 相关度分数
}
```

## 接口定义

### Provider (基接口)

```go
type Provider interface {
    Stat(ctx context.Context, path string) (*Entry, error)
    List(ctx context.Context, path string, opts ListOpts) ([]Entry, error)
}
```

### Readable

```go
type Readable interface {
    Open(ctx context.Context, path string) (io.ReadCloser, error)
}
```

### Writable

```go
type Writable interface {
    Write(ctx context.Context, path string, r io.Reader) error
}
```

### Executable

```go
type Executable interface {
    Exec(ctx context.Context, path string, args []string, stdin io.Reader) (io.ReadCloser, error)
}
```

### Searchable

```go
type Searchable interface {
    Search(ctx context.Context, query string, opts SearchOpts) ([]SearchResult, error)
}
```

## VirtualOS

### 创建

```go
func New() *VirtualOS
```

### 挂载管理

```go
// 挂载 Provider
func (v *VirtualOS) Mount(path string, p Provider) error

// 卸载
func (v *VirtualOS) Unmount(path string) error

// 获取挂载表
func (v *VirtualOS) MountTable() *MountTable
```

### 文件操作

```go
// 获取元数据
func (v *VirtualOS) Stat(ctx context.Context, path string) (*Entry, error)

// 列出目录
func (v *VirtualOS) List(ctx context.Context, path string, opts ListOpts) ([]Entry, error)

// 读取文件（需要 Readable）
func (v *VirtualOS) Open(ctx context.Context, path string) (io.ReadCloser, error)

// 写入文件（需要 Writable）
func (v *VirtualOS) Write(ctx context.Context, path string, r io.Reader) error
```

### 执行与搜索

```go
// 执行（需要 Executable）
func (v *VirtualOS) Exec(ctx context.Context, path string, args []string, stdin io.Reader) (io.ReadCloser, error)

// 搜索（需要 Searchable）
func (v *VirtualOS) Search(ctx context.Context, query string, opts SearchOpts) ([]SearchResult, error)
```

### Shell

```go
// 创建 Shell
func (v *VirtualOS) Shell() *Shell
```

## Shell

### 创建

```go
func NewShell(v *VirtualOS) *Shell
```

### 执行

```go
// 执行命令
func (s *Shell) Execute(ctx context.Context, command string) *ExecuteResult

// 带输入执行
func (s *Shell) ExecuteWithStdin(ctx context.Context, command, stdin string) *ExecuteResult
```

### 状态

```go
// 获取当前目录
func (s *Shell) Cwd() string

// 环境变量
type ShellEnv struct {
    data map[string]string
}
func (e *ShellEnv) Get(key string) string
func (e *ShellEnv) Set(key, value string)

func (s *Shell) Env *ShellEnv
```

### ExecuteResult

```go
type ExecuteResult struct {
    Code   int    // 退出码，0 表示成功
    Output string // 命令输出
}
```

## MountTable

### 操作

```go
// 创建
func NewMountTable() *MountTable

// 挂载
func (m *MountTable) Mount(path string, p Provider) error

// 卸载
func (m *MountTable) Unmount(path string) error

// 解析路径
func (m *MountTable) Resolve(path string) (Provider, string, error)

// 获取子挂载点
func (m *MountTable) ChildMounts(path string) []Entry

// 获取所有挂载点
func (m *MountTable) All() []string
```

## 工具函数

```go
// 路径规范化
func CleanPath(path string) string
```

## mounts 包

### MemFS

```go
// 创建
func NewMemFS(perm Perm) *MemFS

// 添加文件
func (m *MemFS) AddFile(name string, content []byte, perm Perm)

// 添加目录
func (m *MemFS) AddDir(name string, perm Perm)
```

### LocalFS

```go
// 创建
func NewLocalFS(root string, perm Perm) (*LocalFS, error)

// 关闭
func (l *LocalFS) Close() error
```

### SQLiteFS

```go
// 创建
func NewSQLiteFS(path string) (*SQLiteFS, error)

// 关闭
func (s *SQLiteFS) Close() error
```

### FuncFS / MemFS

```go
// 创建
func NewFuncFS() *FuncFS  // MemFS 别名
func NewMemFS(perm types.Perm) *MemFS

// 添加文件
func (fs *MemFS) AddFile(path string, content []byte, perm types.Perm)
func (fs *MemFS) AddDir(path string)

// 添加函数（可指定路径）
func (fs *MemFS) AddFunc(path string, fn Func, meta FuncMeta)
func (fs *MemFS) AddExecFunc(path string, fn ExecFunc, meta FuncMeta)

// 移除函数
func (fs *MemFS) RemoveFunc(path string) bool
```

### FuncMeta

```go
type FuncMeta struct {
    Description string // 函数描述
    Usage       string // 使用说明
}
```

### FuncHandler

```go
type FuncHandler func(ctx context.Context, args []string, stdin string) (string, error)
```
