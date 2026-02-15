# VOS 文件系统布局规划

本文档描述每个 mount provider 挂载后，在整个虚拟文件系统中暴露的路径、文件、可执行文件及其命令行参数。

## 总体布局

```
/
├── bin/                    # 可执行文件（FuncFS，各 mount 注册的命令），其他地方注册的 bin 会在这里有“软连接”，在 list 的时候会返回对应的 reallink
├── dev/                    # 设备/外部服务（IM 网关等）
├── etc/                    # 配置文件 + crontab（与 Linux FHS 一致）
├── home/<agent-id>/        # Agent 独立工作空间
├── mnt/                    # 数据挂载（本地文件、SQLite、远程等）
├── proc/                   # 运行时状态
├── tmp/                    # 临时文件（MemFS）
└── var/                    # 可变数据
    ├── log/                #   日志（审计、cron 等）
    └── spool/cron/         #   agent 个人 crontab
```

---

## 1. mounts/audit

> 依赖: `vos` + `audit`
> 将审计日志系统以文件系统形式暴露。数据库自己定义，和 mounts/sqlite 区分。使用自己的 audit.db

### 挂载点: `/var/log/audit`

```
/var/log/audit/
├── namespaces                          # [r--] 文件: 所有命名空间列表
├── <namespace>/                        # 目录: 按命名空间组织
│   ├── config                          # [rw-] 文件: 留存策略配置（JSON）
│   ├── today                           # [r--] 文件: 今天的记录
│   ├── <YYYY-MM-DD>                    # [r--] 文件: 指定日期的记录
│   └── search                          # [r-x] 可执行: 全文搜索
└── log                                 # [r-x] 可执行: 写入审计记录
```

### 可执行文件

`/var/log/audit` 仅提供读操作，写操作（写日志、创建命名空间、自动删除）由应用层代码控制，不提供接口给 Agent。

#### `/var/log/audit/<namespace>/search` — 全文搜索

```bash
/var/log/audit/auth/search --query "login failed" --limit 20 --order rank
```

| 参数 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `--query` | string | 是 | 搜索关键词 |
| `--limit` | integer | 否 | 最大结果数（默认 20） |
| `--order` | string | 否 | `rank`（相关性）或 `date`（时间，默认） |

输出：
```
2025-01-15 14:30:22  [event:abc123]  action=login status=failed user=bob
2025-01-15 14:28:10  [event:def456]  action=login status=failed user=alice
```

### 可读文件

| 路径 | read 返回内容 |
|------|--------------|
| `namespaces` | 每行一个命名空间名 |
| `<ns>/config` | `{"retention_days": 90}` |
| `<ns>/today` | 今日所有记录，每行一条 |
| `<ns>/<YYYY-MM-DD>` | 该日期所有记录，每行一条 |

---

## 2. mounts/llm？是否要实现存疑，或许是一个虚拟的只读目录？或者让大模型添加时可以向这个文件添加配置？

> 依赖: `vos` + `llm`
> 将 LLM 客户端以文件系统和可执行文件的形式暴露。

### 挂载点: `/usr/lib/llm`（服务目录） + 注册 `/bin/chat`（快捷命令）

```
/usr/lib/llm/
├── providers/                          # 目录: 可用的 LLM 提供商
│   ├── openai                          # [rw-] 文件: 提供商配置
│   └── anthropic                       # [rw-] 文件: 提供商配置
├── models                              # [r--] 文件: 所有可用模型列表
├── chat                                # [r-x] 可执行: 单轮对话
└── stream                              # [r-x] 可执行: 流式对话

/bin/chat → 等效于 /usr/lib/llm/chat（由 app 层在 FuncFS 上注册转发）
```

### 可执行文件

#### `/usr/lib/llm/chat` — 单轮 LLM 对话

```bash
/usr/lib/llm/chat --provider openai --model gpt-4 --system "You are helpful." "请翻译这段话"
```

| 参数 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `--provider` | string | 否 | 提供商名（默认取 `/etc/llm/default`） |
| `--model` | string | 否 | 模型名（默认取 provider 配置的 default_model） |
| `--system` | string | 否 | system prompt |
| `--temperature` | number | 否 | 温度（0-2） |
| `--max-tokens` | integer | 否 | 最大输出 token 数 |
| （尾部参数） | string | 是 | 用户消息内容 |

也支持管道输入（将 stdin 作为用户消息）：
```bash
read /mnt/notes/meeting.md | /usr/lib/llm/chat --system "请总结以下内容"
```

输出：LLM 的回复文本。

#### `/usr/lib/llm/stream` — 流式对话

参数同 `chat`，输出以流式逐块返回。

### 可读/可写文件

| 路径 | read 返回 | write 行为 |
|------|----------|-----------|
| `providers/openai` | `{"api_key":"sk-***","base_url":"...","default_model":"gpt-4"}` | 更新配置 |
| `providers/anthropic` | `{"api_key":"sk-***","default_model":"claude-3.5-sonnet"}` | 更新配置 |
| `models` | 所有提供商的可用模型列表（每行一个 `provider/model`） | — |

---

## 3. mounts/feishu

> 依赖: `vos` + `gateway/feishu`
> 将飞书 IM 频道以设备文件的形式暴露。

### 挂载点: `/dev/feishu`

```
/dev/feishu/
├── status                              # [r--] 文件: 连接状态
├── channels/                           # 目录: 群组频道
│   ├── <channel-name>/                 # 目录: 单个频道
│   │   ├── info                        # [r--] 文件: 频道信息（名称、ID、成员数）
│   │   ├── members                     # [r--] 文件: 成员列表
│   │   └── messages                    # [rw-] 文件: 消息流
│   └── ...
├── users/                              # 目录: 私聊
│   └── <user-name>/
│   │   ├── open_id                     # [r--] 文件: 用户的 open_id
│       └── messages                    # [rw-] 文件: 消息流
├── reply                               # [r-x] 可执行: 回复消息
└── im.message                          # [r-x] 可执行: feishu 开放平台 im:message 对应的 api
└── im.chat                              # [r-x] 可执行: feishu 开放平台 im:chat 对应的 api
```

---

## 4. mounts/cron

> 依赖: `vos` + `cron`
> 将定时任务引擎以文件系统形式暴露，遵循 Linux cron 的文件模型。同样按照约定向对应目录写文件，可以依赖 memfs、localfs、sqlitefs，不管是哪种，都是往指定目录写

### 核心思想

Linux cron 的管理方式本身就是"一切皆文件"的典范：
- 写一个文件到 `/etc/cron.d/` → 注册一个定时任务
- 删除该文件 → 取消任务
- 用 `crontab` 命令管理当前用户的 crontab

VOS 完全复用这个模型，不发明新的 `create`/`delete` 命令。

### 挂载点

cron mount 不是挂载到单一路径，而是**挂载到多个 Linux 标准位置**：

```
/etc/
├── crontab                             # [rw-] 文件: 系统 crontab（全局）
├── cron.d/                             # 目录: drop-in crontab 文件（每个文件一组任务）
│   ├── daily-report                    # [rw-] crontab 文件
│   ├── cleanup                         # [rw-] crontab 文件
│   └── ...
├── cron.hourly/                        # 目录: 每小时执行的脚本
├── cron.daily/                         # 目录: 每天执行的脚本
├── cron.weekly/                        # 目录: 每周执行的脚本
└── cron.monthly/                       # 目录: 每月执行的脚本

/var/spool/cron/
└── <agent-id>                          # [rw-] 文件: 每个 agent 的个人 crontab

/var/log/cron                           # [r--] 文件: cron 执行日志

/bin/crontab                            # [r-x] 可执行: crontab 管理命令
```

### crontab 文件格式

遵循标准 crontab 格式（`分 时 日 月 周 命令`）：

```crontab
# 每天早上 9 点生成日报并发送到飞书
0 9 * * * /bin/chat --system '生成日报' | /dev/feishu/send --to 工作群

# 每小时检查服务健康状态
0 * * * * /bin/curl --url "https://api.example.com/health" | /var/log/audit/log --ns health

# 每周一凌晨清理临时文件
0 0 * * 1 /bin/cleanup --dir /tmp --older-than 7d

# 注释行和空行会被忽略
```

特殊语法（兼容 Linux）：

```crontab
@reboot    /bin/chat --system "系统已启动" | /dev/feishu/send --to 运维群
@hourly    /bin/health-check
@daily     /bin/rotate-logs
@weekly    /bin/weekly-report
@monthly   /bin/monthly-summary
```

### 操作方式

**创建/更新任务** — 直接写文件，无需专门的 create 命令：

```bash
# 方式 1: 写入 /etc/cron.d/ 下的独立文件
write /etc/cron.d/daily-report "0 9 * * * /bin/chat --system '生成日报' | /dev/feishu/send --to 工作群"

# 方式 2: 写入当前 agent 的 crontab
write /var/spool/cron/agent-001 "0 9 * * * /bin/chat '生成日报'"

# 方式 3: 用 crontab 命令（见下方）
echo "0 9 * * * /bin/chat '生成日报'" | /bin/crontab
```

**删除任务** — 删除文件或清空内容：

```bash
# 方式 1: 删文件（需要 shell 支持 rm，或 write 空内容）
write /etc/cron.d/daily-report ""

# 方式 2: 用 crontab 命令
/bin/crontab --remove
```

**查看任务** — 读文件：

```bash
# 查看系统 crontab
read /etc/crontab

# 查看某个 drop-in 任务
read /etc/cron.d/daily-report

# 列出所有 drop-in 任务
ls /etc/cron.d

# 查看当前 agent 的 crontab
/bin/crontab --list
```

**查看执行日志**：

```bash
read /var/log/cron
```

### 周期目录

`/etc/cron.hourly/`、`/etc/cron.daily/`、`/etc/cron.weekly/`、`/etc/cron.monthly/` 下放置的不是 crontab 文件，而是**可执行脚本路径**（与 Linux `run-parts` 一致）。cron 引擎在对应时间点执行该目录下所有文件：

```bash
# 注册一个每天执行的任务（写入 Shell 命令作为脚本内容）
write /etc/cron.daily/rotate-logs "/var/log/audit/auth/search --query '*' --limit 0"

# 注册一个每小时执行的任务
write /etc/cron.hourly/health-check "/bin/curl --url https://api.example.com/health"
```

读取这些文件返回其脚本内容，`ls` 返回该周期下所有已注册的任务名。

### 可执行文件

#### `/bin/crontab` — crontab 管理命令

遵循 Linux `crontab(1)` 的参数风格：

```bash
# 列出当前 agent 的 crontab（等效于 crontab -l）
/bin/crontab --list

# 从 stdin 安装 crontab（等效于 crontab -）
echo "0 9 * * * /bin/chat '你好'" | /bin/crontab

# 追加一条到当前 crontab
/bin/crontab --append "30 18 * * * /bin/chat '下班提醒'"

# 删除当前 agent 的 crontab（等效于 crontab -r）
/bin/crontab --remove

# 查看指定 agent 的 crontab（等效于 crontab -l -u <user>）
/bin/crontab --list --user agent-002

# 手动立即执行某行任务（Linux 无此功能，VOS 扩展）
/bin/crontab --run 1
```

| 参数 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `--list` | boolean | — | 列出 crontab 内容 |
| `--remove` | boolean | — | 删除整个 crontab |
| `--append` | string | — | 追加一行 crontab 条目 |
| `--user` | string | — | 指定 agent（默认当前 agent） |
| `--run` | integer | — | 立即执行第 N 行任务（VOS 扩展） |
| （stdin） | — | — | 替换整个 crontab 内容 |

### 可读/可写文件总结

| 路径 | read 返回 | write 行为 |
|------|----------|-----------|
| `/etc/crontab` | 系统级 crontab 内容 | 替换系统 crontab |
| `/etc/cron.d/<name>` | 该文件的 crontab 内容 | 创建或替换该 crontab 文件 |
| `/etc/cron.daily/<name>` | 脚本内容 | 注册每日执行的脚本 |
| `/etc/cron.hourly/<name>` | 脚本内容 | 注册每小时执行的脚本 |
| `/etc/cron.weekly/<name>` | 脚本内容 | 注册每周执行的脚本 |
| `/etc/cron.monthly/<name>` | 脚本内容 | 注册每月执行的脚本 |
| `/var/spool/cron/<agent>` | 该 agent 的个人 crontab | 替换该 agent 的 crontab |
| `/var/log/cron` | 最近执行日志，每行：`[time] job-source status duration` | — |

### 与 Linux cron 的对应关系

| Linux | VOS | 说明 |
|-------|-----|------|
| `/etc/crontab` | `/etc/crontab` | 系统 crontab |
| `/etc/cron.d/` | `/etc/cron.d/` | drop-in crontab 文件 |
| `/etc/cron.{hourly,daily,...}/` | `/etc/cron.{hourly,daily,...}/` | 周期脚本目录 |
| `/var/spool/cron/crontabs/<user>` | `/var/spool/cron/<agent-id>` | 用户/agent 个人 crontab |
| `/var/log/cron` | `/var/log/cron` | 执行日志 |
| `crontab -l` | `/bin/crontab --list` | 列出 |
| `crontab -r` | `/bin/crontab --remove` | 删除 |
| `echo "..." \| crontab -` | `echo "..." \| /bin/crontab` | 从 stdin 安装 |
| （无） | `/bin/crontab --run 1` | VOS 扩展：手动执行 |

---

## 5. mounts/sqlite

> 依赖: `vos` + `sqlite`
> 同样按照约定向对应目录写文件，可以依赖 memfs、localfs、sqlitefs，不管是哪种，都是往指定目录写。可以挂载多个点，比如 /mnt/api ，这样 mounts/http 在执行完后，会按约定向这里尝试写数据

### 挂载点: `/mnt/<db-name>`（按需挂载）

```
/mnt/notes/                             # 示例: 挂载一个笔记数据库
├── <key>                               # [rw-] 文件: 以 key 存取的值
├── meeting-2025-01-15                  # [rw-] 文件
├── todo-list                           # [rw-] 文件
└── ...
```

### 操作

| 操作 | 命令 | 说明 |
|------|------|------|
| 列出所有 key | `ls /mnt/notes` | 返回所有已存储的 key |
| 读取 | `read /mnt/notes/todo-list` | 返回该 key 对应的 value |
| 写入 | `write /mnt/notes/todo-list "买牛奶"` | 创建或更新 key |
| 搜索 | `search "会议" --scope /mnt/notes` | 全文搜索（依赖 FTS5） |

无独立可执行文件——所有操作通过 Shell 内建命令 `read`/`write`/`ls`/`search` 完成。

---

## 6. mounts/mcp

> 依赖: `vos` + `mcp-sdk`
> 将 MCP Server 的工具和资源以文件系统形式暴露。

### 挂载点: `/mnt/<server-name>`（按需挂载，每个 MCP server 一个）

```
/mnt/github/                            # 示例: 挂载 GitHub MCP server
├── tools/                              # MCPToolProvider
│   ├── create-issue                    # [r-x] 可执行: MCP tool
│   ├── list-repos                      # [r-x] 可执行: MCP tool
│   ├── search-code                     # [r-x] 可执行: MCP tool
│   └── ...
└── data/                               # MCPResourceProvider
    ├── readme.md                       # [r--] 文件: MCP resource
    └── ...
```

### 可执行文件

每个 MCP tool 自动成为可执行文件，参数从 JSON Schema 自动转换为 `--flag` 格式：

```bash
# 查看帮助
/mnt/github/tools/create-issue --help

# 执行
/mnt/github/tools/create-issue --repo "user/proj" --title "Bug report" --body "描述..."
```

参数由 MCP tool 的 `inputSchema` 决定，自动转换规则：
- `snake_case` → `--kebab-case`
- `type: boolean` → 无需值的开关
- `type: array` → 逗号分隔
- `required` 字段 → 缺少时报错并显示帮助

`read` 一个 tool 返回帮助文本（等同于 `--help`）。

---

## 7. mounts/docker

> 依赖: `vos` + `docker-sdk`
> 提供 Docker 容器管理能力，对齐 Linux `docker` CLI。

### 核心思想

Linux 下 Docker 的交互方式是一个 `docker` 命令 + 子命令（`run`、`exec`、`ps`、`stop` …）。
VOS 复用这个模型：一个 `/bin/docker` 可执行文件处理所有子命令，容器运行时状态通过 `/var/run/docker/` 以只读文件暴露。

### 挂载点

```
/bin/docker                             # [r-x] 可执行: Docker CLI（子命令式）

/var/run/docker/                        # 运行时状态（只读）
├── daemon                              # [r--] 文件: daemon 连接状态
├── containers/                         # 目录: 所有容器
│   └── <name-or-id>/
│       ├── inspect                     # [r--] 文件: 容器详情（JSON）
│       └── logs                        # [r--] 文件: 容器日志
└── images                              # [r--] 文件: 本地镜像列表
```

### `/bin/docker` — Docker CLI

统一入口，通过第一个参数分发子命令，参数风格对齐真实 `docker` CLI。

#### `docker run` — 创建并启动容器

```bash
# 对齐: docker run [OPTIONS] IMAGE [COMMAND] [ARG...]
/bin/docker run python:3.12 python -c "print('hello')"
/bin/docker run --rm python:3.12 pip install pandas "&&" python script.py
/bin/docker run -d --name my-app -p 3000:3000 node:20
/bin/docker run -d --name pg -e POSTGRES_PASSWORD=secret -p 5432:5432 postgres:16
```

| 参数 | 短写 | 说明 |
|------|------|------|
| `--name` | | 容器名称 |
| `--rm` | | 退出后自动删除 |
| `--detach` | `-d` | 后台运行 |
| `--publish` | `-p` | 端口映射 `host:container` |
| `--env` | `-e` | 环境变量 `KEY=VALUE`（可多次） |
| `--volume` | `-v` | 挂载卷 `host:container[:ro]` |
| `--workdir` | `-w` | 容器内工作目录 |
| `--network` | | 网络模式 |
| `--timeout` | | 超时秒数（VOS 扩展，默认 60，仅非 -d 模式） |
| （尾部参数） | | `IMAGE [COMMAND] [ARG...]` |

也支持管道（stdin 传递给容器的 stdin）：
```bash
read /mnt/notes/script.py | /bin/docker run --rm -i python:3.12 python
```

输出：
- 前台模式：命令的 stdout + stderr
- 后台模式（`-d`）：容器 ID

#### `docker exec` — 在运行中的容器内执行命令

```bash
# 对齐: docker exec [OPTIONS] CONTAINER COMMAND [ARG...]
/bin/docker exec my-app ls -la /app
/bin/docker exec -w /app my-app npm test
```

| 参数 | 短写 | 说明 |
|------|------|------|
| `--workdir` | `-w` | 工作目录 |
| `--env` | `-e` | 额外环境变量 |
| （尾部参数） | | `CONTAINER COMMAND [ARG...]` |

也支持管道：
```bash
read /mnt/notes/query.sql | /bin/docker exec -i pg psql -U postgres
```

#### `docker ps` — 列出容器

```bash
# 对齐: docker ps [OPTIONS]
/bin/docker ps            # 运行中的容器
/bin/docker ps -a         # 所有容器（含已停止）
/bin/docker ps -q         # 仅输出容器 ID
```

| 参数 | 短写 | 说明 |
|------|------|------|
| `--all` | `-a` | 包括已停止的容器 |
| `--quiet` | `-q` | 仅输出 ID |
| `--filter` | `-f` | 过滤条件 `key=value` |

输出（对齐 `docker ps` 格式）：
```
CONTAINER ID   IMAGE         COMMAND       STATUS         PORTS                    NAMES
a1b2c3d4e5f6   node:20       "node app"    Up 2 hours     0.0.0.0:3000->3000/tcp   my-app
f6e5d4c3b2a1   postgres:16   "postgres"    Up 3 hours     0.0.0.0:5432->5432/tcp   pg
```

#### `docker stop` — 停止容器

```bash
# 对齐: docker stop [OPTIONS] CONTAINER [CONTAINER...]
/bin/docker stop my-app
/bin/docker stop -t 5 my-app    # 5 秒后强制 kill
```

| 参数 | 短写 | 说明 |
|------|------|------|
| `--time` | `-t` | 等待秒数后强制 kill（默认 10） |
| （尾部参数） | | 容器名或 ID（可多个） |

#### `docker rm` — 删除容器

```bash
# 对齐: docker rm [OPTIONS] CONTAINER [CONTAINER...]
/bin/docker rm my-app
/bin/docker rm -f my-app        # 强制删除运行中的容器
```

| 参数 | 短写 | 说明 |
|------|------|------|
| `--force` | `-f` | 强制删除（先 stop 再 rm） |

#### `docker logs` — 查看容器日志

```bash
# 对齐: docker logs [OPTIONS] CONTAINER
/bin/docker logs my-app
/bin/docker logs --tail 50 my-app
/bin/docker logs -f my-app      # 持续跟踪
```

| 参数 | 短写 | 说明 |
|------|------|------|
| `--tail` | `-n` | 仅显示最后 N 行 |
| `--follow` | `-f` | 持续输出新日志 |
| `--since` | | 起始时间（如 `10m`、`2025-01-15T10:00:00`） |

#### `docker images` — 列出本地镜像

```bash
# 对齐: docker images [OPTIONS] [REPOSITORY[:TAG]]
/bin/docker images
/bin/docker images python
```

输出（对齐 `docker images` 格式）：
```
REPOSITORY   TAG     IMAGE ID       SIZE
python       3.12    abc123def456   920MB
node         20      789ghi012jkl   1.1GB
postgres     16      345mno678pqr   430MB
```

#### `docker pull` — 拉取镜像

```bash
# 对齐: docker pull [OPTIONS] NAME[:TAG]
/bin/docker pull python:3.12
```

#### `docker inspect` — 查看详细信息

```bash
# 对齐: docker inspect [OPTIONS] NAME|ID
/bin/docker inspect my-app
```

输出：容器/镜像的完整 JSON 元数据。

### 可读文件（`/var/run/docker/`）

运行时状态以只读文件暴露，方便 `read` 和 `search` 访问：

| 路径 | read 返回 |
|------|----------|
| `daemon` | `connected\nsocket: /var/run/docker.sock\nversion: 24.0.7\n` |
| `images` | 等同于 `/bin/docker images` 的输出 |
| `containers/<name>/inspect` | 等同于 `/bin/docker inspect <name>` 的 JSON 输出 |
| `containers/<name>/logs` | 等同于 `/bin/docker logs <name>` 的输出 |

### 与 Linux Docker CLI 的对应关系

| Linux Docker | VOS | 说明 |
|--------------|-----|------|
| `docker run IMAGE CMD` | `/bin/docker run IMAGE CMD` | 完全对齐 |
| `docker exec CONTAINER CMD` | `/bin/docker exec CONTAINER CMD` | 完全对齐 |
| `docker ps` | `/bin/docker ps` | 完全对齐 |
| `docker stop CONTAINER` | `/bin/docker stop CONTAINER` | 完全对齐 |
| `docker rm CONTAINER` | `/bin/docker rm CONTAINER` | 完全对齐 |
| `docker logs CONTAINER` | `/bin/docker logs CONTAINER` | 完全对齐 |
| `docker images` | `/bin/docker images` | 完全对齐 |
| `docker pull IMAGE` | `/bin/docker pull IMAGE` | 完全对齐 |
| `docker inspect NAME` | `/bin/docker inspect NAME` | 完全对齐 |
| `/var/run/docker.sock` | `/var/run/docker/daemon` | VOS 用文件替代 socket |
| （无直接文件） | `/var/run/docker/containers/<name>/` | VOS 扩展：状态可直接 read |

---

## 8. mounts/http

> 依赖: `vos` + `net/http`
> 将 HTTP API 端点映射为文件系统资源。
> 内联了 sqlite 数据库

### 挂载点: `/mnt/api/<service-name>`（按需挂载） + 注册 `/bin/curl`

```
/mnt/api/weather/                       # 示例: 挂载天气 API，只读，保存 restful 接口文档示例，当请求过一次后，相应的接口、返回码等会自动存储到这里
├── current                             # [r--] 文件: GET 请求获取当前天气
├── forecast                            # [r--] 文件: GET 请求获取预报
└── ...

/bin/curl                               # [r-x] 通用 HTTP 可执行文件
```

### 可执行文件

#### `/bin/curl` — 通用 HTTP 请求

```bash
/bin/curl --url "https://api.example.com/data" --method GET --header "Authorization: Bearer xxx"
```

| 参数 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `--url` | string | 是 | 请求 URL |
| `--method` | string | 否 | HTTP 方法（默认 `GET`） |
| `--header` | string | 否 | 请求头 `Key: Value`（可多次） |
| `--content-type` | string | 否 | Content-Type（默认 `application/json`） |
| `--timeout` | integer | 否 | 超时秒数（默认 30） |
| （stdin） | — | 否 | 请求体（用于 POST/PUT） |

```bash
echo '{"city": "Shanghai"}' | /bin/curl --url "https://api.weather.com/v1" --method POST
```

输出：HTTP 响应体。

### 文件挂载模式

通过配置将 HTTP 端点映射为文件：

```json
{
  "base_url": "https://api.weather.com/v1",
  "endpoints": {
    "current": { "method": "GET", "path": "/current?city=Shanghai" },
    "forecast": { "method": "GET", "path": "/forecast?city=Shanghai&days=7" }
  }
}
```

| VOS 操作 | HTTP 行为 |
|---------|----------|
| `read /mnt/api/weather/current` | `GET /current?city=Shanghai` |
| `write /mnt/api/weather/current` | `POST /current`，stdin 作为 body |

---

## 9. mounts/packfish

> 依赖: `vos` + `net/http`
> 将远程 JackFish 实例的 VOS 透明代理到本地文件系统。
> 挂载后，只暴露一部分二进制文件

### 挂载点: `/mnt/remote/<device-name>`

```
/mnt/remote/office-mac/                 # 示例: 挂载办公室 Mac 上的 JackFish
├── bin/                                # 远程 /bin 的镜像
│   ├── chat                            # [r-x] 透传到远程执行
│   └── ...
├── mnt/                                # 远程 /mnt 的镜像
│   └── notes/
│       └── ...
├── var/log/audit/                      # 远程审计日志
│   └── ...
└── .status                             # [r--] 文件: 连接状态和延迟
```

### 透传原则

所有 VOS 操作（`Stat`/`List`/`Open`/`Write`/`Exec`/`Search`）通过 HTTP API 透传到远程 JackFish 实例：

| 本地操作 | 远程 HTTP 调用 |
|---------|---------------|
| `ls /mnt/remote/office-mac/bin` | `GET http://office-mac:8080/api/vos/list?path=/bin` |
| `read /mnt/remote/office-mac/mnt/notes/x` | `GET http://office-mac:8080/api/vos/open?path=/mnt/notes/x` |
| `/mnt/remote/office-mac/bin/chat "你好"` | `POST http://office-mac:8080/api/vos/exec` body: `{path:"/bin/chat", args:["你好"]}` |
| `search "会议" --scope /mnt/remote/office-mac` | `GET http://office-mac:8080/api/vos/search?query=会议` |

### 连接配置

通过写入 `/etc/remote/<device-name>` 配置远程实例：

```json
{
  "name": "office-mac",
  "url": "http://192.168.1.100:8080",
  "token": "bearer-token-xxx",
  "timeout_seconds": 10
}
```

---

## 完整文件系统一览

以一个完全挂载的 JackFish 实例为例：

```
/
├── bin/                                # FuncFS (from vos/mounts)
│   ├── chat                            # → /usr/lib/llm/chat 的快捷方式
│   ├── crontab                         # mounts/cron: crontab 管理命令
│   ├── curl                            # → /mnt/api 的通用 HTTP 工具
│   └── docker                          # mounts/docker: Docker CLI（子命令式）
│
├── dev/                                # 设备/外部服务
│   └── feishu/                         # mounts/feishu
│       ├── status
│       ├── channels/<name>/info|members|messages
│       ├── users/<name>/messages
│       ├── send
│       ├── reply
│       └── listen
│
├── etc/                                # 配置
│   ├── llm/default                     # 默认 LLM provider 配置
│   ├── docker/default-image            # 默认 Docker 镜像
│   ├── remote/<device-name>            # 远程实例连接配置
│   ├── crontab                         # mounts/cron: 系统 crontab
│   ├── cron.d/<name>                   # mounts/cron: drop-in crontab 文件
│   ├── cron.hourly/<name>              # mounts/cron: 每小时脚本
│   ├── cron.daily/<name>               # mounts/cron: 每日脚本
│   ├── cron.weekly/<name>              # mounts/cron: 每周脚本
│   └── cron.monthly/<name>             # mounts/cron: 每月脚本
│
├── home/<agent-id>/                    # Agent 工作空间 (LocalFS 或 SQLiteFS)
│   ├── memory/                         # Agent 记忆
│   ├── skills/                         # Agent 技能
│   └── workspace/                      # Agent 工作文件
│
├── mnt/                                # 数据挂载
│   ├── local/                          # mounts/localfs (内置)
│   ├── notes/                          # mounts/sqlite
│   ├── github/                         # mounts/mcp (GitHub MCP server)
│   │   ├── tools/create-issue|list-repos|...
│   │   └── data/readme.md|...
│   ├── api/                            # mounts/http
│   │   └── weather/current|forecast
│   └── remote/                         # mounts/packfish
│       └── office-mac/bin|mnt|var/...
│
├── proc/                               # 运行时状态 (FuncFS 或 MemFS)
│   ├── uptime                          # 运行时间
│   ├── mounts                          # 当前挂载表
│   └── agents                          # 活跃 agent 列表
│
├── tmp/                                # 临时文件 (MemFS, 内置)
│
└── var/
    ├── log/
    │   ├── audit/                      # mounts/audit
    │   │   ├── namespaces
    │   │   ├── <namespace>/<YYYY-MM-DD>|today|config|search
    │   │   └── log
    │   └── cron                        # mounts/cron: 执行日志
    ├── run/
    │   └── docker/                     # mounts/docker: 运行时状态
    │       ├── daemon                  # daemon 连接状态
    │       ├── images                  # 本地镜像列表
    │       └── containers/<name>/inspect|logs
    └── spool/
        └── cron/<agent-id>             # mounts/cron: agent 个人 crontab
```

## 权限总结

| 类型 | 权限 | 说明 |
|------|------|------|
| 可执行文件 | `r-x` | read 返回帮助文本，exec 执行功能 |
| 只读数据文件 | `r--` | 状态、日志、列表等 |
| 可读写数据文件 | `rw-` | 配置、消息、笔记等 |
| 目录 | `r-x` | 可列出、可进入 |

## 命令行参数约定

所有可执行文件遵循统一约定（与现有 MCP tool 参数转换规则一致）：

1. **参数格式**: `--kebab-case <value>`
2. **布尔开关**: `--verbose`（无需值）
3. **必填参数**: 缺少时报错并显示帮助
4. **帮助文本**: `<command> --help` 或 `read <command>` 显示用法
5. **stdin 支持**: 所有接受内容输入的命令都支持管道 `|`
6. **尾部参数**: 最后一个非 flag 参数通常作为主要输入（如消息内容、命令文本）
