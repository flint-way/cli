# flintway CLI 使用指南

`flintway` 是 Flintway 的命令行终端入口（位于 [`cmd/flintway/main.go`](../cmd/flintway/main.go)），通过 [`internal/cli/bridge.go`](../internal/cli/bridge.go) 桥接底层 Core 引擎，提供纯终端交互式 REPL 与单次非交互执行，零 HTTP 与前端依赖。

---

## 1. 架构定位

- **默认纯终端直连 Core**：通过 `ag.Subscribe(...)` 订阅 Core `EventBus` 实时输出推理片段、工具执行、队列与故障转移事件，并由 `readline` 提供交互式终端循环。

---

## 2. 构建与快速启动

```bash
# 1. 启动交互式 REPL
go run ./cmd/flintway

# 2. 单次非交互执行（执行完毕自动退出）
go run ./cmd/flintway -p "检查当前目录结构" -mode auto

# 3. Unix 管道 + 结构化 JSON 输出（适用于 CI / Git Hooks）
git diff | go run ./cmd/flintway -p "审阅本次变更风险" -mode readonly -json

# 4. 生成 Shell 自动补全脚本
go run ./cmd/flintway -completion pwsh

# 5. 编译独立二进制（支持注入版本号）
go build -ldflags "-X main.version=v1.0.0" -o flintway ./cmd/flintway
./flintway -version
```

---

## 3. 命令行参数（Flags）

| 参数 | 默认值 | 说明 |
| :--- | :--- | :--- |
| `-workdir` | 当前目录 | 指定工作区根目录 |
| `-p` | `""` | 单次非交互指令（执行完毕后直接退出） |
| `-mode` | `""` | 初始权限模式：`readonly` \| `ask` \| `fast` \| `auto` |
| `-model` | `""` | 覆盖当前推理模型名称 |
| `-plain` | `false` | 关闭 ANSI 颜色与样式（以及流式 Markdown 着色与 Spinner） |
| `-json` | `false` | 以结构化 JSON 输出执行结果（适用于 CI 与管道） |
| `-stream-json` | `false` | 以 NDJSON 实时事件流输出执行过程（需配合 `-p` 或管道输入） |
| `-attach` | `""` | 预挂载文件或图片附件（可重复传入或逗号分隔） |
| `-resume` | `false` | 启动时自动恢复最近一次持久化会话 |
| `-session` | `""` | 启动时恢复指定会话 ID（优先级高于 `-resume`） |
| `-timeout` | `10m` | 单轮推理超时时间（Go 时长格式，如 `5m`、`30m`） |
| `-init` | `false` | 运行项目初始化向导（配置 `~/.flintway/.env` 与工作区 `.flintway/verify.json`）并退出 |
| `-master` | `false` | 启用主人模式（支持立即抢占打断） |
| `-completion` | `""` | 输出 Shell 自动补全脚本：`bash` \| `zsh` \| `fish` \| `pwsh` |
| `-no-memory` | `false` | 禁用会话持久化记忆 |
| `-no-rag` | `false` | 禁用本地 RAG 知识库 |
| `-no-mcp` | `false` | 禁用 MCP 外部工具接入 |
| `-no-multi` | `false` | 禁用多智能体协同 |
| `-no-shell` | `false` | 禁用系统 Shell 工具 |
| `-version` | `false` | 打印 `flintway <version>` 并退出 |

---

## 4. 交互式安全审批与钩子

`MountInteractiveHooks()` 在交互模式下为终端挂载以下阻塞决策钩子：

- **L1 常规风险审批**：提示 `[y] 允许本次` / `[a] 本会话记住此类操作`（按工具或细粒度 `ScopeKey` 放行） / `[N] 拒绝`。
  - 在 **`fast` 模式**下首次触发 L1 时，额外提供 `[f] 放行本会话全部非高危`。
- **L2 极高危审批**：强制提示 `[y] 允许本次` / `[N] 拒绝`，**禁止记住**（`auto` 模式下仍逐次审批）。
- **结构化提问与计划审批**：交互模式下挂载 `OnAskUserWithContext` 与规划审批钩子，支持选项编号与自定义文本回答。
- **非交互模式（`-p`）**：默认拒绝所有需要审批的高风险操作（可配合 `-mode auto` 自动放行 L1，L2 仍受拦截），且不挂载 `OnAskUserWithContext`（沿用 Core 文本提问降级）。

---

## 5. 斜杠命令参考

在交互式 REPL 中输入以 `/` 开头的指令即可触发对应控制能力；其余文本将作为普通消息发送给 Core 流式对话。

### 5.1 基础与控制
| 命令 | 说明 |
| :--- | :--- |
| `/help` | 显示完整命令帮助 |
| `/exit` / `/quit` | 退出 CLI |
| `/status` | 查看当前运行态（phase/step/queue）、权限模式、白名单、工作区与会话 ID |
| `/interrupt` | 中断当前正在执行的运行 |
| `/master [on\|off]` | 查看或切换主人模式（开启后运行中收到新指令将立即抢占打断重答） |
| `/preempt <msg>` | 立即抢占打断当前回答并转向新指令 |
| `/version` | 查看 `flintway` 版本信息 |

### 5.2 工作区、权限与配置
| 命令 | 说明 |
| :--- | :--- |
| `/cd <path>` | 切换工作区目录 |
| `/mode [readonly\|ask\|fast\|auto]` | 查看或切换权限模式 |
| `/config <get\|set> [k v]` | 查看或设置运行配置 |
| `/prompt [get\|set <内容>]` | 查看或设置 System Prompt |
| `/whitelist <add\|list\|clear> <scope>` | 管理会话级工具/作用域白名单 |

### 5.3 模型与可观测
| 命令 | 说明 |
| :--- | :--- |
| `/model <list\|use\|add\|remove\|remote\|fetch\|sync\|store\|health>` | 多模型端点管理、远端拉取/增量同步、持久化与健康探测 |
| `/monitor` | 查看运行指标与模型健康状态 |
| `/trace <list\|read>` | 查看或读取运行轨迹 |
| `/audit [n]` | 查看最近 `n` 条脱敏安全审计日志 |
| `/events` | 查看最近事件订阅状态 |
| `/tool list` | 列出当前已注册工具 |

### 5.4 会话与时间旅行
| 命令 | 说明 |
| :--- | :--- |
| `/session <list\|new\|switch\|rename\|delete\|id>` | 会话管理（列表、新建、切换、重命名、删除、查看当前 ID） |
| `/ckpt <save\|restore\|list\|fork>` | 检查点时间旅行（保存、回退、列表、分叉新会话） |
| `/dryrun <get\|set\|list\|commit\|discard\|verify>` | 预演沙箱开关、暂存列表查看、原子提交（若配置 `.flintway/verify.json` 则提交后自动验证，失败回滚全部文件并打印明细）、丢弃；`verify` 查看当前验证命令，`verify reload` 重载 |
| `/replay <list\|run\|show\|diff\|compare> [run_id] [--model m] [--prompt p] [--tools a,b] [--max n] [--worktree] [--keep]` | 轨迹回放：`list` 列出最近轨迹与已存回放；`run` 用原参数（或指定变体）真跑一条轨迹并落盘指标；`compare` 原参数 + 变体各跑一次直接给 diff（工具序列分叉点、文件集合差异、Δsteps/Δtokens/Δcost、答案相似度）；`show` 看回放详情；`diff` 回放 vs 原始 run 或回放 vs 回放；`--worktree` 在隔离 git worktree 里跑，`--keep` 保留现场。回放子 Agent 无人值守隔离：Auto 权限、不继承审批钩子 / 会话白名单 / 记忆 / RAG / 子 Agent；L2 极高危操作自动拒绝并记入 `traces/replays/audit.jsonl` |
| `/rewind [n]` | 回退对话到第 `n` 轮之前 |
| `/undo` | 撤销最近一次磁盘文件改动 |
| `/diff [path]` | 查看工作区 Git 差异 |
| `/summarize` | 触发上下文压缩（软着陆总结） |

### 5.5 协作、任务与扩展
| 命令 | 说明 |
| :--- | :--- |
| `/plan <on\|off\|status\|submit> [计划]` | 规划模式开关、状态查看与提交审批 |
| `/ask submit <问题>` | 结构化提问测试 |
| `/steps` | 查看当前任务步骤清单 |
| `/tasks [list\|status <id>\|kill <id>]` | 后台进程任务管理 |
| `/queue [list\|add <msg>\|clear]` | 运行中插队消息队列管理 |
| `/attach [<path>\|list\|clear]` | 附加图片或文件附件 |
| `/copy` | 复制最近一轮完整回复到系统剪贴板 |
| `/export [path]` | 导出当前会话 User / Assistant 正文对话为 Markdown |
| `/clear` | 清空终端屏幕 |
| `/init` | 运行交互式项目环境与 `.flintway/verify.json` 初始化向导 |
| `/lessons [add\|del\|关键词]` | 跨会话经验记忆管理 |
| `/rag [dir]` | 查看或重载本地 RAG 知识库 |
| `/cache [clear]` | 查看或清空只读工具缓存 |
| `/skills` | 查看技能注册表状态 |
| `/mcp <enable\|close>` | 启用外部 MCP 连接 |
| `/multiagent <enable>` | 多智能体开关 |

### 5.6 交互输入增强与流式展示
- **多行输入**：行尾单个 `\` 续行（切为 `... ` 提示符），或使用 `"""` 开启/闭合多行块（块内 `Ctrl+C` 仅取消当前块输入）。
- **输入历史持久化**：自动保存在 `~/.flintway/history`（最多 1000 条，自动跳过空行与含敏感凭据的命令）。
- **`!cmd` 本地 Shell**：以 `!` 开头直接在当前工作区通过本机 Shell 执行命令并实时输出，不经过 LLM（受 `-no-shell` 约束）。
- **`@file` 自动上下文注入**：消息中的 `@relative/path` 会自动注入文本文件内容（单文件 64KB / 单轮 128KB 上限）；图片自动挂载为附件，二进制文件跳过并提示改用 `/attach`。
- **动态状态提示符与流式反馈**：提示符实时显示 `[mode|model] dir>` 及 `[dryrun]`/`[plan]`/`[master]` 徽章；等待首字与工具执行期间显示单行 Spinner，支持轻量流式 Markdown 着色，并在每轮结束后打印耗时/工具数/Token 摘要行。
