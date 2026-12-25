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

---

## 4. 明确不做（Non-Goals）

- 不内置任何 HTTP/SSE 服务或浏览器前端。
- 不做面向非开发者的桌面浮窗、托盘或个人日程生活管理功能。
