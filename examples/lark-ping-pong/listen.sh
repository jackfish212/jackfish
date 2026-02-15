#!/bin/bash
# 监听模式 - 测试 ping-pong 自动回复

# 加载测试环境变量
if [ -f "../../.env.test" ]; then
    export $(grep -v '^#' ../../.env.test | xargs)
fi

echo "Starting lark-ping-pong in listen mode..."
echo "App ID: ${FEISHU_TEST_APP_ID:0:20}..."
echo ""
echo "Send 'ping' to the bot, and it will reply with 'pong: received ping'"
echo "Press Ctrl+C to stop"
echo ""

cd apps/lark-ping-pong

# 注意：需要先在飞书应用中配置事件订阅
# 获取 verificationToken 和 encryptKey 后添加到 .env.test
if [ -z "$FEISHU_TEST_VERIFICATION_TOKEN" ] || [ -z "$FEISHU_TEST_ENCRYPT_KEY" ]; then
    echo "Warning: FEISHU_TEST_VERIFICATION_TOKEN and FEISHU_TEST_ENCRYPT_KEY not set"
    echo "Running in interactive mode instead..."
    go run main.go \
        -app-id "$FEISHU_TEST_APP_ID" \
        -app-secret "$FEISHU_TEST_APP_SECRET" \
        -chat-id "$FEISHU_TEST_RECEIVE_ID"
else
    go run main.go \
        -app-id "$FEISHU_TEST_APP_ID" \
        -app-secret "$FEISHU_TEST_APP_SECRET" \
        -verify-token "$FEISHU_TEST_VERIFICATION_TOKEN" \
        -encrypt-key "$FEISHU_TEST_ENCRYPT_KEY" \
        -chat-id "$FEISHU_TEST_RECEIVE_ID"
fi
