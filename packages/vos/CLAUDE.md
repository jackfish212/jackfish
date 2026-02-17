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

## Architecture

```
Shell (interactive CLI)
    |
    v
VirtualOS (orchestrator)
    |
    v
MountTable (path -> provider resolution)
    |
    +---> MemFS (in-memory)
    +---> LocalFS (host filesystem)
    +---> FuncFS (Go functions as executables)
    +---> SQLiteFS (SQLite-backed)
    +---> MCP (MCP tools/resources)
```

## Key Concepts

### Providers

Providers implement mountable storage backends. They implement optional interfaces based on capabilities:
- `Provider` - base interface (Stat + List)
- `Readable` - read file contents
- `Writable` - write file contents
- `Executable` - execute as command
- `Searchable` - cross-mount search

### Mount Table

Mounts use longest-prefix matching. `/tools/github` takes precedence over `/tools` for path `/tools/github/create-issue`.

### Virtual Directories

Child mounts create virtual directories. If `/tools/github` and `/tools/email` are mounted, listing `/tools` shows both as subdirectories.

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

- Pipes: `cmd1 | cmd2`
- Redirection: `cmd > file`, `cmd >> file`
- Logical operators: `cmd1 && cmd2`, `cmd1 || cmd2`
- Command groups: `{ cmd1; cmd2 }`
- Environment variables: `$VAR`, `${VAR}`
- Tilde expansion: `~` -> HOME
