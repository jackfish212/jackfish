# VOS 包

`packages/vos` (Virtual Operating System) 是一个虚拟操作系统框架，提供统一的文件系统接口，将各种数据源、函数、服务统一挂载为文件系统结构。

## 文档结构

### 教程 (Tutorials)
- [快速开始](./tutorials/getting-started.md) - 5 分钟入门指南
- [构建 AI Agent 工具系统](./tutorials/build-agent-tool-system.md) - 集成 LLM 的实战教程

### 操作指南 (How-to Guides)
- [挂载文件系统](./how-to/mount-filesystems.md) - 使用各种存储后端
- [创建可执行函数](./how-to/create-functions.md) - 将 Go 函数注册为命令
- [构建命令行 Shell](./how-to/build-shell.md) - 使用内置 Shell 接口
- [跨挂载点搜索](./how-to/search.md) - 搜索功能使用

### 解释性文档 (Explanations)
- [架构设计](./explanation/architecture.md) - 了解 VOS 内部设计
- [Provider 接口系统](./explanation/provider-interfaces.md) - 理解能力检测机制
- [虚拟目录](./explanation/virtual-directories.md) - 理解子挂载点合并

### 参考文档 (Reference)
- [API 参考](./reference/api.md) - 完整 API 文档
- [Provider 实现](./reference/providers.md) - 各存储后端对比
- [错误处理](./reference/errors.md) - 错误类型说明

## 核心特性

- **统一挂载点**: 将不同存储后端挂载到统一路径树
- **最小接口**: Provider 只需实现 Stat 和 List
- **能力检测**: 运行时类型断言，无需 stub 方法
- **类 Unix 体验**: 提供 Shell 命令行操作
- **可扩展性**: 轻松添加新的存储后端

## 使用场景

- 构建 AI Agent 的工具系统
- 统一管理多种数据源
- 创建虚拟的可执行环境
- 实现类似容器的隔离环境
