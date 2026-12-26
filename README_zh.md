# Flashduty CLI

[English](README.md) | 中文

[![License](https://img.shields.io/github/license/flashcatcloud/flashduty-cli?style=flat-square&color=24bfa5&label=License)](LICENSE)
[![Release](https://img.shields.io/github/v/release/flashcatcloud/flashduty-cli?style=flat-square&color=24bfa5)](https://github.com/flashcatcloud/flashduty-cli/releases)
[![CI](https://img.shields.io/github/actions/workflow/status/flashcatcloud/flashduty-cli/ci.yml?style=flat-square&branch=main&label=CI)](https://github.com/flashcatcloud/flashduty-cli/actions)
[![Go Report Card](https://goreportcard.com/badge/github.com/flashcatcloud/flashduty-cli?style=flat-square)](https://goreportcard.com/report/github.com/flashcatcloud/flashduty-cli)

**Flashduty CLI**（`flashduty`）是 [Flashduty](https://www.flashduty.com) 故障管理与值班平台的官方开源命令行工具。在终端、Shell 脚本或 AI 编程助手里，都可以用它处理故障和告警、查询值班、发布状态页更新、管理监控和 RUM，以及调用 AI SRE。

[官网](https://www.flashduty.com) · [CLI 文档](https://docs.flashduty.com/zh/developer/cli) · [API 参考](https://docs.flashduty.com/zh/openapi/introduction) · [控制台](https://console.flashcat.cloud) · [博客：写给人和 Agent 的 CLI](https://www.flashduty.com/zh/now/blog/flashduty-cli) · [版本发布](https://github.com/flashcatcloud/flashduty-cli/releases)

## 特点

- **覆盖全部公开 API。** 每个公开的 Flashduty API 都有对应命令，由 OpenAPI 规范经 [go-flashduty](https://github.com/flashcatcloud/go-flashduty) SDK 生成。故障、告警、值班、状态页等常用流程另有手写命令，flag 更短，表格更易读。
- **命令名可预测。** API 路径直接对应命令：`POST /incident/merge` 是 `flashduty incident merge`，`POST /status-page/change/create` 是 `flashduty status-page change-create`。
- **适合脚本和 Agent。** 输出支持 `table`、`json`、`toon`（紧凑格式，更省 token）。结构化输出包含 API 返回的全部行和字段。`--fields` 只返回需要的字段。
- **单个二进制。** 支持 macOS、Linux、Windows 的 amd64 和 arm64。`flashduty update` 原地升级。

## 接入

| 项目 | 说明 |
|---|---|
| 安装脚本 | macOS、Linux：`https://static.flashduty.com/flashduty-cli/install.sh`。Windows（PowerShell）：`https://static.flashduty.com/flashduty-cli/install.ps1` |
| 安装位置 | `PATH` 上已有 `flashduty` 所在目录，没有则 `/usr/local/bin`；该目录需要 sudo 密码而脚本无法询问时，装到 `~/.local/bin`。Windows：`~\.flashduty\bin`。见[安装选项](#安装选项) |
| 手动下载 | [GitHub Releases](https://github.com/flashcatcloud/flashduty-cli/releases)：解压后把 `flashduty` 放到 `PATH` 中 |
| 登录 | `flashduty login --browser`：在同一台机器的浏览器中用 OAuth 登录（登录完成后回跳到 `127.0.0.1`），最多等待 5 分钟；加 `--no-browser`（或单独传 `--no-browser`）仅打印登录链接而不自动拉起浏览器。`flashduty login --device`：用于没有浏览器的机器（SSH、容器、Agent 沙箱），打印一个地址和一个短验证码，你在任意已登录控制台的设备上打开地址、核对验证码并批准，最多等待 10 分钟。`flashduty login --app-key`：在隐藏输入中键入 APP Key（控制台：我的 → APP Key）。不带参数的 `flashduty login` 会询问用哪种；没有终端时使用 `--device` |
| 脚本与 CI | 设置 `FLASHDUTY_APP_KEY`，无需登录。凭据优先级见[认证与配置](#认证与配置) |
| 私有化部署 | `--base-url`、`FLASHDUTY_BASE_URL` 或 `flashduty config set base_url <url>`（默认 `https://api.flashcat.cloud`），设置后再登录 |

### 安装并登录

```bash
curl -sSL https://static.flashduty.com/flashduty-cli/install.sh | sh   # Windows：irm https://static.flashduty.com/flashduty-cli/install.ps1 | iex
flashduty login
flashduty whoami
```

要让 AI 编程助手（Claude Code、Codex、Cursor、Gemini CLI 等）使用 CLI，再为本机检测到的助手安装 `flashduty` skill（需要 Node.js）：

```bash
npx skills add flashcatcloud/flashduty-cli -y -g
```

### 让 Agent 代为安装

把下面这段话发给能执行 shell 命令的 Agent，如 Claude Code、Codex 或 Cursor 的 Agent 模式：

```text
帮我在这台机器上安装 Flashduty CLI 和它的 Agent skill，然后让我登录。
1. 安装 CLI。macOS/Linux：curl -sSL https://static.flashduty.com/flashduty-cli/install.sh | sh
   Windows PowerShell：irm https://static.flashduty.com/flashduty-cli/install.ps1 | iex
   如果安装脚本提示安装目录不在 PATH 中，就用它打印的完整路径调用 flashduty。
2. 安装 skill：npx skills add flashcatcloud/flashduty-cli -y -g
3. 如果这台机器上有我能看到的浏览器，运行 flashduty login --browser；否则运行 flashduty login --device。--browser 会打开我的浏览器，最多等 5 分钟，把它打印的登录地址发给我，以防浏览器没有打开。--device 会打印一个地址和一个验证码，把两者都发给我，我在自己的设备上批准，它最多等 10 分钟。如果你的 shell 会更早超时，就放到后台运行。
4. 运行 flashduty whoami，告诉我显示的账户和成员。
不要让我把 APP Key 粘贴到对话里。
```

## 安装选项

| 变量 | 说明 | 默认值 |
|------|------|--------|
| `FLASHDUTY_VERSION` | 安装指定版本（如 `v1.5.12`） | 最新版 |
| `FLASHDUTY_INSTALL_DIR` | 安装目录 | 见[接入](#接入) |
| `FLASHDUTY_NO_COMPLETION` | 设为 `1` 以跳过 shell 补全安装（`install.sh`） | 未设置 |
| `INSTALLED_NAME` | 安装后的命令名，如 `fduty` | `flashduty` |
| `MIRROR_URL` | 下载镜像地址（必须是 `https://`） | `https://static.flashduty.com/flashduty-cli` |

## 快速上手

```bash
# 处理故障
flashduty incident list --since 24h --severity Critical
flashduty incident info <incident_id>
flashduty incident ack <incident_id>
flashduty incident merge <target_id> --source <id1>,<id2>   # 源故障默认关闭并保留
flashduty incident close <incident_id>

# 谁在值班，最近有什么变更
flashduty oncall who
flashduty change list --since 2h

# 浏览任意模块
flashduty status-page --help
```

## 命令分组

`flashduty <分组> --help` 列出分组内的命令，`flashduty <分组> <命令> --help` 查看 flag 和示例。常用流程见 [CLI 文档](https://docs.flashduty.com/zh/developer/cli)。

| 模块 | 分组 |
|------|------|
| On-call | `incident`、`alert`、`alert-event`、`change`、`channel`、`route`、`oncall`、`schedule`、`calendar`、`integration`、`webhook`、`enrichment`、`field`、`template`、`insight`、`status-page` |
| 监控 | `monit`、`monit-query`、`datasource` |
| RUM | `rum`、`sourcemap` |
| AI SRE | `safari`、`session`、`automation` |
| 平台 | `account`、`member`、`person`、`team`、`role`、`audit` |
| CLI 自身 | `login`、`logout`、`whoami`、`config`、`update`、`version`、`completion` |

### 选择集成类型

集成中心管理的公共集成使用 `flashduty integration …`；属于某个协作空间的专属告警集成使用 `flashduty channel integration-…`：

```bash
flashduty integration list --fields integration_id,name,plugin_type
flashduty channel integration-list --channel-id 20001 --fields integration_id,channel_id,name,plugin_type
```

公共集成实例需要集成中心权限。专属集成读取允许协作空间查看、协作空间管理或集成中心查看权限，同时要求目标空间可见；写入须有协作空间管理权限以及目标空间的管理资格。共用的 `integration type-list` 类型目录允许这三项读取权限；限制了接口范围的 App Key 须允许 `integration.api:read:typeList`。按实际归属选择，不能只凭数字 ID 判断类型。两类命令均使用管理用的 App Key，权限失败时不会自动切换接口。随 CLI 分发的 Agent Skill 提供类型选择、查询和经确认后修改配置的指引。

### 请求体

生成的命令把请求的每个顶层字段做成带类型的 flag，完整 JSON 请求体通过 `--data` 传入（`--data -` 从 stdin 读取）。位置参数和 flag 会覆盖 `--data` 中的同名字段，所以嵌套对象和数组放进 `--data`，标量字段用 flag：

```bash
flashduty status-page change-create <page_id> --type incident \
  --title "API latency elevated" --status investigating \
  --data '{"updates":[{"status":"investigating","description":"Investigating.","component_changes":[{"component_id":"<component_id>","status":"degraded"}]}]}'
```

## 认证与配置

每次 `flashduty login` 都会替换之前保存的凭据，`flashduty logout` 删除已保存的凭据。浏览器登录的访问令牌自动刷新；刷新令牌失效后，命令会提示重新运行 `flashduty login`。

凭据按以下顺序读取：

1. `--app-key` flag（隐藏，供脚本使用）
2. `FLASHDUTY_APP_KEY` 环境变量
3. `~/.flashduty/config.yaml`，由 `flashduty login` 写入，权限 `0600`：浏览器登录得到的令牌或 APP Key。令牌只发往登录时的 API 地址。

```yaml
base_url: https://api.flashcat.cloud
app_key: your_app_key        # flashduty login --app-key 之后
# 或者 flashduty login 之后：
# oauth: {base_url: ..., token_endpoint: ..., access_token: ..., refresh_token: ..., expiry: ...}
```

```bash
flashduty whoami                   # 当前身份和正在使用的凭据
flashduty config show              # 打印当前配置（key 已脱敏）
flashduty config set app_key KEY   # 设置 APP Key
flashduty config set base_url URL  # 修改 API 地址
```

| 环境变量 | 用途 |
|----------|------|
| `FLASHDUTY_APP_KEY` | APP Key |
| `FLASHDUTY_BASE_URL` | API 地址（默认 `https://api.flashcat.cloud`） |
| `FLASHDUTY_NO_UPDATE_CHECK=1` | 关闭每天一次的后台更新检查 |
| `FLASHDUTY_UPDATE_BASE_URL` | `flashduty update` 和更新检查使用的镜像地址 |

CLI 由 AI 编码工具（如 Claude Code、Codex、Cursor、Gemini CLI、Qwen Code）调用时，API 请求的 User-Agent 会带上该工具的名字，例如 `flashduty-cli/1.6.2 Coding-Agent/claude-code`。只上报名字，不包含提示词、文件、路径或其他内容，用于区分 AI 工具发起的请求和人直接输入的命令，便于统计用量和排查问题。任何工具都可以通过设置 `AI_AGENT` 报上自己的名字；没有识别到工具时不附加任何内容。

## 全局 flag

| Flag | 说明 |
|------|------|
| `--output-format` | `table`（默认）、`json` 或 `toon` |
| `--json` | 等同 `--output-format json` |
| `--no-trunc` | 表格输出不截断长字段 |
| `--fields` | `json`/`toon` 输出只保留这些顶层字段（逗号分隔）：列表按行保留，单条记录保留对应 key |
| `--base-url` | 覆盖 API 地址 |
| `--version` | 打印版本（同 `flashduty version`） |

## 输出格式

- **Table**（默认）：对齐的列，给人看；长字段会截断，加 `--no-trunc` 不截断。
- **JSON**（`--json`）：给 `jq` 和脚本用，例如 `flashduty incident list --json | jq '.[].title'`。
- **TOON**（`--output-format toon`）：[Token-Oriented Object Notation](https://github.com/toon-format/toon-go)。JSON 每行都重复字段名，TOON 不重复，列表输出的 token 少得多。LLM 或 Agent 读取输出时用它。

结构化输出（`json`/`toon`）不做裁剪：返回页的每一行、每个字段都完整输出。只要部分字段时用 `--fields`。列表一次输出一页；`total` 或 `has_next_page` 表明还有更多时，stderr 会提示，用 `--page` 取后面的页。

按时间范围查询的命令会在 stderr 上打印实际发出的时间窗口（本地时区），例如 `note: window 2026-10-08T14:00:00+08:00..2026-10-09T14:00:00+08:00 (1d, ended now)`；stdout 仍是纯 `json`/`toon`。`incident list --progress Triggered,Processing` 和 `alert list --active` 在没给 `--since` 时默认查最近 30 天，因为未关闭的记录可能早于一天。

未知 flag 或命令的报错会列出最接近的有效名称，以及该层级所有可用的选项。

## 升级

```bash
flashduty update           # 原地安装最新版
flashduty update --check   # 只检查是否有新版本
```

## 开发

需要 Go 1.26+（见 `go.mod`）。golangci-lint 由 Makefile 自动安装。

```bash
make build        # 构建 bin/flashduty
make test         # 运行测试（带 race 检测）
make check        # fmt、lint、test、build
make gen-cards    # 重新生成 skills/flashduty/reference 中的命令片段
make check-cards  # 用真实命令树校验这些片段
make help         # 全部目标
```

生成的命令在 `internal/cli/zz_generated_*.go`，由 `go run ./internal/cmd/cligen` 根据 go-flashduty 自带的 OpenAPI 规范生成；手写命令放在同一目录。手写命令占用了生成命令的名字时，`TestCuratedCommandsCoverRequestFields` 要求它仍然能设置该 API 的每个请求字段。

| 依赖 | 用途 |
|------|------|
| [go-flashduty](https://github.com/flashcatcloud/go-flashduty) | Flashduty API 客户端，由 OpenAPI 规范生成 |
| [cobra](https://github.com/spf13/cobra) | 命令框架 |
| [toon-go](https://github.com/toon-format/toon-go) | TOON 输出 |
| [yaml.v3](https://pkg.go.dev/gopkg.in/yaml.v3) | 配置文件 |
| [x/term](https://pkg.go.dev/golang.org/x/term) | APP Key 隐藏输入 |

## 相关项目

- [go-flashduty](https://github.com/flashcatcloud/go-flashduty)：Flashduty API 的 Go SDK
- [flashduty-mcp-server](https://github.com/flashcatcloud/flashduty-mcp-server)：Flashduty 的 MCP Server
- [terraform-provider-flashduty](https://github.com/flashcatcloud/terraform-provider-flashduty)：管理 Flashduty 资源的 Terraform Provider

## 参与贡献

欢迎贡献。提交 PR 前请阅读 [CONTRIBUTING.md](CONTRIBUTING.md)，并遵守[行为准则](CODE_OF_CONDUCT.md)。

- [报告问题或提需求](https://github.com/flashcatcloud/flashduty-cli/issues/new/choose)
- [获取帮助](SUPPORT.md)
- [报告安全漏洞](SECURITY.md)

## 许可证

MIT，详见 [LICENSE](LICENSE)。
