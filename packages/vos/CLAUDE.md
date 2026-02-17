# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## packages/vos: Virtual Operating System

VOS (Virtual Operating System) provides a unified filesystem interface where everything—files, tools, services—is accessed through mount points. It's a virtual filesystem that aggregates multiple storage backends under a single namespace.

## 价值观与设计原则

### 借鉴 Linux VFS 设计哲学

VOS 的核心抽象参考 Linux VFS 设计，但有意保持更轻量的实现。详细的架构决策分析见 [docs/explanation-linux-vfs-comparison.md](docs/explanation-linux-vfs-comparison.md)。

| Linux VFS 概念 | VOS 对应物 | 差异 |
|---|---|---|
| `struct kstat` — stat 返回的元数据 | `Entry` — 文件元数据快照 | VOS 无 inode number，不区分 identity 与 metadata |
| `struct file` — 打开文件状态 | `File` — 打开文件句柄 | 基本一致，Seek/Exec 通过类型断言发现 |
| `super_operations` — 文件系统级操作表 | `Provider` + 能力接口族 | VOS 按 Provider 声明能力，非 per-file dispatch |
| `dcache` — 目录项缓存 (name→inode) | `resolveCache` — 挂载解析缓存 (path→Provider) | 缓存粒度不同：Linux 缓存目录项，VOS 缓存挂载解析 |
| `namei` — 路径解析 | `MountTable.Resolve()` | 基本一致 |
| `mount` / `namespace` — 挂载管理 | `MountTable` | 基本一致 |
| `open` / `read_write` / `stat` — 系统调用 | `VirtualOS` 方法 | 基本一致 |
| Shell (bash) — 用户空间，不在 VFS 内核 | Shell 保留在 vos 包内，但独立文件 | — |

### 核心设计原则

1. **挂载命名空间统一**：所有后端（内存、本地磁盘、SQLite、MCP）通过统一的路径命名空间访问，使用者不需要关心底层存储
2. **最小基础接口**：`Provider` 只要求 Stat + List；读/写/执行/搜索/可变操作通过可选接口按需实现
3. **运行时能力检测**：通过 Go 类型断言（type assertion）在运行时检测 Provider 能力，而非要求实现桩方法（stub methods）
4. **inode/file 分离**：`Entry`（文件身份/元数据）与 `File`（打开状态）分离，一个 Entry 可对应多个独立的 File 实例，各自有独立的读写位置
5. **虚拟目录**：子挂载点自动生成虚拟目录，无需显式创建目录节点
6. **最长前缀匹配**：路径解析采用最长前缀匹配，`/tools/github` 优先于 `/tools`
7. **每个概念一个文件**：遵循 Linux "一个 .c 文件一个关注点" 原则，按职责拆分代码文件（types 拆为 perm/entry/file/provider/opts/errors，shell 拆为 core/exec/parse/builtins/env/history/profile）

### 开发理念

- **TDD 驱动**：先写测试（含用户故事），再实现直到测试通过
- **用户故事粒度**：每个测试用中文用户故事描述行为场景
- **slog 日志**：所有改动按不同等级添加对应的信息打印，便于调试
- **VFS 层纯粹性**：vos 包的核心是 VFS 层（挂载 + 路径解析 + 能力分派），Shell 是 VFS 的消费者，虽然目前保留在同一包内但已通过文件拆分保持职责清晰

## Development Commands

```bash
# Test the package
go test ./...

# Run a single test file
go test -v ./mounts/memfs_test.go ./memfs.go

# Build
go build ./...
```

## File Structure

```
vos/
├── types/                   # 核心类型定义（无外部依赖）
│   ├── perm.go              #   权限系统 (Perm)
│   ├── entry.go             #   文件元数据 (Entry)，类似 Linux inode
│   ├── file.go              #   File 接口 + 实现 (simple/seekable/executable)
│   ├── provider.go          #   Provider 基础接口 + 能力接口（含包文档）
│   ├── opts.go              #   ListOpts, SearchOpts, OpenFlag
│   └── errors.go            #   错误定义
├── exports.go               # 类型重导出（便于外部使用 vos.Perm 等）
├── path.go                  # 路径工具 (CleanPath, baseName)
├── env.go                   # Context 环境变量 (WithEnv, Env)
├── mount_table.go           # MountTable + resolveCache + Resolve
├── file_writable.go         # writableFile（OpenFile 写模式实现）
├── vos.go                   # VirtualOS 编排器（Stat/List/Open/Write/Exec/Search）
├── shell.go                 # Shell 核心：结构体、NewShell、Execute 主调度
├── shell_exec.go            #   命令执行：executeSingle/Stream、逻辑操作、命令组
├── shell_parse.go           #   解析器：tokenize、splitPipe、parseRedirection
├── shell_builtins.go        #   内建命令：cd、echo、env、history
├── shell_env.go             #   环境变量：ShellEnv、$VAR 展开、~ 展开
├── shell_history.go         #   历史记录：load/save/add
├── shell_profile.go         #   Profile 加载：/etc/profile 解析
└── mounts/                  # Provider 实现
    ├── common.go            #   共享工具 (normPath, baseName)
    ├── memfs.go             #   内存文件系统 + 函数注册
    ├── funcfs.go            #   FuncFS 别名（已废弃，指向 MemFS）
    ├── localfs.go           #   宿主文件系统
    ├── sqlitefs.go          #   SQLite 持久化文件系统
    └── mcp.go               #   MCP 工具/资源提供者
```

## Architecture

```
Shell (interactive CLI)  ← shell.go + shell_*.go
    |
    v
VirtualOS (orchestrator) ← vos.go
    |
    v
MountTable (path → provider resolution) ← mount_table.go
    |
    +---> MemFS (in-memory)       ← mounts/memfs.go
    +---> LocalFS (host filesystem) ← mounts/localfs.go
    +---> SQLiteFS (SQLite-backed)  ← mounts/sqlitefs.go
    +---> MCP (MCP tools/resources) ← mounts/mcp.go
```

## Key Concepts

### Providers

Providers implement mountable storage backends. They implement optional interfaces based on capabilities (defined in `types/provider.go`):
- `Provider` — base interface (Stat + List)
- `Readable` — read file contents (Open)
- `Writable` — write file contents (Write)
- `Executable` — execute as command (Exec)
- `Searchable` — cross-mount search (Search)
- `Mutable` — namespace operations (Mkdir, Remove, Rename)

Capabilities are detected at runtime via type assertion, not stub methods.

### Mount Table

Mounts use longest-prefix matching with resolve cache. `/tools/github` takes precedence over `/tools` for path `/tools/github/create-issue`.

### Virtual Directories

Child mounts create virtual directories. If `/tools/github` and `/tools/email` are mounted, listing `/tools` shows both as subdirectories.

### File (types/file.go)

Separates "file identity" (Entry/inode) from "open state" (File), following the Linux VFS design. File always supports Read+Close; Seek/Write/Exec discoverable via type assertion.

## Usage Example

```go
// Create VOS instance with vlinux configuration
v := vos.New()
vlinux.Configure(v)

// Mount providers
v.Mount("/tmp", mounts.NewMemFS(vos.PermRW))
v.Mount("/local", mounts.NewLocalFS("/path/to/dir", vos.PermRO))
v.Mount("/db", mounts.NewSQLiteFS("/data.db", vos.PermRW))

// Execute commands via shell
shell := v.Shell("username")
result := shell.Execute(ctx, "ls /tmp")
result := shell.Execute(ctx, "read /local/file.txt")
```

## Shell Features

- Pipes: `cmd1 | cmd2` — shell_parse.go (splitPipe)
- Redirection: `cmd > file`, `cmd >> file` — shell_parse.go (parseRedirection)
- Logical operators: `cmd1 && cmd2`, `cmd1 || cmd2` — shell_exec.go (executeLogicalOps)
- Command groups: `{ cmd1; cmd2 }` — shell_exec.go (executeCommandGroup)
- Environment variables: `$VAR`, `${VAR}` — shell_env.go (expandEnvVars)
- Tilde expansion: `~` -> HOME — shell_env.go (expandTilde)
- Built-in commands: cd, echo, env, history — shell_builtins.go

## Test Structure

测试文件与源文件一一对应：

```
vos/
├── testhelpers_test.go      # 共享 mock providers + helpers
├── types_test.go            # Perm, Entry 类型测试
├── path_test.go             # CleanPath 测试
├── mount_table_test.go      # MountTable 核心测试
├── vos_test.go              # VirtualOS 集成测试
├── shell_test.go            # Shell 核心测试
├── shell_parse_test.go      # 解析器单元测试
├── shell_env_test.go        # 环境变量展开测试
├── shell_external_test.go   # 外部包集成测试
└── mounts/
    ├── common_test.go       # 共享工具测试
    ├── memfs_test.go        # MemFS 测试
    ├── funcfs_test.go       # FuncFS 测试
    ├── localfs_test.go      # LocalFS 测试
    ├── sqlitefs_test.go     # SQLiteFS 测试
    └── mcp_test.go          # MCP 测试
```
