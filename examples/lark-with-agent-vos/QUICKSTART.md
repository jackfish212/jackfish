# 快速开始指南

## 第一步：配置飞书应用

1. 访问 https://open.feishu.cn/app 创建应用
2. 获取 App ID 和 App Secret
3. 在事件订阅中添加 `im.message.receive_v1` 事件
4. 获取 Verification Token 和 Encrypt Key

## 第二步：配置 LLM

在项目根目录创建 `config.json`：

```json
{
  "default_provider": "openai",
  "providers": {
    "openai": {
      "provider": "openai",
      "api_key": "sk-xxx",
      "base_url": "https://api.openai.com/v1",
      "model": "gpt-4"
    }
  }
}
```

## 第三步：运行

### 方式一：直接运行

```bash
cd examples/lark-with-agent-vos

# 设置环境变量
export FEISHU_APP_ID=xxx
export FEISHU_APP_SECRET=xxx
export FEISHU_VERIFY_TOKEN=xxx
export FEISHU_ENCRYPT_KEY=xxx

# 运行
go run main.go
```

### 方式二：使用脚本

```bash
cd examples/lark-with-agent-vos

# 构建
./build.sh

# 运行（确保已设置环境变量）
./listen.sh
```

## 第四步：在飞书中测试

向你的机器人发送消息，例如：

```
VOS 里有什么文件？
docs 目录下有什么？
readme.md 里写了什么？
```

## 工作原理

1. 你发送消息 → 飞书
2. 飞书推送到 Bot → WebSocket 接收
3. Agent 分析意图 → 调用 LLM
4. LLM 决定执行什么命令 → 返回工具调用
5. 执行 VOS Shell 命令 → 获取结果
6. 结果反馈给 LLM → 生成最终回复
7. 通过 StreamBuffer 缓冲（5秒）→ 发送到飞书

## 故障排查

### Agent 功能未启用

```
[Warning] Failed to load LLM config: ...
[Info] Agent features will be disabled
```

**解决**：确保项目根目录有 `config.json`

### WebSocket 连接失败

```
[Error] Failed to start WebSocket: ...
```

**解决**：检查 `verify-token` 和 `encrypt-key` 配置

### 消息无响应

**解决**：
1. 检查应用是否已发布
2. 检查事件订阅是否配置正确
3. 查看 Bot 日志确认消息是否收到
