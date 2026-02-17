package main

import (
	"fmt"
	"log/slog"

	vos "github.com/jackfish212/jackfish/vos"
	"github.com/jackfish212/jackfish/vos/mounts"
	"github.com/jackfish212/jackfish/vlinux"
)

// initVOS 初始化 VOS
// 创建虚拟操作系统，挂载系统目录（/docs, /tmp）
func initVOS() (*vos.VirtualOS, error) {
	slog.Info("[Phase 1/3] 初始化 VOS...")
	slog.Debug("Creating VOS instance with logger")

	v := vos.New()
	if err := vlinux.Configure(v); err != nil {
		return nil, fmt.Errorf("init vlinux: %w", err)
	}

	slog.Debug("Mounting /docs (memory filesystem)")
	// 挂载文档目录（内存文件系统）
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
`), vos.PermRO)
	v.Mount("/docs", docs)

	slog.Debug("Mounting /tmp (memory filesystem)")
	// 挂载临时目录（可写）
	tmp := mounts.NewMemFS(vos.PermRW)
	v.Mount("/tmp", tmp)

	slog.Info("[Phase 1/3] VOS 初始化完成")
	return v, nil
}
