<div align="center">
  <img src="docs/hero.svg" alt="flintway" width="100%" />

  <p>
    <strong>A local-first terminal engineering agent in a single Go binary.</strong>
  </p>

  <p>
    <strong>English</strong> · <a href="README.zh-CN.md">简体中文</a> · <a href="docs/CLI.md">CLI Reference</a>
  </p>

  <br />
  <img src="docs/demo.gif" alt="flintway terminal demo" width="860" />
</div>

## Quick Start

Requires Go 1.27+.

```bash
go install ./cmd/flintway
flintway -init
flintway
```

Single-shot, Unix pipes, and CI automation:

```bash
git diff | flintway -p "Review this diff for regressions" -mode readonly -json
flintway -p "Fix failing tests in ./internal/auth" -mode auto -stream-json
flintway -p "Explain this screenshot" -attach error.png
```

## Master Mode: Real-Time Preemption

Enable `-master` or `/master on` to **interrupt an active run the moment you type a new instruction** and pivot immediately—no waiting for long tool loops to finish. You can also cut in once with `/preempt <msg>` or queue follow-up prompts via `/queue`.

<div align="center">
  <img src="docs/master-demo.gif" alt="flintway master mode real-time preemption demo" width="860" />
</div>

## Capabilities

| Capability | Details |
| :--- | :--- |
| **Dry-Run & Atomic Rollback** | Stage edits with `/dryrun` and inspect colored diffs; `/dryrun commit` runs `.flintway/verify.json` and **atomically rolls back all files on failure**. Pair with `/undo`, `/ckpt` branching, and `/rewind`. |
| **Isolated Replay & A/B Compare** | Re-run past traces unattended in an isolated `git worktree` via `/replay compare --worktree` to compare models or prompts—with divergence points, file diffs, `Δsteps / Δtokens / Δcost`, and similarity scores. |
| **L2 Hard Guardrails** | Four modes (`readonly`, `ask`, `fast`, `auto`). L1 actions support once, scoped session allowlist, or `fast` approval; **L2 critical actions always require explicit `[y]/[N]` and can never be remembered**, even in `auto` mode. |
| **Zero-Token Shell & Terminal UX** | Run `!cmd` in your local shell with zero tokens and `@path` to auto-inject files or images. Includes `\` / `"""` multiline input, persistent history, live ANSI Markdown, TTY spinner, and completions for `bash` / `zsh` / `fish` / `pwsh`. |
| **Unix / CI & Extensible Toolchain** | Native `stdin` piping, `-attach`, `-json` / `-stream-json` (NDJSON), and standard exit codes (`0` / `1` / `2` / `130`), plus `/plan`, `/lessons`, `/rag`, `/skills`, `/mcp`, 7-stage `hooks.json`, and `/multiagent`. |

## Common Commands

| Command / Syntax | Description |
| :--- | :--- |
| `/master` `/preempt` `/queue` | Toggle Master Mode, preempt active run immediately, or queue messages |
| `!cmd` / `@path` | Run local shell with zero tokens / auto-inject file content or image attachment |
| `/dryrun` `/undo` `/diff` | Dry-run sandbox, verify-and-commit with atomic rollback, undo, Git diff |
| `/mode` `/whitelist` `/audit` | Permission modes (`readonly` / `ask` / `fast` / `auto`), allowlist, redacted audit log |
| `/session` `/ckpt` `/rewind` | Multi-session persistence (`-resume`), checkpoint branching, turn rewind |
| `/model` `/replay` | Model endpoint management, health checks, isolated `worktree` A/B replay |
| `/plan` `/steps` `/tasks` | Plan approval, task checklist, and background process management |
| `/mcp` `/rag` `/skills` `/lessons` | Connect MCP servers, local RAG, skills registry, and cross-session lessons |

See the [Full CLI Reference](docs/CLI.md) for all flags, slash commands, and exit codes.

## Privacy & Security

Runs entirely on your machine and connects directly to your configured model endpoint with no telemetry relay. Sessions, audit logs, and `.env` stay under `~/.flintway/`.

## Development

```bash
go vet ./...
go build ./...
go test ./... -count=1
```

## License

[MIT](LICENSE)
