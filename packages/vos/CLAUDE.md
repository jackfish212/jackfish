# CLAUDE.md - VOS Package

This file provides guidance to Claude Code (claude.ai/code) when working with the VOS (Virtual Operating System) package.

## Development Commands

```bash
# Run all VOS tests
go test ./...

# Run tests for specific provider
go test ./mounts/localfs_test.go ./mounts/localfs.go -v
go test ./mounts/memfs_test.go ./mounts/memfs.go -v
go test ./mounts/sqlitefs_test.go ./mounts/sqlitefs.go -v
go test ./mounts/mcp_test.go ./mounts/mcp.go -v
go test ./mounts/funcfs_test.go ./mounts/funcfs.go -v

# Run specific test
go test ./... -run TestMemFS_ConcurrentAccess

# Run demo application
go run ./cmd/vos-demo/main.go
```

## Package Overview

VOS (Virtual Operating System) provides a unified filesystem interface where everything — files, tools, services — is accessed through mount points.

### Core Design Philosophy

- **TDD Development**: Always write tests first with user stories (用户故事), then implement until tests pass
- **User-Story Granularity**: Each test represents a user scenario in Chinese
- **Minimal Base Interface**: `Provider` with Stat + List; capabilities via optional interfaces
- **Mount-Based Namespace**: Everything accessed through unified paths regardless of backend
- **Capability Detection**: Runtime type assertions, no stub methods

## Core Architecture

### File Structure

```
vos/
├── vos.go              # VirtualOS orchestrator - main entry point
├── mount.go            # Core types: Perm, Entry, Provider interfaces
├── mount_table.go      # MountTable implementation
├── shell.go            # Shell CLI interface
├── *_test.go           # TDD tests with user stories
└── mounts/             # Provider implementations
    ├── localfs.go      # Local filesystem mount
    ├── memfs.go        # In-memory filesystem
    ├── sqlitefs.go     # SQLite-backed filesystem
    ├── mcp.go          # MCP tools/resources
    ├── funcfs.go       # Go functions as executables
    └── common.go       # Shared utilities
```

### Key Types

#### Permission System (`Perm`)

Unix-style permission bits:
```go
type Perm uint8

const (
    PermRead  Perm = 1 << iota  // r — can read / open
    PermWrite                      // w — can write
    PermExec                       // x — can execute
)

// Common combinations
PermNone = 0
PermRO   = PermRead
PermRW   = PermRead | PermWrite
PermRX   = PermRead | PermExec
PermRWX  = PermRead | PermWrite | PermExec
```

Methods: `CanRead()`, `CanWrite()`, `CanExec()`, `String()`

#### Entry Metadata

```go
type Entry struct {
    Name     string            // base name
    Path     string            // full path within VOS
    IsDir    bool              // true if directory
    Perm     Perm              // permission bits
    Size     int64             // size in bytes
    MimeType string            // MIME type hint
    Modified time.Time         // last modification time
    Meta     map[string]string // extensible metadata
}
```

String format: `-r-x [tool]  create-issue` or `dr-x  tools/`

## Provider Interface System

### Base Provider Interface

Every mountable data source implements:

```go
type Provider interface {
    Stat(ctx context.Context, path string) (*Entry, error)
    List(ctx context.Context, path string, opts ListOpts) ([]Entry, error)
}
```

### Optional Capability Interfaces

Providers implement these as needed (detected via type assertion):

```go
type Readable interface {
    Open(ctx context.Context, path string) (io.ReadCloser, error)
}

type Writable interface {
    Write(ctx context.Context, path string, r io.Reader) error
}

type Executable interface {
    Exec(ctx context.Context, path string, args []string, stdin io.Reader) (io.ReadCloser, error)
}

type Searchable interface {
    Search(ctx context.Context, query string, opts SearchOpts) ([]SearchResult, error)
}
```

**Key Design**: Capabilities detected at runtime via type assertions. No stub methods required.

## VirtualOS Orchestrator

The top-level coordinator that owns the mount table and provides unified operations.

### Creating and Mounting

```go
// Create new VOS instance
v := vos.New()

// Mount a provider at a path
v.Mount("/tools", &MyToolProvider{})

// Unmount
v.Unmount("/tools")
```

### Core Operations

| Method | Purpose | Capability Required |
|--------|---------|---------------------|
| `Stat(ctx, path)` | Get entry metadata | Provider |
| `List(ctx, path, opts)` | List directory entries | Provider |
| `Open(ctx, path)` | Read file content | Readable |
| `Write(ctx, path, r)` | Write file content | Writable |
| `Exec(ctx, path, args, stdin)` | Execute tool/command | Executable |
| `Search(ctx, query, opts)` | Cross-mount search | Searchable |

### Virtual Directory Pattern

VOS supports **virtual directories** — paths without direct providers that have child mounts:

```
Mounts: /tools/github, /tools/email
ChildMounts("/")      → [mnt, tools]
ChildMounts("/tools") → [email, github]
Stat("/tools")        → Returns virtual directory entry
```

## Mount Table System

### Path Resolution

**Longest Prefix Matching**: Records sorted by path length descending for specific-first matching.

```go
// Example:
//   /tools/github → mcpToolProvider
//   Resolve("/tools/github/create-issue")
//     → provider=mcpToolProvider, inner="create-issue"
```

### Path Normalization

`CleanPath()` handles:
- Windows backslashes → forward slashes
- Leading/trailing slashes
- `.` and `..` resolution
- Always starts with `/`

### Key Operations

```go
// Register provider
v.Mount(path, provider)

// Remove mount
v.Unmount(path)

// Resolve path to provider
provider, innerPath, err := v.mounts.Resolve(fullPath)

// Get child mounts (for virtual directories)
children := v.mounts.ChildMounts(path)

// List all mounts
all := v.mounts.All()
```

## Shell Interface

### Built-in Commands

| Command | Purpose | Example |
|---------|---------|---------|
| `ls [path]` | List entries | `ls /tools` |
| `read\|cat <path>` | Read file | `read /tmp/file.txt` |
| `write <path> [content]` | Write content | `write /tmp/hello.txt "Hello"` |
| `stat <path>` | Show metadata | `stat /tools/github/greet` |
| `search\|grep <query> [opts]` | Search | `search demo --scope /tools --max 10` |
| `mount` | List mount points | `mount` |
| `cd [path]` | Change directory | `cd /tmp` |
| `pwd` | Print working directory | `pwd` |

### Path Execution

Non-built-in commands are treated as paths to execute:
- `-h` or `--help` → reads entry for help text
- Directory path → falls back to `ls`
- Executable entry → runs via `Exec()`

### Pipe Support

```go
// Example: read /tmp/data.txt | /bin/tool process
// Split by unquoted pipe characters, respecting quotes
```

### Shell API

```go
// Create shell bound to VOS
sh := v.Shell()

// Execute command string
output, err := sh.Execute(ctx, "ls /tools")

// Or use interactively
sh.SetCwd("/tools")
sh.Execute(ctx, "ls")
```

## Provider Implementations

### LocalFS (`mounts/localfs.go`)

**Purpose**: Mount host directory into VOS.

**Capabilities**: Provider + Readable + Writable + Searchable

**Usage**:
```go
import "jack-fish/vos/mounts"

// Read-only mount
fs, _ := mounts.NewLocalFS("/host/path", mounts.RO)
v.Mount("/mnt", fs)

// Read-write mount
fs, _ := mounts.NewLocalFS("/host/path", mounts.RW)
v.Mount("/home", fs)
```

**Features**:
- Maps VOS paths to host filesystem
- Permission checking (RO vs RW)
- Recursive file search
- Creates parent directories on write

### MemFS (`mounts/memfs.go`)

**Purpose**: In-memory filesystem for ephemeral data.

**Capabilities**: Provider + Readable + Writable

**Usage**:
```go
fs := mounts.NewMemFS()
v.Mount("/tmp", fs)

// Programmatic setup
fs.AddFile("/config.json", []byte("{}"), vos.PermRW)
fs.AddDir("/logs", vos.PermRWX)
```

**Features**:
- Thread-safe (sync.RWMutex)
- Implicit directories
- No persistence

### SQLiteFS (`mounts/sqlitefs.go`)

**Purpose**: SQLite-backed filesystem with persistence.

**Capabilities**: Provider + Readable + Writable

**Usage**:
```go
fs, _ := mounts.NewSQLiteFS("/data/vos.db")
v.Mount("/data", fs)

// Clean up
defer fs.Close()
```

**Schema**:
```sql
CREATE TABLE files (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    path TEXT UNIQUE NOT NULL,
    content BLOB,
    is_dir BOOLEAN NOT NULL DEFAULT 0,
    perm INTEGER NOT NULL DEFAULT 1,
    modified INTEGER NOT NULL DEFAULT 0,
    meta TEXT
);
```

### MCP (`mounts/mcp.go`)

**Purpose**: Expose MCP servers as filesystem tools/resources.

**Two Providers**:

#### MCPToolProvider

**Capabilities**: Provider + Readable + Executable + Searchable

Exposes MCP tools and prompts as executable entries (r-x).

```go
import "jack-fish/vos/mounts"

// Mount MCP tools and prompts
mounts.MountMCP(v, "/demo", mcpClient)

// This creates:
//   /demo/tools  → MCPToolProvider (tools + prompts, r-x)
//   /demo/data   → MCPResourceProvider (resources, r--)
```

**Meta**: `kind="tool"|"prompt"`, `description=...`

**CLI Integration**:
- Tool names: `create_issue` → `create-issue` (kebab-case)
- Help text via `Open()` returns formatted usage
- Execution parses CLI args, converts to JSON

#### MCPResourceProvider

**Capabilities**: Provider + Readable + Searchable

Exposes MCP resources as readable file entries (r--).

**Meta**: `kind="resource"`, `uri=...`, `description=...`

### FuncFS (`mounts/funcfs.go`)

**Purpose**: Register Go functions as executable binaries.

**Capabilities**: Provider + Readable + Executable

**Usage**:
```go
fs := mounts.NewFuncFS()

// Register function
fs.RegisterFunc("greet", func(ctx context.Context, args []string, stdin string) (string, error) {
    return "Hello!", nil
}, mounts.FuncMeta{
    Description: "Greet the user",
    Usage:       "greet [--loud]",
})

v.Mount("/bin", fs)
```

**Meta**: `kind="func"`, `description=...`, `usage=...`

## Error Handling

### Standard Errors

| Error | When Used |
|-------|------------|
| `ErrNotFound` | Path/mount doesn't exist |
| `ErrNotExecutable` | Path not executable / provider doesn't implement Executable |
| `ErrNotReadable` | Permission denied: not readable |
| `ErrNotWritable` | Permission denied: not writable |
| `ErrIsDir` | Path is a directory (when expecting file) |
| `ErrNotDir` | Path is not a directory (when expecting dir) |
| `ErrAlreadyMounted` | Mount path already exists |
| `ErrNotSupported` | Operation not supported by provider |

### Error Patterns

- Wrap with context: `fmt.Errorf("%w: %s", ErrNotFound, path)`
- Permission checks before operations
- Descriptive errors with interface type on assertion failures

## Test Patterns (TDD)

### User Story Format

Tests use Chinese user stories to describe behavior:

```go
// TestMemFS_ConcurrentAccess 验证用户希望并发读写内存文件系统。
// 用户故事：用户希望在多线程环境下安全地使用 VOS。
func TestMemFS_ConcurrentAccess(t *testing.T) {
```

### Test Structure

```go
tests := []struct {
    name       string
    userStory  string  // Chinese description
    setup      func()
    path       string
    wantErr    error
    checkEntry func(*testing.T, *Entry)
}{
    {
        name:      "stat existing file",
        userStory: "用户希望获取已存在文件的元数据",
        path:      "/existing.txt",
        checkEntry: func(t *testing.T, e *Entry) {
            assert.Equal(t, "existing.txt", e.Name)
        },
    },
    // ...
}
```

### Common Test Scenarios

1. **Happy path** - Normal operation succeeds
2. **Error cases** - Missing resources, permission denied
3. **Edge cases** - Empty paths, root directory, special characters
4. **Concurrent access** - Thread safety
5. **Persistence** - Data survives close/reopen (SQLiteFS)

## Creating a New Provider

### Step 1: Implement Base Provider

```go
type MyProvider struct {
    // your fields
}

func (p *MyProvider) Stat(ctx context.Context, path string) (*vos.Entry, error) {
    return &vos.Entry{
        Name:  baseName(path),
        Path:  path,
        IsDir: false,
        Perm:  vos.PermRO,
    }, nil
}

func (p *MyProvider) List(ctx context.Context, path string, opts vos.ListOpts) ([]vos.Entry, error) {
    return []vos.Entry{{...}}, nil
}
```

### Step 2: Add Optional Capabilities

```go
// Make it readable
func (p *MyProvider) Open(ctx context.Context, path string) (io.ReadCloser, error) {
    return io.NopCloser(strings.NewReader("content")), nil
}

// Make it writable
func (p *MyProvider) Write(ctx context.Context, path string, r io.Reader) error {
    // write implementation
    return nil
}
```

### Step 3: Mount to VOS

```go
v := vos.New()
v.Mount("/mypath", &MyProvider{...})
```

## Key Architectural Patterns

1. **Capability Detection**: Use type assertions to detect optional interfaces at runtime
2. **Virtual Directories**: Directories exist implicitly if they have child mounts
3. **Longest Prefix Matching**: Sort mounts by path length descending for specific-first matching
4. **Path Rewriting**: Provider paths are relative to mount point, rewritten to absolute VOS paths
5. **Permission Checking**: Check permissions before operations, return capability-specific errors
6. **Thread Safety**: Mount table and providers use mutex protection

## Dependencies

```go
require (
    github.com/dustin/go-humanize v1.0.1
    github.com/google/uuid v1.6.0
    github.com/mattn/go-isatty v0.0.20
    github.com/ncruces/go-strftime v1.0.0
    golang.org/x/exp v0.0.0-20251023183803-a4bb9ffd2546
    golang.org/x/sys v0.37.0
    modernc.org/sqlite v1.45.0
)
```
