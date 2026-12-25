<div align="center">
  <img src="docs/hero.svg" alt="flintway" width="100%" />

  <p>
    <strong>单一 Go 二进制的纯本地终端工程智能体。</strong>
  </p>

  <p>
    <a href="README.md">English</a> · <strong>简体中文</strong> · <a href="docs/CLI.md">完整手册</a>
  </p>

  <br />
  <img src="docs/demo.gif" alt="flintway 终端演示" width="860" />
</div>

## 快速开始

需要 Go 1.27+。

```bash
go install ./cmd/flintway
flintway -init
flintway
```

单次执行、Unix 管道与 CI 自动化：

```bash
git diff | flintway -p "审阅这次变更是否存在回归风险" -mode readonly -json
flintway -p "修复 ./internal/auth 下失败的单元测试" -mode auto -stream-json
flintway -p "分析这张报错截图" -attach error.png
```

## 主人模式：运行中实时抢占

开启 `-master` 或 `/master on` 后，Agent 正在读文件、改代码或跑工具时，你**随时输入新指令即可立即打断并转向**，不必干等整轮结束；未开启时也可使用 `/preempt <msg>` 单次强行切入，或通过 `/queue` 排队追加后续任务。

<div align="center">
  <img src="docs/master-demo.gif" alt="flintway 主人模式实时抢占演示" width="860" />
</div>

## 核心能力

| 能力 | 说明 |
| :--- | :--- |
| **预演沙箱与原子回滚** | `/dryrun` 暂存改动并预览彩色 Diff；`/dryrun commit` 自动运行 `.flintway/verify.json`，任一验证失败立即**全量原子回滚**；支持 `/undo`、`/ckpt` 分叉与 `/rewind` 回退。 |
| **隔离回放与 A/B 对比** | `/replay compare --worktree` 在独立 `git worktree` 中无人值守重放历史轨迹，直接输出不同模型/Prompt 的调用分叉点、文件差异、`Δsteps / Δtokens / Δcost` 与结果相似度。 |
| **L2 极高危硬兜底审批** | 支持 `readonly` / `ask` / `fast` / `auto` 四档权限。L1 风险可单次、按作用域记住或 `fast` 一键放行；**L2 极高危操作在 `auto` 模式下依然强制逐次 `[y]/[N]` 确认且禁止记住**。 |
| **零 Token 与纯终端体验** | `!cmd` 零 Token 直跑本机 Shell、`@path` 自动注入文件或图片上下文；内置 `\` / `"""` 多行输入、历史持久化、实时 ANSI Markdown、TTY Spinner 与 `bash` / `zsh` / `fish` / `pwsh` 补全。 |
| **Unix / CI 与扩展生态** | 原生支持 `stdin` 管道、`-attach`、`-json` / `-stream-json`（NDJSON）与标准退出码（`0` / `1` / `2` / `130`）；内置 `/plan`、`/lessons`、`/rag`、`/skills`、`/mcp`、7 阶段 `hooks.json` 与 `/multiagent`。 |

## 常用命令

| 命令 / 语法 | 说明 |
| :--- | :--- |
| `/master` `/preempt` `/queue` | 主人模式开关、立即抢占打断转向、运行中插队排队 |
| `!cmd` / `@path` | 零 Token 执行本地 Shell / 自动注入文件正文或图片附件 |
| `/dryrun` `/undo` `/diff` | 预演沙箱、验证提交与原子回滚、撤销改动、查看 Git Diff |
| `/mode` `/whitelist` `/audit` | 权限模式（`readonly` / `ask` / `fast` / `auto`）、白名单与脱敏审计日志 |
| `/session` `/ckpt` `/rewind` | 多会话管理（`-resume`）、检查点保存/分叉与对话回退 |
| `/model` `/replay` | 多模型端点切换、健康检查与隔离 `worktree` 回放 A/B 对比 |
| `/plan` `/steps` `/tasks` | 规划审批、任务步骤清单与后台进程管理 |
| `/mcp` `/rag` `/skills` `/lessons` | 接入 MCP、本地 RAG、技能注册表与跨会话经验记忆 |

全部 CLI Flags、斜杠命令与退出码说明见 [完整命令行手册](docs/CLI.md)。

## 隐私与安全

纯本地运行，直连你配置的模型端点，无中转遥测；会话历史、审计日志与 `.env` 均保存在 `~/.flintway/`。

## 开发与验证

```bash
go vet ./...
go build ./...
go test ./... -count=1
```

## 开源协议

[MIT](LICENSE)
