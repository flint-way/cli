<div align="center">
  <a href="https://github.com/flint-way/cli">
    <img src="docs/hero.svg" alt="Flintway CLI Hero Banner" width="100%" />
  </a>

  <p align="center">
    <strong>Flintway 纯终端自主智能体与交互式 REPL —— 零 HTTP 与前端依赖，支持终端 L1/L2 实时审批、60+ 斜杠命令与单次非交互 CI 自动化。</strong>
  </p>

  <p align="center">
    <a href="https://go.dev/"><img src="https://img.shields.io/badge/Go-1.27+-18181b?style=flat-square&logo=go&logoColor=white" alt="Go 1.27+" /></a>
    <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-f59e0b?style=flat-square" alt="MIT License" /></a>
    <a href="https://github.com/flint-way/core"><img src="https://img.shields.io/badge/Core-flint--way%2Fcore-18181b?style=flat-square" alt="Powered by flint-way/core" /></a>
    <a href="https://github.com/flint-way/cli/stargazers"><img src="https://img.shields.io/github/stars/flint-way/cli?style=flat-square&color=18181b&labelColor=27272a" alt="GitHub Stars" /></a>
  </p>

  <p align="center">
    <a href="README.md">English</a> | <strong>简体中文</strong>
  </p>

  <p align="center">
    <a href="#核心特性">核心特性</a> ·
    <a href="#终端交互流程">交互流程</a> ·
    <a href="#快速开始">快速开始</a> ·
    <a href="#参数与斜杠命令">参数参考</a> ·
    <a href="#路线图">路线图</a>
  </p>
</div>

---

## Flintway 四仓生态

| 仓库 | 定位 | 仓库地址 |
| :--- | :--- | :--- |
| **`flint-way/core`** | 纯 Go 多智能体内核与 SDK | [github.com/flint-way/core](https://github.com/flint-way/core) |
| **`flint-way/cli`** | 独立纯终端 REPL 与 CLI（**本仓库**） | [github.com/flint-way/cli](https://github.com/flint-way/cli) |
| **`flint-way/web`** | 沙箱隔离 Web 工作台与 REST/SSE 服务 | [github.com/flint-way/web](https://github.com/flint-way/web) |
| **`flint-way/app`** | Wails v3 原生桌面工作站 | [github.com/flint-way/app](https://github.com/flint-way/app) |

---

## 核心特性

- **极简纯终端架构**：通过 `internal/runtime/runtime.go` 与 `internal/cli/bridge.go` 直连 [`github.com/flint-way/core`](https://github.com/flint-way/core)，完全剔除 HTTP Server 与浏览器前端依赖，启动极快、二进制轻量。
- **完整开发者宿主权限**：全机路径文件读写、系统 Shell 执行、后台任务调度、Git/系统巡检、剪贴板与系统打开工具，以及 7 阶段 `hooks.json`。
- **终端 L1 / L2 实时安全审批**：
  - **L1 常规风险**：提示 `[y]` 允许本次 · `[a]` 本会话记住（按工具或 `ScopeKey`） · `[f]` 在 `fast` 模式下放行本会话非高危 · `[N]` 拒绝。
  - **L2 极高危**：始终强制 `[y]` / `[N]` 逐次确认，**即使在 `auto` 模式下也禁止记住**。
- **60+ 斜杠命令与 `-p` 单次模式**：在 `flintway>` REPL 内直接操控会话、时间旅行检查点、Dry-Run 预演与 `.flintway/verify.json` 原子回滚、反事实 `/replay compare`、模型路由与 MCP/Skills，或使用 `-p "..."` 接入脚本与 CI。

---

## 终端交互流程

```mermaid
sequenceDiagram
    participant Dev as "开发者 (终端)"
    participant REPL as "flintway REPL 与桥接层"
    participant Core as "flint-way/core 内核"

    Dev->>REPL: "输入自然语言或 /斜杠命令"
    REPL->>Core: "ag.Run(ctx, input)"
    Core-->>REPL: "EventContentDelta / EventToolCallStart (EventBus)"
    REPL-->>Dev: "流式打印推理输出与工具摘要"
    Core->>REPL: "ConfirmTool (L1 / L2 风险等级)"
    REPL-->>Dev: "终端提示 [y/a/f/N] 审批"
    Dev->>REPL: "输入 y"
    REPL-->>Core: "ConfirmDecision{Allowed: true}"
    Core-->>REPL: "EventDone + 指标统计与检查点"
    REPL-->>Dev: "打印结果并回到 flintway> 提示符"
```

### 终端效果示例

```text
flintway v1.0.0 — 工作区: /repo/service （输入 /help 查看命令，/exit 退出）
flintway> 排查 auth 中间件并跑测试
▸ grep_search "VerifyToken" in internal/auth
▸ edit_file internal/auth/guard.go (+18 -4)
[L1] 允许执行 run_command "go test ./..."？[y] 本次 / [a] 会话记住 / [N] 拒绝: y
✓ go test ./... 通过 (0.42s)
flintway> /dryrun commit
✓ 已提交 2 个暂存文件并通过 .flintway/verify.json 验证
flintway> /replay compare run-1042 --model claude-sonnet
```

---

## 快速开始

```bash
# 1. 配置 .env
cat > .env <<'EOF'
BASE_URL=https://openrouter.ai/api/v1
API_KEY=sk-xxx
MODEL=your_default_model
MODELS=backup_model_1,backup_model_2
EOF

# 2. 启动交互式 REPL
go run ./cmd/flintway

# 3. 单次非交互执行
go run ./cmd/flintway -p "巡检当前仓库并列出潜在并发竞态" -mode auto

# 4. 编译独立二进制
go build -ldflags "-X main.version=v1.0.0" -o flintway ./cmd/flintway
./flintway -version
```

---

## 参数与斜杠命令

<details>
<summary><strong>点击展开命令行参数与高频斜杠命令</strong></summary>

### 命令行参数（Flags）

| 参数 | 默认值 | 说明 |
| :--- | :--- | :--- |
| `-workdir` | 当前目录 | 指定工作区根目录 |
| `-p` | `""` | 单次非交互指令（执行完毕后直接退出） |
| `-mode` | `""` | 初始权限模式（`readonly` \| `ask` \| `fast` \| `auto`） |
| `-model` | `""` | 覆盖当前推理模型 |
| `-plain` | `false` | 关闭 ANSI 颜色与样式（以及流式 Markdown 着色与 Spinner） |
| `-json` | `false` | 以结构化 JSON 输出执行结果（适用于 CI 与 Unix 管道） |
| `-stream-json` | `false` | 以 NDJSON 实时事件流输出执行过程（需配合 `-p` 或管道） |
| `-attach` | `""` | 预挂载文件或图片附件（可重复或逗号分隔） |
| `-resume` | `false` | 启动时自动恢复最近一次非空持久化会话 |
| `-session` | `""` | 启动时恢复指定会话 ID（优先级高于 `-resume`） |
| `-timeout` | `10m` | 单轮推理超时时间（如 `5m`、`30m`） |
| `-init` | `false` | 运行初始化向导（写入 `~/.flintway/.env` 与 `.flintway/verify.json`）并退出 |
| `-master` | `false` | 启用主人模式（运行中支持立即抢占打断） |
| `-completion` | `""` | 输出 Shell 自动补全脚本（`bash` \| `zsh` \| `fish` \| `pwsh`） |
| `-no-memory` | `false` | 禁用会话持久化记忆 |
| `-no-rag` | `false` | 禁用本地 RAG 知识库 |
| `-no-mcp` | `false` | 禁用 MCP 外部工具接入 |
| `-no-multi` | `false` | 禁用多智能体协同 |
| `-no-shell` | `false` | 禁用系统 Shell 工具 |
| `-version` | `false` | 打印版本并退出 |

### 常用斜杠命令

- `/mode [readonly|ask|fast|auto]` — 查看或切换权限模式
- `/session <list|new|switch|rename|delete|id>` — 会话管理
- `/dryrun <get|set|list|commit|discard|verify>` — 预演沙箱、查看暂存 Diff 与 `.flintway/verify.json` 原子回滚提交
- `/checkpoint <save|list|restore|branch|diff>` — 时间旅行检查点与分叉
- `/replay <list|run|compare>` — 反事实轨迹回放与对比
- `/audit [n|replay]` — 查看脱敏审计日志或重放策略判定

完整文档请见 [docs/CLI.md](docs/CLI.md)。

</details>

---

## 测试与验证

```bash
go vet ./...
go build ./...
go test ./... -count=1
```

## 路线图

- [x] 纯 Go 交互式 REPL（`readline`），支持 `/` 二级子命令与动态 `@file` 补全、多行输入（`\` / `"""`）、`!cmd` 本地 Shell 与 `@file` 自动上下文注入
- [x] 轻量流式 Markdown 着色、单行等待 Spinner、动态状态提示符与单轮 Token/耗时摘要行
- [x] 终端 L1 / L2 安全审批统一输入通道、主人模式（`/master`、`/preempt`）与 `-p` / `stdin` 管道 / `-json` / `-stream-json` NDJSON CI 自动化
- [x] 60+ 斜杠命令（Dry-Run、检查点、`/replay compare` A/B 对比表、`/copy`、`/export`、`/clear`、`/init`）
- [x] 主流 Shell 自动补全脚本（`-completion bash|zsh|fish|pwsh`）、`-attach`、`-session`、`-timeout` 与 `-init` 项目向导

## 参与贡献

欢迎提交 Issue 与 Pull Request！请在提交前运行 `go test ./... -count=1`。

## 开源协议

基于 [MIT License](LICENSE) 开源。

## Star History

<a href="https://star-history.com/#flint-way/cli&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=flint-way/cli&type=Date&theme=dark" />
    <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=flint-way/cli&type=Date" />
    <img alt="Star History Chart" src="https://api.star-history.com/svg?repos=flint-way/cli&type=Date" />
  </picture>
</a>
