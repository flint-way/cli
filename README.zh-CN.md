<div align="center">
  <img src="docs/hero.svg" alt="flintway" width="100%" />

  <p>
    <strong>Agent 在终端里跑偏了，你只能干等？flintway 让你随时插话、先问清再做、改坏了能回滚。</strong>
  </p>

  <p>
    <a href="README.md">English</a> · <strong>简体中文</strong> · <a href="https://github.com/flint-way/core">core 内核</a> · <a href="docs/CLI.md">完整手册</a>
  </p>

  <br />
  <img src="docs/demo.gif" alt="flintway 终端演示" width="860" />
</div>

flintway 是 flint-way 的终端端：单一 Go 二进制，纯本地运行，[core 内核](https://github.com/flint-way/core)直接 import 进进程，直连你配置的模型端点（OpenAI / Anthropic / Gemini 原生协议），无中转、无遥测。它为工程场景而生：读代码、改文件、跑命令、审 diff，都在你的终端和工作区里完成。

## 你是不是也遇到过

- Agent 跑到一半方向错了，只能等它跑完，或者粗暴 Ctrl+C 从头再来
- 需求还没说清它就闷头开干，干完发现做的不是你要的
- 让它改文件心里没底，改坏了不知道怎么退回去
- 危险命令说执行就执行，审批要么全放行要么全拒绝，没有中间档
- 想把 Agent 塞进 CI / 脚本里，输出却是一堆没法解析的终端文本

## 它能做什么

### ❓ 先问清，再开干

`/interview <目标>` 进入反问式需求摸底：它先把模糊需求拆成关键决策点，再一次一个问题逐个问你——为什么问、术语通俗解释、编号选项、自由补充，输入「直接做」随时跳过。问完汇总成需求单和实施计划（范围、步骤、取舍、验收），你确认才执行。启动时也可以直接 `flintway -interview "帮我做个 XX"`。

### 🖐️ 随时插话改向

主人模式（`-master` 或 `/master on`）下，Agent 读文件、改代码、跑工具时你随时输入新指令即可立即打断转向，不必等整轮结束。也可以 `/preempt <msg>` 单次强行切入，或 `/queue` 排队追加后续任务。

<div align="center">
  <img src="docs/master-demo.gif" alt="flintway 主人模式实时抢占演示" width="860" />
</div>

### 🛡️ 敢让它动手

四档权限 `readonly / ask / fast / auto`，四级风控分级审批：L1 可单次、按作用域记住或快速模式一键放行；L2 极高危在 `auto` 下依然逐次确认且禁止记住。`/dryrun` 先暂存预演看彩色 Diff，提交时自动跑 `.flintway/verify.json` 验证，失败全量原子回滚；`/undo`、`/ckpt`、`/rewind` 随时退回去。

### 🔁 改策略先回放

`/replay compare --worktree` 在独立 git worktree 里重放历史轨迹，对比不同模型/Prompt 的分叉点、文件差异与 token/成本差，换策略前先验证，不拿真实工作区试错。

### ⌨️ 纯终端的顺手

`!cmd` 零 Token 直跑本机 Shell，`@path` 自动注入文件或图片上下文，多行输入、历史持久化、实时 Markdown 渲染、斜杠命令补全（bash / zsh / fish / pwsh）。会话、经验记忆、本地 RAG、MCP、技能与多智能体协同都内置。

### 🔌 管道与 CI 友好

`stdin` 管道、`-p` 单次执行、`-json` 结构化结果、`-stream-json` NDJSON 事件流、标准退出码，脚本和 CI 直接能接。

## 快速开始

需要 Go 1.27+。

```bash
go install github.com/flint-way/cli/cmd/flintway@latest
flintway -init   # 配置模型端点与工作区验证
flintway
```

```bash
# 反问式摸底后执行
flintway -interview "帮我给这个项目加一套缓存"

# 单次执行 / 管道 / CI
git diff | flintway -p "审阅这次变更是否存在回归风险" -mode readonly -json
flintway -p "修复 ./internal/auth 下失败的单元测试" -mode auto -stream-json
flintway -p "分析这张报错截图" -attach error.png
```

## 架构

![架构图](docs/architecture.zh-CN.svg)

终端层只负责交互（REPL、反问呈现、审批确认、管道输出），内核能力全部来自 [flint-way/core](https://github.com/flint-way/core)：反问状态机、主人抢占、风控沙箱、DurableRun、本地记忆、eval/replay。模型协议与 MCP 由 core 内的 Eino 通用层驱动。

## 常用命令

| 命令 / 语法 | 说明 |
| :--- | :--- |
| `/interview <目标>` | 反问式需求摸底，先问清再出计划 |
| `/master` `/preempt` `/queue` | 主人模式、立即抢占、插队排队 |
| `!cmd` / `@path` | 零 Token 本地 Shell / 注入文件或图片上下文 |
| `/dryrun` `/undo` `/diff` | 预演沙箱与原子回滚、撤销、查看 Git Diff |
| `/mode` `/whitelist` `/audit` | 权限模式、白名单、脱敏审计日志 |
| `/session` `/ckpt` `/rewind` | 会话管理、检查点、对话回退 |
| `/model` `/replay` | 多模型切换、隔离回放 A/B 对比 |
| `/plan` `/steps` `/tasks` | 规划审批、步骤清单、后台任务 |
| `/mcp` `/rag` `/skills` `/lessons` | MCP、本地 RAG、技能、经验记忆 |

全部 Flags、斜杠命令与退出码见[完整手册](docs/CLI.md)。

**适合**：在终端里做工程任务的人、想让 Agent 改代码又怕失控的人、需要把 Agent 接进脚本/CI 的人、需求经常说不清的新手。

**不适合**：需要图形界面的人（看 [web](https://github.com/flint-way/web) / app）、需要关掉终端后仍后台主动推送的场景（cli 不做通知与主动唤醒，那是桌面端的定位）。

## 隐私与安全

纯本地运行，直连你配置的模型端点，无中转遥测；会话历史、审计日志与 `.env` 保存在 `~/.flintway/`。

## TODO

- [ ] 反问会话持久化：中断后可续问（core 已支持快照，cli 待接）
- [ ] 审批呈现人话化与 web 端对齐（默认不显示原始 JSON）
- [ ] 发布预编译二进制，免 Go 环境安装

## 开发

```bash
go vet ./...
go build ./...
go test ./... -count=1
```

## 许可证

[MIT](LICENSE)
