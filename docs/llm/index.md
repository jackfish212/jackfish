# LLM 包

`packages/llm` 是一个通用的 LLM（大型语言模型）客户端库，提供统一的接口来调用多种 LLM 提供商（如 OpenAI、Anthropic）。

## 文档结构

### 教程 (Tutorials)
- [快速开始](./tutorials/getting-started.md) - 5 分钟入门指南

### 操作指南 (How-to Guides)
- [使用工具调用](./how-to/chat-with-tools.md) - 让 LLM 调用自定义函数
- [流式响应](./how-to/streaming.md) - 处理实时流式输出
- [多提供商支持](./how-to/multi-provider.md) - 切换不同 LLM 提供商

### 解释性文档 (Explanations)
- [架构设计](./explanation/architecture.md) - 了解包的内部设计
- [消息与角色](./explanation/messages.md) - 理解消息类型和角色

### 参考文档 (Reference)
- [API 参考](./reference/api.md) - 完整 API 文档
- [错误处理](./reference/errors.md) - 错误类型说明

## 核心功能

- **统一接口**: 单一 `Client` 接口对接多种 LLM 提供商
- **工具调用**: 支持函数调用（Function Calling）
- **流式响应**: 支持 Server-Sent Events (SSE) 流式输出
- **消息构建**: 便捷的消息和请求构建器
- **错误处理**: 标准化的错误类型定义
