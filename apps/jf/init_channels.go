package main

import (
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/jackfish212/jackfish/channels"
	"github.com/jackfish212/jackfish/config"
)

// initChannels 初始化 Channel
// 创建 channel 客户端并启动监听
func initChannels(cfg *config.Config) ([]*channels.FeishuClient, error) {
	slog.Info("[Phase 3/3] 初始化 Channels...")

	slog.Debug("Loading Feishu config")
	feishuConfig := getFeishuConfig(cfg)

	var clients []*channels.FeishuClient
	if feishuConfig != nil && feishuConfig.AppID != "" {
		slog.Debug("Creating Feishu client", "app_id", feishuConfig.AppID)
		client, err := channels.NewFeishuClient(
			feishuConfig.AppID,
			feishuConfig.AppSecret,
			feishuConfig.VerificationToken,
			feishuConfig.EncryptKey,
		)
		if err != nil {
			slog.Error("Failed to create Feishu client", "app_id", feishuConfig.AppID, "error", err)
			return nil, fmt.Errorf("failed to create Feishu client for app_id %s: %w", feishuConfig.AppID, err)
		}
		clients = append(clients, client)
		slog.Info("Created Feishu client", "app_id", feishuConfig.AppID)
	} else {
		slog.Warn("No Feishu config found")
	}

	if len(clients) == 0 {
		slog.Error("No Feishu clients created")
		return nil, errors.New("no Feishu clients created. Please check your configuration.")
	}

	slog.Info("[Phase 3/3] Channels 初始化完成", "count", len(clients))
	return clients, nil
}

// getFeishuConfig 获取飞书配置（优先级：命令行 flag > 环境变量 > 配置文件）
func getFeishuConfig(cfg *config.Config) *config.FeishuAppConfig {
	// 命令行 flag 优先
	if *appID != "" {
		slog.Debug("Using Feishu config from command line flags")
		return &config.FeishuAppConfig{
			AppID:             *appID,
			AppSecret:         *appSecret,
			VerificationToken: *verificationToken,
			EncryptKey:        *encryptKey,
		}
	}

	// 环境变量
	if os.Getenv("FEISHU_APP_ID") != "" {
		slog.Debug("Using Feishu config from environment variables")
		return &config.FeishuAppConfig{
			AppID:             os.Getenv("FEISHU_APP_ID"),
			AppSecret:         os.Getenv("FEISHU_APP_SECRET"),
			VerificationToken: os.Getenv("FEISHU_VERIFY_TOKEN"),
			EncryptKey:        os.Getenv("FEISHU_ENCRYPT_KEY"),
		}
	}

	// 使用配置文件（先尝试新结构）
	if fc := cfg.GetFeishuConfig(); fc != nil {
		slog.Debug("Using Feishu config from config file")
		return fc
	}

	slog.Debug("No Feishu config available")
	return nil
}
