<div align="center">
  <a href="https://github.com/flint-way/cli">
    <img src="docs/hero.svg" alt="Flintway CLI Hero Banner" width="100%" />
  </a>

  <p align="center">
    <strong>Pure Go autonomous terminal agent &amp; interactive REPL for Flintway — zero HTTP or frontend dependencies, inline L1/L2 approval, 60+ slash commands, and single-shot CI automation.</strong>
  </p>

  <p align="center">
    <a href="https://go.dev/"><img src="https://img.shields.io/badge/Go-1.27+-18181b?style=flat-square&logo=go&logoColor=white" alt="Go 1.27+" /></a>
    <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-f59e0b?style=flat-square" alt="MIT License" /></a>
    <a href="https://github.com/flint-way/core"><img src="https://img.shields.io/badge/Core-flint--way%2Fcore-18181b?style=flat-square" alt="Powered by flint-way/core" /></a>
    <a href="https://github.com/flint-way/cli/stargazers"><img src="https://img.shields.io/github/stars/flint-way/cli?style=flat-square&color=18181b&labelColor=27272a" alt="GitHub Stars" /></a>
  </p>

  <p align="center">
    <strong>English</strong> | <a href="README.zh-CN.md">简体中文</a>
  </p>

  <p align="center">
    <a href="#features">Features</a> ·
    <a href="#terminal-interaction-flow">Architecture</a> ·
    <a href="#quick-start">Quick Start</a> ·
    <a href="#cli-flags--slash-commands">Reference</a> ·
    <a href="#roadmap">Roadmap</a>
  </p>
</div>

---

## Flintway Ecosystem

| Repository | Role | Link |
| :--- | :--- | :--- |
| **`flint-way/core`** | Pure Go agent kernel & SDK | [github.com/flint-way/core](https://github.com/flint-way/core) |
| **`flint-way/cli`** | Standalone terminal REPL & CLI (**this repo**) | [github.com/flint-way/cli](https://github.com/flint-way/cli) |
| **`flint-way/web`** | Sandboxed Web workspace & REST/SSE server | [github.com/flint-way/web](https://github.com/flint-way/web) |
| **`flint-way/app`** | Native Wails v3 desktop application | [github.com/flint-way/app](https://github.com/flint-way/app) |

---

## Features

- **Zero HTTP / UI Bloat**: Compiled straight against [`github.com/flint-way/core`](https://github.com/flint-way/core) via `internal/runtime/runtime.go` and `internal/cli/bridge.go`. Fast startup, tiny binary, pure terminal UX.
- **Full Developer Host Power**: Unrestricted filesystem access, system shell execution, background task orchestration, `git` & system inspection, clipboard/open-target tools, and 7-stage `hooks.json`.
- **Interactive L1 / L2 Safety Prompts**:
  - **L1 Elevated**: `[y]` allow once · `[a]` remember for this session (per tool or `ScopeKey`) · `[f]` allow all non-critical in `fast` mode · `[N]` deny.
  - **L2 Critical**: Always requires explicit `[y]` / `[N]` — **never remembered**, even in `auto` mode.
- **60+ Slash Commands & CI Mode**: Manage sessions, time-travel checkpoints, dry-run diffs + `.flintway/verify.json` rollback, counterfactual `/replay compare`, models, MCP servers, and skills in the `flintway>` REPL, or run `-p "..."` in scripts.

---

## Terminal Interaction Flow

```mermaid
sequenceDiagram
    participant Dev as "Developer (Terminal)"
    participant REPL as "flintway REPL & Bridge"
    participant Core as "flint-way/core Engine"

    Dev->>REPL: "Enter prompt or /command"
    REPL->>Core: "ag.Run(ctx, input)"
    Core-->>REPL: "EventContentDelta / EventToolCallStart (EventBus)"
    REPL-->>Dev: "Stream tokens & tool diffs"
    Core->>REPL: "ConfirmTool (L1 / L2 Risk Tier)"
    REPL-->>Dev: "Prompt [y/a/f/N] via readline"
    Dev->>REPL: "y"
    REPL-->>Core: "ConfirmDecision{Allowed: true}"
    Core-->>REPL: "EventDone + Metrics & Checkpoint"
    REPL-->>Dev: "Print summary & return to flintway> prompt"
```

### Terminal Preview

```text
flintway v1.0.0 — workspace: /repo/service (type /help for commands, /exit to quit)
flintway> audit auth middleware and run tests
▸ grep_search "VerifyToken" in internal/auth
▸ edit_file internal/auth/guard.go (+18 -4)
[L1] Allow run_command "go test ./..."? [y] once / [a] session / [N] deny: y
✓ go test ./... passed (0.42s)
flintway> /dryrun commit
✓ Committed 2 staged files and verified via .flintway/verify.json
flintway> /replay compare run-1042 --model claude-sonnet
```

---

## Quick Start

```bash
# 1. Configure .env
cat > .env <<'EOF'
BASE_URL=https://openrouter.ai/api/v1
API_KEY=sk-xxx
MODEL=your_default_model
MODELS=backup_model_1,backup_model_2
EOF

# 2. Interactive REPL
go run ./cmd/flintway

# 3. Single-shot non-interactive automation
go run ./cmd/flintway -p "Inspect this repository and list potential race conditions" -mode auto

# 4. Build standalone binary
go build -ldflags "-X main.version=v1.0.0" -o flintway ./cmd/flintway
./flintway -version
```

---

## CLI Flags & Slash Commands

<details>
<summary><strong>Click to expand flags &amp; key slash commands</strong></summary>

### Flags

| Flag | Default | Description |
| :--- | :--- | :--- |
| `-workdir` | `.` | Target workspace directory |
| `-p` | `""` | Single-shot non-interactive prompt (runs and exits) |
| `-mode` | `""` | Initial permission mode (`readonly` \| `ask` \| `fast` \| `auto`) |
| `-model` | `""` | Override active reasoning model |
| `-plain` | `false` | Disable ANSI colors, streaming Markdown styling, and spinner |
| `-json` | `false` | Output structured JSON (`CLIJSONResult`) for CI / Unix pipelines |
| `-stream-json` | `false` | Output real-time NDJSON event stream (requires `-p` or piped stdin) |
| `-attach` | `""` | Pre-attach files or images (repeatable or comma-separated) |
| `-resume` | `false` | Automatically resume the most recent non-empty persisted session |
| `-session` | `""` | Resume a specific session ID (takes precedence over `-resume`) |
| `-timeout` | `10m` | Single-turn inference timeout (Go duration, e.g. `5m`, `30m`) |
| `-init` | `false` | Run interactive init wizard (`~/.flintway/.env` & `.flintway/verify.json`) and exit |
| `-master` | `false` | Enable Master Mode (immediate barge-in preemption while running) |
| `-completion` | `""` | Print shell completion script (`bash` \| `zsh` \| `fish` \| `pwsh`) |
| `-no-memory` | `false` | Disable session persistence |
| `-no-rag` | `false` | Disable local RAG knowledge base |
| `-no-mcp` | `false` | Disable MCP external tools |
| `-no-multi` | `false` | Disable multi-agent orchestration |
| `-no-shell` | `false` | Disable system shell tool |
| `-version` | `false` | Print version and exit |

### Selected Slash Commands

- `/mode [readonly|ask|fast|auto]` — Inspect or switch permission mode
- `/session <list|new|switch|rename|delete|id>` — Manage persisted sessions
- `/dryrun <get|set|list|commit|discard|verify>` — Stage writes, inspect diffs, and commit with `.flintway/verify.json` rollback
- `/checkpoint <save|list|restore|branch|diff>` — Time-travel checkpoints and session branching
- `/replay <list|run|compare>` — Counterfactual trace replay and A/B diffing
- `/audit [n|replay]` — View redacted security audit logs or replay policy decisions

Full reference: [docs/CLI.md](docs/CLI.md).

</details>

---

## Verification

```bash
go vet ./...
go build ./...
go test ./... -count=1
```

## Roadmap

- [x] Pure Go REPL (`readline`) with `/` subcommand & dynamic `@file` completion, multiline input (`\` / `"""`), `!cmd` local shell, and `@file` context auto-injection
- [x] Streaming Markdown styling, single-line TTY spinner, dynamic status prompt, and per-turn token/duration summary
- [x] Unified interactive approval input channel, Master Mode (`/master`, `/preempt`), and `-p` / `stdin` / `-json` / `-stream-json` NDJSON CI automation
- [x] 60+ slash commands covering dry-run, checkpoints, `/replay compare` A/B table, `/copy`, `/export`, `/clear`, and `/init`
- [x] Shell autocompletion scripts (`-completion bash|zsh|fish|pwsh`), `-attach`, `-session`, `-timeout`, and `-init` project wizard

## Contributing

Issues and Pull Requests are welcome! Please run `go test ./... -count=1` before submitting.

## License

Licensed under the [MIT License](LICENSE).

## Star History

<a href="https://star-history.com/#flint-way/cli&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=flint-way/cli&type=Date&theme=dark" />
    <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=flint-way/cli&type=Date" />
    <img alt="Star History Chart" src="https://api.star-history.com/svg?repos=flint-way/cli&type=Date" />
  </picture>
</a>
