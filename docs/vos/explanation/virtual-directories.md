# 虚拟目录

本文档解释 VOS 中的虚拟目录概念和子挂载点合并机制。

## 什么是虚拟目录

虚拟目录是 VOS 中没有直接 Provider 但包含子挂载点的目录路径。例如：

```
挂载:
  /docs    → MemFS (文档)
  /tools   → FuncFS (工具)
  /data    → MemFS (数据)

结构:
  /              → 虚拟目录 (有子挂载点: docs, tools, data)
  /docs          → MemFS
  /tools         → FuncFS
  /data          → MemFS
```

当列出 `/` 目录时，会自动合并子挂载点作为虚拟目录条目。

## 工作原理

### 1. 子挂载点检测

```go
// MountTable 的 ChildMounts 方法
func (m *MountTable) ChildMounts(path string) []Entry {
    // 查找所有以 path 为前缀的挂载点
    // 返回直接子挂载点（非递归）
}
```

### 2. 虚拟目录生成

```go
// VirtualOS.Stat 方法
func (v *VirtualOS) Stat(ctx context.Context, path string) (*Entry, error) {
    // 1. 尝试解析到 Provider
    if p, inner, err := v.mounts.Resolve(path); err == nil {
        if entry, statErr := p.Stat(ctx, inner); statErr == nil {
            entry.Path = path
            return entry, nil
        }
    }

    // 2. 检查是否为虚拟目录（有子挂载点）
    if children := v.mounts.ChildMounts(path); len(children) > 0 {
        return &Entry{
            Name:  baseName(path),
            Path:  path,
            IsDir: true,
            Perm:  PermRX,
        }, nil
    }

    return nil, ErrNotFound
}
```

### 3. 列表合并

```go
// VirtualOS.List 方法
func (v *VirtualOS) List(ctx context.Context, path string, opts ListOpts) ([]Entry, error) {
    var entries []Entry
    seen := make(map[string]bool)

    // 1. 获取 Provider 的条目
    if p, inner, err := v.mounts.Resolve(path); err == nil {
        if provEntries, listErr := p.List(ctx, inner, opts); listErr == nil {
            for _, e := range provEntries {
                // 路径重写
                if !strings.HasPrefix(e.Path, "/") {
                    e.Path = CleanPath(path + "/" + e.Name)
                }
                entries = append(entries, e)
                seen[e.Name] = true
            }
        }
    }

    // 2. 合并子挂载点作为虚拟目录
    for _, child := range v.mounts.ChildMounts(path) {
        if !seen[child.Name] {
            entries = append(entries, child)
            seen[child.Name] = true
        }
    }

    return entries, nil
}
```

## 示例

### 创建嵌套结构

```go
v := vos.New()

// 挂载到不同路径
v.Mount("/docs", mounts.NewMemFS(vos.PermRO))
v.Mount("/tools", mounts.NewFuncFS())
v.Mount("/tools/github", mcpTools)
v.Mount("/tools/email", emailTools)
v.Mount("/data", mounts.NewMemFS(vos.PermRW))

// 列出根目录
entries, _ := v.List(ctx, "/", vos.ListOpts{})
// 输出: [docs/, tools/, data/]

// 列出 /tools
entries, _ = v.List(ctx, "/tools", vos.ListOpts{})
// 输出: [github/, email/, ...] - 包含子挂载点
```

### 嵌套虚拟目录

```
挂载:
  /docs          → MemFS
  /tools/github  → MCP
  /tools/email   → MCP

目录结构:
  /
  ├── docs/              → MemFS
  └── tools/             → 虚拟目录 (有子挂载)
      ├── github/        → MCP
      └── email/         → MCP
```

### Stat 虚拟目录

```go
entry, _ := v.Stat(ctx, "/tools")
// entry: {Name: "tools", Path: "/tools", IsDir: true, Perm: r-x}
```

## 路径解析优先级

VOS 使用最长前缀匹配：

```
挂载:
  /tools       → ProviderA
  /tools/git   → ProviderB

解析 /tools/git/status:
  1. 匹配 /tools/git (更长) → ProviderB, inner="status"
  2. 不会匹配 /tools
```

## 子挂载点可见性

虚拟目录让子挂载点对用户可见：

```go
// 直接挂载
v.Mount("/mcp", mcpServer)

// 等效于:
v.Mount("/mcp/tools", toolProvider)
v.Mount("/mcp/resources", resourceProvider)

// 列表时自动显示
entries, _ := v.List(ctx, "/mcp", vos.ListOpts{})
// 输出: [tools/, resources/]
```

## 实战: 创建虚拟工具目录

```go
// 创建结构化的工具系统
func setupToolSystem(v *vos.VirtualOS) {
    // 主工具目录
    v.Mount("/tools", mounts.NewMemFS(vos.PermRX)) // 虚拟目录

    // GitHub 工具
    github := mounts.NewFuncFS()
    github.RegisterFunc("create-issue", createIssue, mounts.FuncMeta{...})
    github.RegisterFunc("list-repos", listRepos, mounts.FuncMeta{...})
    v.Mount("/tools/github", github)

    // 数据库工具
    db := mounts.NewFuncFS()
    db.RegisterFunc("query", queryDB, mounts.FuncMeta{...})
    db.RegisterFunc("backup", backupDB, mounts.FuncMeta{...})
    v.Mount("/tools/db", db)

    // 文件工具
    files := mounts.NewFuncFS()
    files.RegisterFunc("upload", uploadFile, mounts.FuncMeta{...})
    files.RegisterFunc("download", downloadFile, mounts.FuncMeta{...})
    v.Mount("/tools/files", files)
}

// 用户视角
shell := v.Shell()
shell.SetPath([]string{"/bin", "/tools"})

// 查看工具分类
shell.Execute(ctx, "ls /tools")
// 输出: github/  db/  files/

// 进入分类
shell.Execute(ctx, "ls /tools/github")
// 输出: create-issue  list-repos

// 直接使用
shell.Execute(ctx, "/tools/github/create-issue --title 'Bug'")
```

## 注意事项

1. **空 Provider**: 虚拟目录的父路径可以使用空的 MemFS 作为占位符
2. **权限**: 虚拟目录使用 PermRX（读+执行）
3. **自动生成**: 无需手动创建，ChildMounts 自动处理
4. **递归**: 子挂载点的子挂载点也会正确显示
