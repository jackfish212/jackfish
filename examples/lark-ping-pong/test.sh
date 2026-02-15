#!/bin/bash
# 测试 lark-ping-pong 示例

# 加载测试环境变量
if [ -f "../../.env.test" ]; then
    export $(grep -v '^#' ../../.env.test | xargs)
fi

echo "Starting lark-ping-pong with test configuration..."
echo "App ID: ${FEISHU_TEST_APP_ID:0:20}..."

cd apps/lark-ping-pong
go run main.go \
    -app-id "$FEISHU_TEST_APP_ID" \
    -app-secret "$FEISHU_TEST_APP_SECRET" \
    -chat-id "$FEISHU_TEST_RECEIVE_ID"
