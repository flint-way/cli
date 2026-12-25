<p align="center">
  <img src="docs/brand.svg" width="64" height="64" alt="Flintway Logo" />
</p>

<h1 align="center">Flintway CLI</h1>

<p align="center">
  <strong>Pure Go terminal REPL & single-shot CLI for Flintway — zero HTTP or frontend dependencies.</strong>
</p>

---

## Flintway Ecosystem

| Repository | Role | Link |
| :--- | :--- | :--- |
| **`flint-way/core`** | Pure Go agent kernel & SDK | [github.com/flint-way/core](https://github.com/flint-way/core) |
| **`flint-way/cli`** | Standalone terminal REPL & CLI (this repo) | [github.com/flint-way/cli](https://github.com/flint-way/cli) |
| **`flint-way/web`** | Sandboxed Web workspace & REST/SSE server | [github.com/flint-way/web](https://github.com/flint-way/web) |
| **`flint-way/app`** | Native Wails v3 desktop application | [github.com/flint-way/app](https://github.com/flint-way/app) |

---

## Features

- **Pure Terminal Architecture**: Connects directly to [`github.com/flint-way/core`](https://github.com/flint-way/core) via `EventBus` and `InteractionHandler`, with zero HTTP server or browser UI bloat.
- **Full Developer Host Capabilities**: Unrestricted workspace/host filesystem access, system shell execution, background tasks, `git` & system inspection, clipboard/open-target tools, and `hooks.json` lifecycle hooks.
- **Interactive L1 / L2 Terminal Approval**: Inline `[y]` allow once, `[a]` remember for session, `[f]` fast-allow non-critical in `fast` mode, and `[N]` deny (`L2` critical actions never allow remember).
- **60+ Slash Commands & Single-Shot Mode**: Manage sessions, checkpoints, dry-run staging, replay/compare, models, MCP, RAG, and skills directly in the `flintway>` REPL, or run `-p "..."` in CI/scripts.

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

# 3. Single-shot non-interactive run
go run ./cmd/flintway -p "Inspect this repository and summarize key modules" -mode auto

# 4. Build standalone binary
go build -ldflags "-X main.version=v1.0.0" -o flintway ./cmd/flintway
./flintway -version
```

## Flags

| Flag | Default | Description |
| :--- | :--- | :--- |
| `-workdir` | `.` | Target workspace directory |
| `-p` | `""` | Single-shot prompt (runs and exits) |
| `-mode` | `""` | Initial permission mode (`readonly` \| `ask` \| `fast` \| `auto`) |
| `-model` | `""` | Override active model |
| `-plain` | `false` | Disable ANSI colors and styling |
| `-no-memory` | `false` | Disable session persistence |
| `-no-rag` | `false` | Disable RAG knowledge base |
| `-no-mcp` | `false` | Disable MCP external tools |
| `-no-multi` | `false` | Disable multi-agent orchestration |
| `-no-shell` | `false` | Disable shell execution tool |
| `-version` | `false` | Print version and exit |

Full slash-command reference: [docs/CLI.md](docs/CLI.md).

## Verification

```bash
go vet ./...
go build ./...
go test ./... -count=1
```