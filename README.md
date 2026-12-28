<div align="center">
  <img src="docs/hero.svg" alt="flintway" width="100%" />

  <p>
    <strong>Your terminal agent went off track — now you just wait? flintway lets you interrupt anytime, ask first, and roll back when it breaks things.</strong>
  </p>

  <p>
    <strong>English</strong> · <a href="README.zh-CN.md">简体中文</a> · <a href="https://github.com/flint-way/core">core kernel</a> · <a href="docs/CLI.md">Full manual</a>
  </p>

  <br />
  <img src="docs/demo.gif" alt="flintway terminal demo" width="860" />
</div>

flintway is the terminal front-end of flint-way: a single Go binary, fully local, with the [core kernel](https://github.com/flint-way/core) imported in-process and talking directly to your configured model endpoints (native OpenAI / Anthropic / Gemini). No relay, no telemetry. Built for engineering work: reading code, editing files, running commands, reviewing diffs — all in your terminal and workspace.

## Sound familiar?

- The agent drifts halfway through and you either wait it out or Ctrl+C and start over
- It starts building before your requirements are clear, and delivers the wrong thing
- You let it edit files with your fingers crossed, unsure how to undo the damage
- Dangerous commands either run unchecked or everything needs approval — no middle ground
- You want it in CI or a script, but the output is unparseable terminal text

## What it does

### ❓ Ask first, build second

`/interview <goal>` starts a guided requirement interview: your vague goal is decomposed into key decision points, then asked one at a time — why it matters, plain-language term explanations, numbered options, free-form answers, and a "just do it" escape hatch. It ends with a requirement sheet and an implementation plan (scope, steps, tradeoffs, acceptance) that only runs after you confirm. Or start straight into it: `flintway -interview "add caching to this project"`.

### 🖐️ Interrupt and redirect anytime

In master mode (`-master` or `/master on`), type a new instruction while it's reading files, editing code, or running tools and it stops at a safe point and turns — no waiting for the turn to finish. `/preempt <msg>` forces a one-off cut-in; `/queue` lines up follow-ups.

<div align="center">
  <img src="docs/master-demo.gif" alt="flintway master-mode preemption demo" width="860" />
</div>

### 🛡️ Safe to let it act

Four permission modes (`readonly / ask / fast / auto`) with tiered risk approval: L1 can be approved once, remembered per scope, or waved through in fast mode; L2 critical operations still demand per-action confirmation even in `auto`, and can never be remembered. `/dryrun` stages changes for a colored diff preview and runs `.flintway/verify.json` on commit, rolling back atomically on any failure. `/undo`, `/ckpt`, and `/rewind` get you back anytime.

### 🔁 Replay before you switch strategy

`/replay compare --worktree` replays history in an isolated git worktree and diffs models/prompts by divergence point, file changes, and token/cost delta — validate first, don't experiment on your real workspace.

### ⌨️ Terminal-native comfort

`!cmd` runs local shell at zero token cost, `@path` injects file or image context, plus multiline input, persistent history, live Markdown rendering, and shell completion (bash / zsh / fish / pwsh). Sessions, lesson memory, local RAG, MCP, skills, and multi-agent coordination are built in.

### 🔌 Pipe and CI friendly

stdin pipes, `-p` one-shot runs, `-json` structured results, `-stream-json` NDJSON event streams, and standard exit codes — scripts and CI can consume it directly.

## Quick start

Requires Go 1.27+.

```bash
go install github.com/flint-way/cli/cmd/flintway@latest
flintway -init   # configure model endpoint and workspace verification
flintway
```

```bash
# Interview first, then execute
flintway -interview "add caching to this project"

# One-shot / pipe / CI
git diff | flintway -p "review this change for regression risk" -mode readonly -json
flintway -p "fix the failing tests under ./internal/auth" -mode auto -stream-json
flintway -p "analyze this error screenshot" -attach error.png
```

## Architecture

![Architecture](docs/architecture.svg)

The terminal layer only handles interaction (REPL, interview rendering, approvals, pipe output); all kernel capabilities come from [flint-way/core](https://github.com/flint-way/core): the interview state machine, master preemption, risk sandbox, DurableRun, local memory, and eval/replay. Model protocols and MCP are driven by core's Eino-based generic layer.

## Common commands

| Command | What it does |
| :--- | :--- |
| `/interview <goal>` | Guided requirement interview, plan before execution |
| `/master` `/preempt` `/queue` | Master mode, instant preemption, follow-up queue |
| `!cmd` / `@path` | Zero-token local shell / inject file or image context |
| `/dryrun` `/undo` `/diff` | Staged sandbox with atomic rollback, undo, git diff |
| `/mode` `/whitelist` `/audit` | Permission modes, whitelist, redacted audit log |
| `/session` `/ckpt` `/rewind` | Sessions, checkpoints, conversation rewind |
| `/model` `/replay` | Model switching, isolated replay A/B comparison |
| `/plan` `/steps` `/tasks` | Plan approval, step list, background tasks |
| `/mcp` `/rag` `/skills` `/lessons` | MCP, local RAG, skills, lesson memory |

See the [full manual](docs/CLI.md) for all flags, slash commands, and exit codes.

**For**: engineers working in the terminal, anyone who wants an agent editing code without losing control, people wiring agents into scripts/CI, and beginners whose requirements start out fuzzy.

**Not for**: people who want a GUI (see [web](https://github.com/flint-way/web) / the desktop app), or background push after the terminal closes — cli deliberately has no notifications or proactive wake-up; that's the desktop app's job.

## Privacy & safety

Fully local, direct to your configured endpoints, no relay or telemetry. Session history, audit logs, and `.env` live in `~/.flintway/`.

## TODO

- [ ] Persist interview sessions so an interrupted interview can resume (core snapshots exist; cli wiring pending)
- [ ] Humanize approval prompts to match web (no raw JSON by default)
- [ ] Ship prebuilt binaries so Go isn't required to install

## Development

```bash
go vet ./...
go build ./...
go test ./... -count=1
```

## License

[MIT](LICENSE)
