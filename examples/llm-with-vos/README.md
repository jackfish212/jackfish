# LLM 与 VOS 集成示例

这个示例展示了如何将 LLM（大语言模型）与 VOS（虚拟操作系统）集成，让 LLM 能够通过工具调用来探索和操作虚拟文件系统。

## 功能特点

- **VOS Shell Tool**: 将 VOS 的 Shell 命令包装为 LLM 工具
- **自主探索**: LLM 自主决定执行哪些命令来探索文件系统
- **实时反馈**: 打印所有工具调用和输出过程
- **结构总结**: LLM 最终总结出 VOS 的完整结构

## 运行示例

### 前置条件

1. 确保项目根目录存在 `config.json` 配置文件，内容类似：

```json
{
  "default_provider": "openai",
  "providers": {
    "openai": {
      "provider": "openai",
      "api_key": "your-api-key",
      "base_url": "https://api.openai.com/v1",
      "model": "gpt-4"
    }
  }
}
```

2. 安装依赖：

```bash
cd examples/llm-with-vos
go mod tidy
```

### 运行

```bash
# 在 examples/llm-with-vos 目录下运行
go run main.go

# 或者编译后运行
go build -o llm-vos-demo
./llm-vos-demo
```

## VOS 演示环境

程序会创建一个包含以下内容的 VOS 虚拟文件系统：

### 挂载点结构

```
/
├── docs/           # 文档目录（只读）
│   ├── readme.md        # VOS 介绍
│   ├── architecture.md  # 架构设计文档
│   └── tutorial.md      # 快速入门教程
│
├── data/           # 数据目录（只读）
│   ├── users.json       # 用户数据
│   ├── config.yaml      # 配置文件
│   └── stats.txt        # 统计信息
│
├── bin/            # 可执行函数目录
│   ├── greet            # 问候函数
│   ├── echo             # 回显函数
│   ├── count            # 统计函数
│   └── uppercase        # 大写转换函数
│
├── system/         # 系统信息目录（只读）
│   ├── version.txt      # 版本信息
│   └── about.txt        # 关于信息
│
└── tmp/            # 临时目录（可读写）
```

### 可用命令

LLM 可以通过 `vos_shell` 工具执行以下命令：

- `ls [path]` - 列出目录内容
- `read <path>` - 读取文件内容
- `stat <path>` - 查看文件详细信息
- `cd <path>` - 切换目录
- `pwd` - 显示当前目录
- `mount` - 显示所有挂载点
- `search <query>` - 搜索文件
- `/bin/<func> [args]` - 执行可执行函数

## 工作流程

1. **初始化**: 创建 LLM 客户端和 VOS 实例
2. **工具注册**: 将 VOS Shell 包装为 LLM 工具
3. **对话循环**: 
   - LLM 决定执行哪些命令
   - 程序执行命令并返回结果
   - LLM 分析结果并继续探索
   - 直到 LLM 完成探索并给出总结
4. **输出**: 打印完整的探索过程和最终总结

## 预期输出

程序会实时打印：

- 每轮对话的序号
- AI 的文本回复
- 工具调用详情（命令和输出）
- Token 使用统计
- 最终的结构总结

## 示例输出片段

```
================================================================================
LLM 与 VOS 集成演示
让 LLM 自主探索虚拟文件系统并总结其结构
================================================================================

正在初始化虚拟文件系统...
开始对话循环...

------------------------------ 第 1 轮对话 ------------------------------

🔧 工具调用 (共 1 个):

  [1] 工具: vos_shell
      命令: ls /
      输出:
        docs    [dir] r-x
        data    [dir] r-x
        bin     [dir] r-x
        system  [dir] r-x
        tmp     [dir] rwx

📊 Token 使用: prompt=450, completion=45, total=495

...
```