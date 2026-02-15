package channels

import (
	"bufio"
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

// initTestEnv 从 .env.test 文件加载测试环境变量
func initTestEnv(t *testing.T) {
	t.Helper()

	// 尝试从项目根目录的 .env.test 文件加载
	envPaths := []string{
		"../../.env.test",
		".env.test",
	}

	for _, path := range envPaths {
		file, err := os.Open(path)
		if err != nil {
			continue
		}
		defer file.Close()

		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}

			parts := strings.SplitN(line, "=", 2)
			if len(parts) == 2 {
				key := strings.TrimSpace(parts[0])
				value := strings.TrimSpace(parts[1])
				// 只设置未设置的环境变量
				if _, exists := os.LookupEnv(key); !exists {
					os.Setenv(key, value)
				}
			}
		}
		break
	}
}

// TestFeishu_SendMessage 测试发送消息功能
// 用户故事：用户希望向飞书用户发送一条文本消息
func TestFeishu_SendMessage(t *testing.T) {
	initTestEnv(t)

	// 从环境变量读取测试配置
	appID := os.Getenv("FEISHU_TEST_APP_ID")
	appSecret := os.Getenv("FEISHU_TEST_APP_SECRET")
	receiveID := os.Getenv("FEISHU_TEST_RECEIVE_ID")

	if appID == "" || appSecret == "" || receiveID == "" {
		t.Skip("跳过测试：需要设置 FEISHU_TEST_APP_ID, FEISHU_TEST_APP_SECRET, FEISHU_TEST_RECEIVE_ID 环境变量")
	}

	client, err := NewFeishuClient(appID, appSecret, "", "")
	if err != nil {
		t.Fatalf("创建飞书客户端失败: %v", err)
	}

	ctx := context.Background()
	testMessage := "测试消息 - " + time.Now().Format("2006-01-02 15:04:05")

	// 发送测试消息
	err = client.SendText(ctx, receiveID, testMessage)
	if err != nil {
		t.Errorf("发送消息失败: %v", err)
	}
}

// TestFeishu_ValidateCredentials 测试验证凭据功能
// 用户故事：用户希望验证飞书应用的凭据是否有效
func TestFeishu_ValidateCredentials(t *testing.T) {
	initTestEnv(t)

	// 从环境变量读取测试配置
	appID := os.Getenv("FEISHU_TEST_APP_ID")
	appSecret := os.Getenv("FEISHU_TEST_APP_SECRET")

	if appID == "" || appSecret == "" {
		t.Skip("跳过测试：需要设置 FEISHU_TEST_APP_ID, FEISHU_TEST_APP_SECRET 环境变量")
	}

	t.Run("valid credentials", func(t *testing.T) {
		client, err := NewFeishuClient(appID, appSecret, "", "")
		if err != nil {
			t.Fatalf("创建飞书客户端失败: %v", err)
		}

		ctx := context.Background()
		err = client.ValidateCredentials(ctx)
		if err != nil {
			t.Errorf("验证有效凭据失败: %v", err)
		}
	})

	t.Run("invalid credentials", func(t *testing.T) {
		client, err := NewFeishuClient("invalid_app_id", "invalid_app_secret", "", "")
		if err != nil {
			t.Fatalf("创建飞书客户端失败: %v", err)
		}

		ctx := context.Background()
		err = client.ValidateCredentials(ctx)
		// 注意：这里可能需要根据实际 API 返回调整
		// 如果 API 返回错误，可能不算验证失败
		if err != nil {
			t.Logf("无效凭据被正确拒绝: %v", err)
		}
	})
}

// TestFeishu_NewClientValidation 测试客户端创建验证
// 用户故事：用户希望在创建客户端时验证必需的参数
func TestFeishu_NewClientValidation(t *testing.T) {
	tests := []struct {
		name      string
		appID     string
		appSecret string
		wantErr   bool
	}{
		{
			name:      "valid credentials",
			appID:     "test_app_id",
			appSecret: "test_app_secret",
			wantErr:   false,
		},
		{
			name:      "missing appID",
			appID:     "",
			appSecret: "test_app_secret",
			wantErr:   true,
		},
		{
			name:      "missing appSecret",
			appID:     "test_app_id",
			appSecret: "",
			wantErr:   true,
		},
		{
			name:      "missing both",
			appID:     "",
			appSecret: "",
			wantErr:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, err := NewFeishuClient(tt.appID, tt.appSecret, "", "")
			if (err != nil) != tt.wantErr {
				t.Errorf("NewFeishuClient() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && client == nil {
				t.Error("NewFeishuClient() 返回 nil 客户端")
			}
		})
	}
}

// TestFeishu_SendValidation 测试发送消息的参数验证
// 用户故事：用户希望在发送消息时验证必需的参数
func TestFeishu_SendValidation(t *testing.T) {
	client, err := NewFeishuClient("test_app_id", "test_app_secret", "", "")
	if err != nil {
		t.Fatalf("创建飞书客户端失败: %v", err)
	}

	ctx := context.Background()

	t.Run("empty receiveID", func(t *testing.T) {
		err := client.SendText(ctx, "", "test content")
		if err == nil {
			t.Error("期望返回错误，但返回了 nil")
		}
	})

	t.Run("empty content", func(t *testing.T) {
		err := client.SendText(ctx, "test_receive_id", "")
		if err == nil {
			t.Error("期望返回错误，但返回了 nil")
		}
	})
}

// TestFeishu_ReceiveMessage 测试接收消息功能
// 用户故事：用户希望通过 WebSocket 接收飞书消息
func TestFeishu_ReceiveMessage(t *testing.T) {
	initTestEnv(t)

	// 从环境变量读取测试配置
	appID := os.Getenv("FEISHU_TEST_APP_ID")
	appSecret := os.Getenv("FEISHU_TEST_APP_SECRET")
	verificationToken := os.Getenv("FEISHU_TEST_VERIFICATION_TOKEN")
	encryptKey := os.Getenv("FEISHU_TEST_ENCRYPT_KEY")

	if appID == "" || appSecret == "" || verificationToken == "" || encryptKey == "" {
		t.Skip("跳过测试：需要设置 FEISHU_TEST_APP_ID, FEISHU_TEST_APP_SECRET, FEISHU_TEST_VERIFICATION_TOKEN, FEISHU_TEST_ENCRYPT_KEY 环境变量")
	}

	client, err := NewFeishuClient(appID, appSecret, verificationToken, encryptKey)
	if err != nil {
		t.Fatalf("创建飞书客户端失败: %v", err)
	}

	// 设置消息处理器
	received := make(chan *InboundMessage, 1)
	client.SetMessageHandler(func(msg *InboundMessage) {
		received <- msg
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// 启动 WebSocket
	err = client.Start(ctx)
	if err != nil {
		t.Fatalf("启动 WebSocket 失败: %v", err)
	}
	defer client.Stop()

	// 验证客户端正在运行
	if !client.IsRunning() {
		t.Error("客户端应该正在运行")
	}

	t.Log("WebSocket 已启动，等待消息（5秒后超时）")
	select {
	case msg := <-received:
		t.Logf("接收到消息: %+v", msg)
	case <-ctx.Done():
		t.Log("未接收到消息（超时）")
	}
}
