# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Development Commands

This is a Go workspace project using Go 1.24.0.

```bash
# Run all tests across all packages
go test ./...

# Run tests for a specific package
go test ./packages/vos/...
go test ./packages/llm/...

# Run a specific test
go test ./packages/vos/... -run TestSpecificFunction

# Run tests with verbose output
go test ./packages/vos/... -v

# Build all packages
go build ./...
```

## Project Architecture

JackFish is a Go workspace project containing two main packages that work together:

### Core Philosophy: TDD with User Stories
- **Always write tests first** - before implementing any functionality
- Tests are organized as **user stories** (in Chinese) describing expected behavior
- Example test structure: "我希望这个接口符合哪些行为" (I expect this interface to behave in certain ways)
- Continue implementation until all tests pass

### 1. LLM Package (`packages/llm/`)
**Purpose**: Unified LLM client interface supporting multiple providers

**Key Architecture**:
- **Provider Pattern**: Extensible provider system with `Provider` interface
- **Capability Detection**: Optional interfaces like `StreamingClient` detected via type assertion
- **Registry Pattern**: `ProviderRegistry` manages provider registration and client creation
- **Dynamic Parameters**: `Extra map[string]any` supports provider-specific parameters

**Core Interfaces**:
```go
type Client interface {
    Chat(ctx context.Context, req *ChatRequest) (*ChatResponse, error)
}

type StreamingClient interface {
    Client
    ChatStream(ctx context.Context, req *ChatRequest) (<-chan ChatStreamChunk, error)
}
```

**Provider Extension**:
To add a new LLM provider:
1. Implement `llm.Provider` interface with `Name()`, `Client()`, and `Validate()`
2. Implement `llm.Client` (and optionally `llm.StreamingClient`)
3. Register with `llm.RegisterProvider(&MyProvider{})`

### 2. VOS Package (`packages/vos/`)
**Purpose**: Virtual Operating System providing a unified filesystem interface where everything — files, tools, services — is accessed through mount points.

**Quick Start**:
```go
// Create VOS and mount a provider
v := vos.New()
v.Mount("/tools", &MyToolProvider{})

// Use unified operations
v.Stat(ctx, "/tools/my-tool")
v.Open(ctx, "/tools/my-tool")
v.Exec(ctx, "/tools/my-tool", args, stdin)
```

**Key Concepts**:
- **Mount System**: Everything accessed through mount points
- **Provider Pattern**: Minimal `Provider` interface (Stat + List) with optional capabilities
- **Capability Detection**: Optional interfaces (Readable, Writable, Executable, Searchable) detected at runtime
- **Shell Interface**: CLI with built-in commands (ls, read, write, search, cd, pwd)

**For detailed VOS documentation**, see [`packages/vos/CLAUDE.md`](packages/vos/CLAUDE.md)
