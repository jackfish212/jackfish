package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/jackfish212/jackfish/channels"
)

var (
	appID            = flag.String("app-id", "", "Feishu App ID (or use FEISHU_APP_ID env)")
	appSecret        = flag.String("app-secret", "", "Feishu App Secret (or use FEISHU_APP_SECRET env)")
	verificationToken = flag.String("verify-token", "", "Feishu Verification Token (or use FEISHU_VERIFY_TOKEN env)")
	encryptKey       = flag.String("encrypt-key", "", "Feishu Encrypt Key (optional, for encrypted events)")
	openID           = flag.String("open-id", "", "Feishu Open ID for interactive mode (send messages to this user)")
)

func main() {
	flag.Parse()

	// 从环境变量读取配置
	appID := getEnv(*appID, "FEISHU_APP_ID")
	appSecret := getEnv(*appSecret, "FEISHU_APP_SECRET")
	verificationToken := getEnv(*verificationToken, "FEISHU_VERIFY_TOKEN")
	encryptKey := getEnv(*encryptKey, "FEISHU_ENCRYPT_KEY")
	openID := getEnv(*openID, "FEISHU_OPEN_ID")

	// 验证必需参数
	if appID == "" || appSecret == "" {
		log.Fatal("Error: app-id and app-secret are required")
	}

	// 创建飞书客户端
	client, err := channels.NewFeishuClient(appID, appSecret, verificationToken, encryptKey)
	if err != nil {
		log.Fatalf("Failed to create Feishu client: %v", err)
	}

	// 如果提供了 open_id，进入交互模式
	if openID != "" {
		runInteractiveMode(client, openID)
		return
	}

	// 否则运行 WebSocket 监听模式
	runWebSocketMode(client)
}

// runInteractiveMode 运行交互模式（主动发送消息 + 被动接收消息）
func runInteractiveMode(client *channels.FeishuClient, openID string) {
	log.Printf("[Interactive Mode] Sending messages to Open ID: %s", openID)
	log.Printf("[Info] Type your message and press Enter to send")
	log.Printf("[Info] Type 'quit' or 'exit' to stop")
	log.Printf("[Info] Press Ctrl+C to stop")

	ctx := context.Background()
	reader := bufio.NewReader(os.Stdin)

	// 设置消息处理器（同时用于监听模式）
	client.SetMessageHandler(func(msg *channels.InboundMessage) {
		log.Printf("[Received] Sender: %s | Chat: %s | ChatType: %s | Content: %s",
			msg.SenderID, msg.ChatID, msg.ChatType, msg.Content)

		// 如果消息内容是 "ping"，回复 "pong"
		if msg.Content == "ping" {
			response := "pong"
			if err := client.ReplyText(context.Background(), msg, response); err != nil {
				log.Printf("[Error] Failed to send pong: %v", err)
			} else {
				log.Printf("[Sent] Pong to %s: %s", msg.GetReceiveID(), response)
			}
		}
	})

	// 尝试启动 WebSocket 监听
	if err := client.Start(ctx); err != nil {
		log.Printf("[Warning] Failed to start WebSocket: %v", err)
		log.Printf("[Info] Continuing in send-only mode (verify-token may be missing)")
	} else {
		log.Printf("[Info] WebSocket listener started, can receive messages now")
	}

	// 消息发送循环
	for {
		fmt.Print("> ")
		text, err := reader.ReadString('\n')
		if err != nil {
			log.Printf("[Error] Failed to read input: %v", err)
			continue
		}

		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}

		// 检查退出命令
		if text == "quit" || text == "exit" {
			log.Println("[Exiting] Goodbye!")
			break
		}

		// 发送消息
		if err := client.Send(ctx, openID, channels.ReceiveIDTypeOpenID, channels.MsgTypeText, text); err != nil {
			log.Printf("[Error] Failed to send message: %v", err)
		} else {
			log.Printf("[Sent] To %s: %s", openID, text)
		}
	}

	client.Stop()
}

// runWebSocketMode 运行 WebSocket 监听模式（被动接收消息）
func runWebSocketMode(client *channels.FeishuClient) {
	// 设置消息处理器
	client.SetMessageHandler(func(msg *channels.InboundMessage) {
		log.Printf("[Received] Sender: %s | Chat: %s | ChatType: %s | Content: %s",
			msg.SenderID, msg.ChatID, msg.ChatType, msg.Content)

		// 如果消息内容是 "ping"，回复 "pong"
		if msg.Content == "ping" {
			response := "pong"
			if err := client.ReplyText(context.Background(), msg, response); err != nil {
				log.Printf("[Error] Failed to send pong: %v", err)
			} else {
				log.Printf("[Sent] Pong to %s: %s", msg.GetReceiveID(), response)
			}
		}
	})

	// 启动 WebSocket 连接
	ctx := context.Background()
	log.Printf("[Starting] WebSocket connection to Feishu...")
	log.Printf("[Info] Send 'ping' to the bot in Feishu, and it will reply with 'pong'")
	log.Printf("[Info] Press Ctrl+C to stop")

	if err := client.Start(ctx); err != nil {
		log.Fatalf("Failed to start WebSocket: %v", err)
	}

	// 等待中断信号
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	<-sigCh

	log.Println("[Stopping] Shutting down...")
	client.Stop()
	log.Println("[Stopped] Bye!")
}

// getEnv 从标志值或环境变量获取配置
func getEnv(flagValue, envKey string) string {
	if flagValue != "" {
		return flagValue
	}
	return os.Getenv(envKey)
}
