# VolcProxy - 火山引擎模型代理

火山引擎每天对每个模型提供 50 万 tokens 的免费额度。VolcProxy 是一个本地代理服务，提供 OpenAI 兼容接口，自动在多个免费模型之间轮换，额度用完自动切换，最大化利用免费额度。

## 支持的免费模型

| 模型 | 每日免费额度 |
|------|-------------|
| doubao-seed-2-0-code-preview-260215 | 50万 tokens |
| doubao-seed-2-0-pro-260215 | 50万 tokens |
| doubao-seed-2-0-mini-260215 | 50万 tokens |
| doubao-seed-2-0-lite-260215 | 50万 tokens |
| doubao-seed-1-8-251228 | 50万 tokens |
| deepseek-v3-2-251201 | 50万 tokens |
| glm-4-7-251222 | 50万 tokens |

总计：7 个模型 × 50万 = **350万 tokens/天**

## 架构

```
Claude Code / Codex / 任意客户端
        ↓
    New API / LiteLLM (可选，格式转换)
        ↓
    VolcProxy (模型轮换 + 额度管理)
        ↓
    火山引擎 API (https://ark.cn-beijing.volces.com/api/v3)
```

也可以不经过 New API，直接作为 OpenAI 兼容代理使用。

## 快速开始

### 1. 构建

```bash
# 本地构建
make build

# 交叉编译 Linux (服务器部署用)
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o bin/volcproxy-linux ./cmd/volcproxy
```

### 2. 配置

复制示例配置并编辑：

```bash
cp config.example.yaml config.yaml
```

编辑 `config.yaml`：

```yaml
server:
  proxy_port: 9088          # 代理服务端口
  web_port: 9089            # Web 管理界面端口
  base_url: "https://ark.cn-beijing.volces.com/api/v3"

models:
  priority:                  # 模型优先级（从高到低）
    - doubao-seed-2-0-code-preview-260215
    - doubao-seed-2-0-pro-260215
    - doubao-seed-2-0-mini-260215
    - doubao-seed-2-0-lite-260215
    - doubao-seed-1-8-251228
    - deepseek-v3-2-251201
    - glm-4-7-251222
  daily_quota: 500000        # 每个模型每日限额 (tokens)

api_keys:
  - "你的火山引擎API Key"     # 在火山引擎控制台获取

database:
  path: "./data/proxy.db"

reset:
  timezone: "Asia/Shanghai"

auth:                        # 管控面 API 凭证（可选）
  access_key: ""
  secret_key: ""
```

### 3. 启动

```bash
# 前台运行（可看日志）
./volcproxy start

# 后台运行
./volcproxy start --daemon
```

### 4. 验证

```bash
# 健康检查
curl http://localhost:9088/health

# 测试调用
curl http://localhost:9088/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"messages":[{"role":"user","content":"hello"}],"max_tokens":10}'
```

## CLI 命令

```bash
volcproxy start [--daemon]   # 启动服务（可选后台模式）
volcproxy stop               # 停止服务
volcproxy status             # 查看运行状态
volcproxy stats              # 查看今日使用统计
volcproxy init               # 生成默认配置文件
```

## 管理脚本

使用 `manage.sh` 管理服务：

```bash
./manage.sh start            # 启动（nohup 后台）
./manage.sh stop             # 停止
./manage.sh restart          # 重启
./manage.sh status           # 查看状态
./manage.sh log              # 查看实时日志
```

## Web 管理界面

启动后访问 `http://localhost:9089`，可以查看：

- 各模型实时用量和状态
- API Key 管理（添加/删除/启用/禁用）
- 最近 7 天使用趋势图

### Web API

```
GET  /api/stats/summary      # 今日统计摘要
GET  /api/stats/models       # 各模型使用详情
GET  /api/stats/history      # 历史趋势（?days=7）
GET  /api/keys               # API Key 列表
POST /api/keys               # 添加 Key {"key":"..."}
DELETE /api/keys?suffix=xxxx # 删除 Key
PUT  /api/keys?suffix=xxxx   # 启用/禁用 Key
GET  /api/models             # 模型列表
```

## 对接方式

### 直接使用（Codex / aider / Cursor 等 OpenAI 兼容工具）

```bash
export OPENAI_BASE_URL=http://localhost:9088/v1
export OPENAI_API_KEY=sk-any    # 随便填，代理不校验
```

### 通过 New API 对接（支持 Claude Code 等 Anthropic 格式工具）

在 New API 后台添加渠道：

| 字段 | 值 |
|------|-----|
| 类型 | OpenAI (type=1) |
| 名称 | 火山引擎免费池-volcproxy |
| Base URL | `http://<volcproxy地址>:9088` |
| 密钥 | `sk-any` |
| 模型 | `claude-sonnet-4-20250514,claude-haiku-4-5-20251001` |
| 模型映射 | `{"claude-sonnet-4-20250514":"doubao-seed-2-0-code-preview-260215","claude-haiku-4-5-20251001":"doubao-seed-2-0-code-preview-260215"}` |
| 优先级 | 100 |

模型映射中的目标模型名不影响实际选择，volcproxy 会忽略客户端传的模型名，自动按优先级选可用模型。

然后在 Claude Code 中配置：

```bash
export ANTHROPIC_BASE_URL=https://你的newapi地址
export ANTHROPIC_API_KEY=你的newapi令牌
```

### 通过 LiteLLM 对接

```yaml
# litellm_config.yaml
model_list:
  - model_name: claude-sonnet-4-20250514
    litellm_params:
      model: openai/auto
      api_base: http://localhost:9088/v1
      api_key: sk-any
```

```bash
litellm --config litellm_config.yaml --port 8080
```

## 核心机制

### 模型选择

- 按 `config.yaml` 中 `models.priority` 的顺序选择
- 优先使用排在前面的模型
- 当前模型额度用完自动切换到下一个

### 额度追踪

- 从每次 API 响应的 `usage` 字段实时累计 token 消耗
- 流式请求通过 `stream_options.include_usage=true` 获取用量
- 数据持久化到 SQLite，服务重启不丢失
- 每天 0 点（Asia/Shanghai）自动重置

### 失败处理

- 调用失败自动重试下一个模型（最多 3 次）
- 检测到额度不足错误（429/quota/exceeded 等）立即标记模型为已满并切换
- API Key 用完自动切换下一个 Key

## 服务器部署

### 部署步骤

```bash
# 1. 交叉编译
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o bin/volcproxy-linux ./cmd/volcproxy

# 2. 上传到服务器
ssh your-server "mkdir -p ~/volcproxy/data"
scp bin/volcproxy-linux your-server:~/volcproxy/volcproxy
scp config.yaml your-server:~/volcproxy/config.yaml
scp manage.sh your-server:~/volcproxy/manage.sh
ssh your-server "chmod +x ~/volcproxy/volcproxy ~/volcproxy/manage.sh"

# 3. 启动
ssh your-server "~/volcproxy/manage.sh start"

# 4. 设置开机自启 (crontab)
ssh your-server 'crontab -l 2>/dev/null; echo "@reboot cd ~/volcproxy && nohup ./volcproxy start > volcproxy.log 2>&1 &"' | ssh your-server 'crontab -'
```

### 更新部署

```bash
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o bin/volcproxy-linux ./cmd/volcproxy
scp bin/volcproxy-linux your-server:~/volcproxy/volcproxy
ssh your-server "~/volcproxy/manage.sh restart"
```

### Docker 环境注意

如果 New API 运行在 Docker 中，Base URL 需要使用宿主机 IP（如 `http://172.17.0.1:9088`），而不是 `localhost`。

## 项目结构

```
volcproxy/
├── cmd/volcproxy/main.go        # CLI 入口 + 命令
├── internal/
│   ├── config/config.go         # 配置管理
│   ├── proxy/handler.go         # HTTP 代理处理器
│   ├── model/
│   │   ├── selector.go          # 模型选择器（优先级 + 自动切换）
│   │   └── client.go            # 火山引擎 API 客户端
│   ├── quota/manager.go         # 额度追踪 + 每日重置
│   ├── apikey/pool.go           # API Key 池（轮换管理）
│   └── web/
│       ├── server.go            # Web 管理界面 API
│       └── index.go             # 嵌入式前端页面
├── pkg/db/sqlite.go             # SQLite 数据库封装
├── config.example.yaml          # 配置模板
├── manage.sh                    # 服务管理脚本
├── Makefile                     # 构建命令
└── readme.md                    # 本文档
```

## 获取火山引擎 API Key

1. 注册 [火山引擎](https://www.volcengine.com/) 账号
2. 进入 [方舟控制台](https://console.volcengine.com/ark)
3. [开通模型服务](https://console.volcengine.com/ark/region:ark+cn-beijing/openManagement)
4. [创建 API Key](https://console.volcengine.com/ark/region:ark+cn-beijing/apiKey)

## License

MIT
