# VOS 与 Linux VFS 的架构对比与设计决策

> **文档类型**：Explanation（理解导向）
>
> 本文解释 VOS 在设计上如何借鉴 Linux VFS，哪些地方做了有意的简化，以及为什么这些简化对 VOS 的使用场景是正确的。

## 背景

VOS（Virtual Operating System）是一个面向 AI agent 的虚拟文件系统，将工具、MCP 服务、内存文件、本地磁盘统一到一个路径命名空间下。它的核心抽象借鉴了 Linux VFS（Virtual File System），但两者服务于截然不同的场景：

| | Linux VFS | VOS |
|---|---|---|
| **用户** | 多进程、多用户的通用操作系统 | 单用户 AI agent |
| **规模** | 数十亿文件、数千并发进程 | 数十到数百个虚拟条目 |
| **约束** | POSIX 兼容、硬件设备、网络文件系统 | 轻量、易扩展、对 LLM 友好 |
| **持久性** | 真实磁盘持久化 | 按 Provider 各异（内存/SQLite/远程） |

## 概念映射

### Entry vs inode

**Linux**：`inode` 是文件的唯一身份——每个文件有唯一的 inode number，即使有多个硬链接指向同一文件，inode 只有一个。inode 存储权限、大小、时间戳、链接计数、数据块指针等。

**VOS**：`Entry` 是文件的元数据快照，更接近 `stat(2)` 系统调用的返回值（Linux 中的 `struct kstat`）。它包含名称、路径、权限、大小、MIME 类型、修改时间和扩展元数据。

**关键差异**：

- VOS 没有 inode number——路径就是唯一标识
- VOS 没有硬链接，所以不需要引用计数
- Entry 是值类型的快照，不是持久存在的内核对象

**为什么不加 inode number？** VOS 的 Provider 背后是 MCP server、内存 map、SQLite——它们各自管理文件身份。VOS 只是路径到 Provider 的路由层，不需要自己维护全局文件身份。加 inode number 会要求每个 Provider 实现分配逻辑，增加负担却没有真实消费者（没有硬链接、没有 NFS、没有跨 Provider 的文件身份比较需求）。

### File vs struct file

**Linux**：`struct file` 表示一个打开的文件实例，持有文件位置（offset）、打开模式、关联的 `file_operations` 指针。同一个 inode 可以有多个 `struct file`，各自有独立的读写位置。

**VOS**：`File` 接口遵循相同的设计——它表示打开状态，与 Entry（身份/元数据）分离。File 始终支持 Read + Close，额外的 Seek、Write、Exec 能力通过 Go 类型断言发现。

**这是映射最准确的一对。** 两者在概念上几乎等价，只是实现手段不同（Go interface vs C struct + function pointer table）。

### Provider 能力接口 vs file_operations / inode_operations

**Linux**：`file_operations` 和 `inode_operations` 是 **per-inode** 的操作分派表——同一个文件系统里，普通文件和目录可以有完全不同的 operations struct。此外还有 `super_operations`（文件系统级别）和 `address_space_operations`（页缓存级别）。

**VOS**：`Provider` 是 **per-filesystem**（per-mount）的能力声明。一个 Provider 通过实现可选接口（Readable、Writable、Executable、Searchable、Mutable）声明整个挂载点的能力。

**关键差异**：

- Linux 的 ops 是 per-file 粒度，VOS 的 Provider 能力是 per-mount 粒度
- VOS 更接近 Linux 的 `super_operations`（文件系统级别）而非 per-file dispatch
- VOS 唯一的 per-file dispatch 是 `ExecutableFile` 接口——同一个 Provider 里，不同文件可以有不同的 Exec 实现

**为什么不做 per-file operations？** VOS 的典型 Provider（MemFS、LocalFS、MCP）里所有文件的操作方式是一致的——都通过同样的 Open/Write/Exec 路径。不像 Linux 需要区分字符设备、块设备、管道、socket 等不同类型的 file_operations。per-mount 声明足以覆盖 VOS 的需求，如果未来出现 per-file 差异（已经出现在 ExecutableFile），用 Go 接口自然扩展即可。

### resolveCache vs dcache

**Linux**：`dcache`（dentry cache）缓存目录项——从目录名到 inode 的映射。它是路径查找的核心加速结构，每一级路径组件都要查一次 dcache。

**VOS**：`resolveCache` 缓存的是挂载解析结果——从完整路径到 (Provider, innerPath) 的映射。

**关键差异**：

- Linux dcache 缓存 **逐级路径组件**（/usr → /usr/bin → /usr/bin/ls），VOS 缓存 **完整路径的解析结果**
- Linux dcache 映射到 inode，VOS 映射到 Provider + 相对路径
- VOS 的缓存在任何 mount/unmount 操作时全量失效，而 Linux dcache 有精细的 per-entry 失效机制

**为什么用这种简化？** VOS 的挂载点数量通常在个位数到几十个，路径解析的线性扫描本身就很快。resolveCache 只是避免重复的字符串前缀匹配，不需要 Linux 那种复杂的分层缓存和 LRU 淘汰。全量失效简单可靠，且 mount/unmount 是低频操作。

### MountTable vs mount/namespace

**Linux**：挂载系统支持 mount namespace（每个进程可以有不同的挂载视图）、bind mount、overlay mount、mount propagation 等。

**VOS**：`MountTable` 是全局单一的挂载表，支持最长前缀匹配和虚拟目录。

**为什么不加 mount namespace？** VOS 是单用户（单 agent）系统，没有多进程隔离需求。全局挂载表足以满足"把不同来源的数据/工具挂到不同路径"这个核心需求。

## 有意不实现的 Linux 概念

### 文件描述符表（fd table）

Linux 每个进程维护 fd table 跟踪所有打开的文件。VOS 的 Shell 执行是无状态的——一条命令执行完毕，打开的文件就关闭。没有长期持有文件句柄的场景，fd table 目前无用。

**未来可能引入的时机**：当 agent 需要同时打开多个文件流式处理，或需要 `lsof` 类诊断时。

### Superblock（文件系统元数据）

Linux 的 superblock 存储文件系统级信息（块大小、总空间、可用空间等）。VOS 的 Provider 大多没有有意义的"磁盘"概念——MCP 工具没有大小限制，MemFS 受内存约束，LocalFS 的容量信息可以直接查宿主系统。

### 硬链接 / 符号链接

需要 inode 层支撑，且 VOS 的跨 Provider 路径语义不支持（一个 Provider 里的文件不能链接到另一个 Provider）。

### 页缓存 / address_space_operations

VOS 不管理内存页，Provider 各自决定缓存策略。

## 设计总结

VOS 抓住了 Linux VFS 最有价值的三个抽象：

1. **挂载命名空间** — 异构后端统一到一棵路径树
2. **能力接口** — 文件系统按能力声明自己支持什么操作
3. **身份/状态分离** — Entry（是什么）与 File（打开后怎么用）解耦

同时合理砍掉了不需要的复杂性（inode identity、per-file ops table、fd table、mount namespace、page cache）。**过度模仿 Linux 的复杂性反而会损害 VOS 的轻量优势**——VOS 的价值在于"用最少的概念让 AI agent 统一访问一切"，而非"做一个完整的操作系统"。
