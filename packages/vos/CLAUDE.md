# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## packages/vos: Virtual Operating System

VOS (Virtual Operating System) provides a unified filesystem interface where everything—files, tools, services—is accessed through mount points. It's a virtual filesystem that aggregates multiple storage backends under a single namespace.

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
├── mount_table.go           # MountTable + dentryCache + Resolve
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

Mounts use longest-prefix matching with dentry cache. `/tools/github` takes precedence over `/tools` for path `/tools/github/create-issue`.

### Virtual Directories

Child mounts create virtual directories. If `/tools/github` and `/tools/email` are mounted, listing `/tools` shows both as subdirectories.

### File (types/file.go)

Separates "file identity" (Entry/inode) from "open state" (File), following the Linux VFS design. File always supports Read+Close; Seek/Write/Exec discoverable via type assertion.

## Usage Example

```go
// Create VOS instance
v, err := vos.StartVOS()

// Register builtins at /bin
builtins.RegisterBuiltins(v, "/bin")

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
└── shell_external_test.go   # 外部包集成测试
```
