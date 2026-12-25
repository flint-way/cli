# `flint-way/cli` 功能设计与演进规划

## 1. 仓库定位

**`flint-way/cli`** 是面向开发者的**纯终端工程智能体**。零 HTTP Server、零前端依赖，通过 `internal/runtime` 与 `internal/cli` 直连 `flint-way/core`，专注本地代码理解、改造、测试验证与 CI/CD 自动化。

---

## 2. 端侧专属工具面（Developer Toolchain）

从 `core/tool/builtin` 纯化迁出后，`cli` 将独占并维护完整的本地工程工具链：
- **代码读写与精准重构**：工作区及宿主路径下的 `read_file`、`write_file`、`edit_file`、`multi_edit`、`grep_search`、`find_files`。
- **事务性提交闭环**：`Dry-Run` 预演暂存 + `.flintway/verify.json` 自动校验失败回滚。
- **系统与版本控制**：`run_command`（Shell）、后台任务调度（`run_background_task` / `manage_task`）、`git_inspect`、`sys_inspect`、7 阶段 `hooks.json`。

---

## 3. 特色功能规划（Roadmap）

- **P0（已完成）：Unix 管道与 CI 自动化**
  - [x] 支持标准输入 `stdin` 管道（例如 `git diff | flintway -p "审阅这次变更"`、`go test ./... 2>&1 | flintway -p "定位失败根因"`）。
  - [x] 新增 `-json` 结构化输出模式（`CLIJSONResult`）与规范退出码（`0` 成功 / `1` 异常 / `2` 参数错误 / `130` 中断）。
- **P1（已完成）：极致终端交互（TUI）与断点续聊**
  - [x] 终端内彩色 Unified Diff 语法高亮渲染（`FormatDiffANSI`）与实时事件流。
  - [x] 新增 `-resume` 参数自动恢复最近会话；支持 `/` 命令与 `@文件` 路径自动补全、`bash` / `zsh` / `fish` / `pwsh` 补全脚本生成（`-completion`）。
  - [x] 新增 `-master` 启动参数与 `/master [on|off]`、`/preempt <msg>` 主人模式立即抢占命令。
- **P2（已完成）：多智能体 Worktree 与终端评测**
  - [x] 订阅 `EventSubAgent` 实时输出 `git worktree` 并行进度。
  - [x] 在 `/replay compare` 中直接输出对齐的多模型 A/B 对比评测表。
- **P3（已完成）：轻量流式终端与工程化全面升级**
  - 详见第 5 节（16 项改造已全部在 `cli/` 内落地，零改动 `core/`）。

---

## 4. 明确不做（Non-Goals）

- 不内置任何 HTTP/SSE 服务或浏览器前端。
- 不做面向非开发者的桌面浮窗、托盘或个人日程生活管理功能。
- 不引入全屏 Alternate-Screen TUI，保留终端原生滚屏、选中复制与零重依赖启动体验。

---

## 5. P3 详细设计：轻量流式交互与工程化升级

### 5.1 总体原则与边界

- **架构底座**：保持轻量流式终端（无全屏接管、不新增重型 TUI 框架），兼容 Windows PowerShell/CMD、macOS、Linux 及非 TTY 管道环境。
- **修改边界**：所有改动收敛在 `cli/` 目录内，复用 `flint-way/core` 既有公开接口（`Agent`、`GetMetrics`、`MemoryStore`、`platform.WriteClipboard`、`VerifyConfig` 等），不改动 `core/`。
- **零回归**：`-plain`、`-json`、非交互管道模式与既有单测保持完全兼容。

---

### 5.2 模块一：输入层增强（4 项）

涉及文件：`internal/cli/input.go`（新增）、`internal/cli/bridge.go`、`internal/cli/tui.go`

1. **多行输入（`\` 续行 + `"""` 块模式）**
   - 在 `RunREPL` 读取循环中引入轻量多行状态机 `readMultilineInput(rl)`：
     - **行尾续行**：若输入行以单个 `\` 结尾，去掉末尾 `\` 换行并切换续行提示符 `... ` 继续读取。
     - **块模式**：输入以 `"""` 开头时进入多行块采集，直到再次遇到独立 `"""` 或行尾 `"""` 闭合后一次性提交；块内 `Ctrl+C` 仅取消当前块输入，不退出 REPL。
2. **输入历史持久化**
   - 在 `readline.Config` 中配置 `HistoryFile`（默认 `~/.flintway/history`，自动创建目录；读取失败时静默降级为纯内存历史）与 `HistoryLimit`（如 1000）。
   - 敏感命令或空行不写入历史。
3. **`!cmd` 快捷本地 Shell**
   - 在 `RunREPL` 中拦截 `!` 前缀输入（先于普通消息）：
     - `! <command>` 在当前 `b.ag.WorkDir` 下通过本机 Shell（Windows 使用 `cmd /C` 或 PowerShell，Unix 使用 `sh -c`）直接执行并将 stdout/stderr 实时流式输出到 `b.out`。
     - 不经过 LLM、不计入对话上下文与 Token 消耗；支持 `Ctrl+C` 中断子进程。
4. **`@file` 自动上下文注入 + `/cd` 补全修复**
   - **修复 `/cd` 补全滞后**：将 `NewCompleter(workDir string)` 调整为 `NewCompleter(workDirFn func() string)`，每次触发补全时动态读取 `b.ag.WorkDir`。
   - **自动读取注入**：在 `SendMessage` / `SendMessageCapture` 发送前新增 `expandAtFileMentions(workDir, text string)`：
     - 识别独立 `@relative/path`（排除邮箱地址与代码块内误匹配），仅当目标文件真实存在且为普通文本文件时读取内容。
     - 单文件上限（默认 64KB）与单轮总注入上限（默认 128KB），超出时截断并打印简短提示；二进制/图片文件自动提示改用 `/attach` 或自动转为附件。
     - 以结构化标签 `<file path="...">...</file>` 追加到发送内容，并向终端打印 `[context] 已注入 N 个文件 (...)`。

---

### 5.3 模块二：输出展示与状态反馈（4 项）

涉及文件：`internal/cli/render.go`（新增）、`internal/cli/spinner.go`（新增）、`internal/cli/bridge.go`

1. **动态状态提示符（Prompt）**
   - 新增 `b.formatPrompt() string`，每次 `rl.Readline()` 前调用 `rl.SetPrompt(b.formatPrompt())` 刷新：
     - 格式：`[mode|shortModel] dirName> `（彩色模式带浅色标签，`-plain` 为纯文本）。
     - 若开启特殊状态，自动附加精简徽章：`[dryrun]`、`[plan]`、`[master]`。
2. **单行等待 Spinner**
   - 新增 `cliSpinner`（仅在 `!b.Plain && !b.Quiet && isTTY(b.out)` 时启用）：
     - 在 `SendMessage` 启动等待首字（TTFT）及 `EventTool(phase="start")` 后启动 `\r` 单行微动画（例如 `⠋ 思考中...` / `⠋ 运行 run_command...`）。
     - 任何正文 chunk、reasoning、工具输出、审批提示打印前，先在 `printMu` 保护下调用 `spinner.StopAndClear()` 擦除当前行，确保历史输出零残影。
3. **单轮完成摘要行**
   - `SendMessage` 开始前记录 `start := time.Now()`、工具计数与 `b.ag.GetMetrics()` 快照；结束时计算本轮增量：
     - 打印浅灰单行：`── 2.4s · 3 tools · 1,240 in / 480 out ──`（若指标为 0 则省略对应段；`-quiet` 不输出）。
4. **轻量流式 Markdown 着色**
   - 激活并落地 `Bridge.Glam`（默认在 TTY 且非 `-plain` 时开启，`-plain` 自动关闭），新增零重依赖的流式行级渲染器 `StreamMarkdownWriter`：
     - 维护最小状态（是否在 ` ``` ` 代码块内 + 当前未换行缓冲），逐行实时输出：
       - 代码块围栏与内容：青色/灰底区分；
       - 标题（`#`~`###`）：加粗亮色；
       - 行内代码 `` `...` ``：淡青高亮；
       - 加粗 `**...**`：ANSI Bold。
     - 保留原始文本结构，不破坏终端选中复制体验，结束后 flush 剩余缓冲。

---

### 5.4 模块三：底层交互稳定性与斜杠命令补齐（4 项）

涉及文件：`internal/cli/bridge.go`、`internal/cli/tui.go`、`internal/cli/commands_session.go`、`internal/cli/commands_workflow.go`

1. **统一审批/提问输入通道**
   - 在 `Bridge` 上保存当前活跃的 `rl *readline.Instance`（带互斥保护）并提供统一 `b.readInteractiveLine(prompt string) (string, error)`：
     - 交互 REPL 运行中，优先通过 `rl.SetPrompt(prompt)` + `rl.Readline()` 读取审批/提问/计划确认，读完后恢复主提示符；
     - 非 REPL / 单测注入自定义 `io.Reader` 时自动回退到 `b.in.ReadString('\n')`。
   - 彻底消除 `readline` 与 `bufio.NewReader(os.Stdin)` 争抢 stdin 导致的回显异常与吃字符问题。
2. **二级子命令 Tab 自动补全**
   - 扩展 `cliAutoCompleter.Do`，维护子命令映射表 `slashSubcommands map[string][]string`：
     - `/mode` → `readonly`, `ask`, `fast`, `auto`
     - `/session` → `list`, `new`, `switch`, `rename`, `delete`, `id`
     - `/dryrun` → `get`, `set`, `list`, `commit`, `discard`, `verify`
     - `/model` → `list`, `use`, `add`, `remove`, `remote`, `fetch`, `sync`, `store`, `health`
     - `/ckpt` → `save`, `restore`, `list`, `fork`
     - `/replay` → `list`, `run`, `show`, `diff`, `compare`
     - `/plan` → `on`, `off`, `status`, `submit`
     - `/master` → `on`, `off`
     - `/tasks` → `list`, `status`, `kill`
     - `/attach` → `list`, `clear` + 工作区文件路径补全
3. **新增高频实用命令**
   - `/copy`：记录最近一轮完整 assistant 回复 `b.lastReply`，调用 `platform.WriteClipboard(ctx, b.lastReply)` 一键写入系统剪贴板并提示字节数。
   - `/export [path]`：读取当前会话历史（`b.ag.MemoryStore.Get(b.ag.CurrentSessionID())`），仅导出 `user` / `assistant` 正文对话为结构化 Markdown 文件（默认 `./flintway-session-<id>.md`）。
   - `/clear`：向终端输出清屏序列 `\x1b[2J\x1b[H`（`-plain` 下提示已忽略）。
4. **清理历史遗留与隐患**
   - 从 `/help`、`cliSlashCommands` 和 `handleCommand` 中移除已废弃的 `/pipeline`（或在触发时仅保留一句精简迁移提示，不再暴露在补全与帮助中）。
   - 修正 `/mcp close`：不再调用 `b.ag.Close()` 误关整个 Agent；检查 `core` 是否提供独立关闭接口，若无则仅清理 MCP 相关状态或提示“当前内核不支持热断开 MCP，需重启 CLI 或以 `-no-mcp` 启动”，防止误杀会话与记忆存储。

---

### 5.5 模块四：CLI 参数、CI 自动化与初始化向导（4 项）

涉及文件：`cmd/flintway/main.go`、`internal/cli/stream_json.go`（新增）、`internal/cli/init_wizard.go`（新增）、`internal/cli/tui.go`

1. **`-attach <path>` 命令行参数**
   - 实现 `flag.Value` 多值参数 `multiStringFlag`，支持 `-attach a.png -attach b.log` 或逗号分隔。
   - 复用 `Bridge.AttachFile(path string) error`（从 `handleAttach` 抽离公共逻辑），在 `-p` 单次模式与交互模式启动前预挂载附件。
2. **`-session <id>` 与 `-timeout <duration>` 参数**
   - `-session <id>`：启动时直接调用 `ag.SwitchSession(id)` 恢复指定会话（优先级高于 `-resume`；不存在时输出清晰错误并以退出码 `2` 退出）。
   - `-timeout <duration>`：支持 Go 时长格式（如 `5m`、`30m`），写入 `Bridge.TurnTimeout`（默认 `10*time.Minute`），替代 `SendMessage` / `SendMessageCapture` 中写死的常量。
3. **`-stream-json`（NDJSON 实时事件流）**
   - 新增 `-stream-json` flag（仅配合单次模式或管道输入使用，自动隐含 `Plain=true`、`Quiet=true`，日志定向到 `stderr`）。
   - 定义统一事件封包 `StreamJSONEvent`：
     ```go
     type StreamJSONEvent struct {
         Type      string `json:"type"`                 // start | reasoning | delta | tool_start | tool_end | subagent | done | error
         Timestamp string `json:"ts"`
         Content   string `json:"content,omitempty"`
         Tool      string `json:"tool,omitempty"`
         Detail    string `json:"detail,omitempty"`
         SessionID string `json:"session_id,omitempty"`
         Model     string `json:"model,omitempty"`
         Duration  int64  `json:"duration_ms,omitempty"`
         Error     string `json:"error,omitempty"`
     }
     ```
   - 每收到事件立即编码为单行 JSON 写入 `stdout` 并 flush，方便 CI 日志系统、GitHub Actions 或外部编排脚本实时消费。
4. **`-init` / `/init` 项目初始化向导**
   - 支持命令行 `flintway -init` 与 REPL 内 `/init` 双入口：
     - **环境配置检查**：检测全局 `~/.flintway/.env` 是否存在，缺失或字段不完整时交互式引导填写 `BASE_URL`、`API_KEY`、`MODEL`（已有文件时询问是否保留/覆盖，避免误覆盖密钥），并由 `runtime.NewAgent` 自动加载（优先级：进程环境变量 > 工作区 `.env` > `~/.flintway/.env`）。
     - **项目验证自动探测**：根据工作区特征文件自动推荐 `.flintway/verify.json`：
       - `go.mod` → `{"command":"go","args":"test ./... -count=1","timeout":"120s"}`
       - `package.json` → `{"command":"npm","args":"test","timeout":"120s"}`
       - `pyproject.toml` / `pytest.ini` → `{"command":"pytest","args":"-q","timeout":"120s"}`
       - `Cargo.toml` → `{"command":"cargo","args":"test","timeout":"180s"}`
     - 确认后写入 `.flintway/verify.json`，在 REPL 内自动调用 `b.ag.ReloadVerifier()` 立即生效。
5. **同步更新 Shell 自动补全脚本**
   - `CompletionScript`（`bash` / `zsh` / `fish` / `pwsh`）同步补充 `-attach`、`-session`、`-timeout`、`-stream-json`、`-init`。

---

### 5.6 建议实施顺序与验证清单

- **Batch 1（底座与交互体验）**：`input.go`（多行、历史、`!cmd`、`@file` 注入）+ `render.go` / `spinner.go`（动态提示符、Spinner、摘要行、流式 Markdown）+ 统一输入通道与二级补全。
- **Batch 2（新命令与工程化）**：`/copy`、`/export`、`/clear`、清理 `/pipeline` 与修正 `/mcp close` + `-attach`、`-session`、`-timeout`、`-stream-json`、`-init` / `/init` + Shell 补全更新。
- **验证标准**：
  - 单元测试覆盖：`ParseMultiline`、`expandAtFileMentions`、`StreamMarkdownWriter`、二级补全、`/export`、`-attach`、`-stream-json` NDJSON 输出、`init` 项目探测。
  - 全量检查：`go vet ./...`、`go build ./...`、`go test ./... -count=1` 全部通过。
  - 文档同步：更新 `cli/docs/CLI.md` 与 `cli/README.zh-CN.md`。
