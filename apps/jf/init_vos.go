package main

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/jackfish212/jackfish/config"
	"github.com/jackfish212/jackfish/vlinux"
	vos "github.com/jackfish212/jackfish/vos"
	"github.com/jackfish212/jackfish/vos/mounts"
)

// initVOS 初始化 VOS
// 创建虚拟操作系统，挂载系统目录（/docs, /tmp）
// 返回 VirtualOS 和 rootFS（根文件系统 MemFS），便于后续注册命令
func initVOS() (*vos.VirtualOS, *mounts.MemFS, error) {
	slog.Info("[Phase 1/3] 初始化 VOS...")
	slog.Debug("Creating VOS instance with logger")

	v := vos.New()

	// 使用 vlinux.Configure 初始化（带分级日志），返回 rootFS 用于后续自定义
	rootFS, err := vlinux.Configure(v)
	if err != nil {
		return nil, nil, fmt.Errorf("vlinux configure: %w", err)
	}

	// 更新 PATH，加入 /bin（用于 crontab 等系统命令）
	rootFS.AddFile("etc/profile", []byte("export PATH=/bin:/usr/bin:/sbin\n"), vos.PermRO)

	slog.Debug("Mounting /docs (memory filesystem)")
	docs := mounts.NewMemFS(vos.PermRW)
	docs.AddFile("readme.md", []byte(`# JF Shell 帮助

JF 提供以下 Shell 命令：

## 基础命令

- !list_models: 列出所有可用模型
- !list_agents: 列出所有 Agent
- !switch_model <model_name>: 切换当前 Agent 使用的模型
- !switch_agent <agent_name>: 切换当前 Channel 绑定的 Agent
- !create_agent <name> <model>: 创建新 Agent
- !bind_channel <chat_id> <agent_name>: 绑定 Channel 到 Agent（chat_id 如 oc_xxx）
- !list_channels: 列出 Channel 绑定（格式：feishu:chat_id -> agent）

## VOS 命令

- ls [path]: 列出目录
- read <path>: 读取文件
- stat <path>: 查看文件信息
- search <query>: 搜索文件
- mount: 查看挂载点
- uname [-a]: 显示系统信息
- cat /proc/version: 显示版本信息
- crontab [--list|--append|--remove]: 管理定时任务
`), vos.PermRO)
	v.Mount("/docs", docs)

	slog.Debug("Mounting /tmp (memory filesystem)")
	tmp := mounts.NewMemFS(vos.PermRW)
	v.Mount("/tmp", tmp)

	// 挂载 /etc 到本地文件系统
	etcDir := filepath.Join(config.GetDataDir(), "etc")
	slog.Debug("Ensuring /etc directory exists", "path", etcDir)
	if err := os.MkdirAll(etcDir, 0755); err != nil {
		slog.Error("Failed to create /etc directory", "path", etcDir, "error", err)
		return nil, nil, fmt.Errorf("failed to create /etc directory: %w", err)
	}
	slog.Debug("Mounting /etc (local filesystem)", "source", etcDir)
	etcFS := mounts.NewLocalFS(etcDir, vos.PermRW)
	v.Mount("/etc", etcFS)

	// 确保 profile 文件存在（因为 /etc 挂载覆盖了 rootFS 中的 profile）
	profilePath := filepath.Join(etcDir, "profile")
	if _, err := os.Stat(profilePath); os.IsNotExist(err) {
		if err := os.WriteFile(profilePath, []byte("export PATH=/bin:/usr/bin:/sbin\n"), 0644); err != nil {
			slog.Warn("Failed to create profile file", "error", err)
		} else {
			slog.Debug("Created /etc/profile in local filesystem")
		}
	}

	// 挂载 /var 到本地文件系统
	varDir := filepath.Join(config.GetDataDir(), "var")
	slog.Debug("Ensuring /var directory exists", "path", varDir)
	if err := os.MkdirAll(varDir, 0755); err != nil {
		slog.Error("Failed to create /var directory", "path", varDir, "error", err)
		return nil, nil, fmt.Errorf("failed to create /var directory: %w", err)
	}
	slog.Debug("Mounting /var (local filesystem)", "source", varDir)
	varFS := mounts.NewLocalFS(varDir, vos.PermRW)
	v.Mount("/var", varFS)

	slog.Info("[Phase 1/3] VOS 初始化完成")
	return v, rootFS, nil
}
