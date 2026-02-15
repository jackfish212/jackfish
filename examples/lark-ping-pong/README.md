# Lark Ping Pong - 飞书消息监听示例

这是一个简单的飞书机器人示例，用于演示如何监听飞书消息并自动回复。

## 功能

1. **监听模式**（默认）：启动 WebSocket 监听飞书消息
   - 接收 "ping" 消息
   - 自动回复 "pong"

2. **交互模式**（提供 `open-id` 时）：
   - 通过命令行交互式发送消息给指定用户
   - **同时自动启动监听**（如果提供了 verify-token，会同时接收消息）

## 使用方法

### 1. 监听模式（自动回复 ping-pong）

```bash
# 使用命令行参数
./lark-ping-pong \
  -app-id YOUR_APP_ID \
  -app-secret YOUR_APP_SECRET \
  -verify-token YOUR_VERIFY_TOKEN \
  -encrypt-key YOUR_ENCRYPT_KEY

# 或使用环境变量
export FEISHU_APP_ID=YOUR_APP_ID
export FEISHU_APP_SECRET=YOUR_APP_SECRET
export FEISHU_VERIFY_TOKEN=YOUR_VERIFY_TOKEN
export FEISHU_ENCRYPT_KEY=YOUR_ENCRYPT_KEY

./lark-ping-pong
```

在飞书中向机器人发送 "ping"，它会自动回复 "pong"。

### 2. 交互模式（主动发送消息）

```bash
# 使用命令行参数
./lark-ping-pong \
  -app-id YOUR_APP_ID \
  -app-secret YOUR_APP_SECRET \
  -open-id ou_xxxxxxxxxxxx

# 或使用环境变量
export FEISHU_OPEN_ID=ou_xxxxxxxxxxxx

./lark-ping-pong
```

进入交互模式后，你可以输入消息并发送：

```
[Interactive Mode] Sending messages to Open ID: ou_xxxxxxxxxxxx
[Info] Type your message and press Enter to send
[Info] Type 'quit' or 'exit' to stop
[Info] Press Ctrl+C to stop
> 你好
[Sent] To ou_xxxxxxxxxxxx: 你好
> 今天天气不错
[Sent] To ou_xxxxxxxxxxxx: 今天天气不错
> quit
[Exiting] Goodbye!
```

**注意**：如果同时提供了 `verify-token`，交互模式下也会监听并自动回复 "ping" 消息。

### 3. 使用 .env.test 文件测试

```bash
# 从项目根目录运行
cd apps/lark-ping-pong

# 复制测试环境变量（Windows）
set FEISHU_APP_ID=YOUR_APP_ID
set FEISHU_APP_SECRET=YOUR_APP_SECRET
set FEISHU_VERIFY_TOKEN=YOUR_VERIFY_TOKEN

# 启动监听
go run main.go
```

## 配置说明

| 参数 | 环境变量 | 说明 | 必需 |
|------|-----------|------|------|
| `app-id` | `FEISHU_APP_ID` | 飞书应用 ID | ✅ |
| `app-secret` | `FEISHU_APP_SECRET` | 飞书应用密钥 | ✅ |
| `verify-token` | `FEISHU_VERIFY_TOKEN` | 验证令牌（用于 WebSocket 监听） | ❌ |
| `encrypt-key` | `FEISHU_ENCRYPT_KEY` | 加密密钥（用于 WebSocket） | ❌ |
| `open-id` | `FEISHU_OPEN_ID` | 用户 Open ID（用于交互模式） | ❌ |

## 模式说明

### 模式选择逻辑

- **提供 `open-id`** → 进入交互模式，可以主动发送消息
- **不提供 `open-id`** → 进入监听模式，监听并自动回复消息

### 监听模式
- 需要配置 `verify-token` 和 `encrypt-key`
- 通过 WebSocket 连接接收实时消息
- 自动回复 "ping" 消息

### 交互模式
- 需要提供 `open-id`（目标用户的 Open ID）
- 通过命令行输入消息并发送
- **自动启动监听**：如果配置了 `verify-token`，会同时启动 WebSocket 监听并自动回复消息
- 如果没有配置 `verify-token`，则只能发送消息，无法接收

## 飞书应用配置

### 监听模式配置

1. **创建应用**：https://open.feishu.cn/app
2. **获取凭证**：App ID 和 App Secret
3. **配置事件订阅**：
   - 在应用管理中找到 "事件订阅"
   - 添加 "接收消息" 事件（`im.message.receive_v1`）
   - 获取 Verification Token 和 Encrypt Key
4. **发布应用**：发布到指定群组或组织

### 获取 Open ID

要使用交互模式，需要获取目标用户的 Open ID：

1. 在飞书应用中添加 "获取用户信息" 权限
2. 通过用户手机号或邮箱获取用户信息
3. 从返回结果中获取 `open_id`

## 消息格式

- 接收消息：`ping`
- 自动回复：`pong`
- 交互模式：自由输入任意文本消息
