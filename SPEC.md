# Medula — Specification

## Purpose

Medula is a **persistent session queue** for AI assistants. It keeps your Mac awake during work sessions, stores prompts from any assistant (Codex, Claude Code, Claude Desktop, Open Code) in a Bolt DB-backed queue, and hands them out one at a time on demand.

## Design Philosophy

Medula is a tool **for AI assistants**, not an AI client. It never calls a model, never stores an API key, and never talks to a provider.

```
User types prompt → hits hotkey
  → Assistant runs: medula session create "prompt" --app codex
  → Medula stores in Bolt DB, returns QID

Assistant is free → pulls next task
  → runs: medula session next --app codex
  → gets: QID + prompt

Assistant does AI work → reports back
  → runs: medula session complete <qid> --result "..."
  → or: medula session fail <qid> --error "..."
  → or: medula session retry <qid>  (exponential backoff)
```

### Key Principles
- **No API keys** — Medula never touches credentials. The assistant owns its keys.
- **No model providers** — Medula doesn't know what model runs the task. The app tag is the assistant name (`codex`, `claude-desktop`, `open-code`), not a model provider.
- **1:1 QID → Session** — Every QID maps to exactly one prompt. No multiple tasks per ID.
- **Persist on crash** — Bolt DB at `~/.config/medula/medula.db`. Survives reboot. `medula recover` resets orphaned sessions.

## Session Lifecycle

```
  ┌─────────┐
  │ pending │ ◄────────────────────────────┐
  └────┬────┘                              │
       │ session next                      │ session retry
       ▼                                   │ (exponential backoff)
  ┌─────────┐                              │
  │ claimed │                              │
  └────┬────┘                              │
       │                                   │
       ├── session complete ───► ┌──────────┐
       │                         │completed │
       │                         └──────────┘
       │
       └── session fail ───────► ┌───────┐
                                │ failed │
                                └───────┘
                                     │ session retry (with backoff)
                                     └────────────────────────────┘
```

### Exponential Backoff

When `session retry <qid>` is called, Medula waits before offering the session again:

| Retry # | Delay  | Cumulative |
|---------|--------|------------|
| 1       | 5 min  | 5 min      |
| 2       | 15 min | 20 min     |
| 3       | 45 min | 65 min     |
| 4       | 135 min| 200 min    |
| 5       | 405 min| ~10 hrs    |

`session next --app codex` skips sessions still in backoff.

## Commands

### Lifecycle

| Command | Description |
|---------|-------------|
| `medula start` | Start daemon (keeper + health monitor) |
| `medula stop` | Stop daemon, release wake lock |
| `medula recover` | Reset orphaned `claimed` → `pending` after crash |
| `medula clean` | Wipe all sessions from the queue |
| `medula status` | Show daemon status and system health |
| `medula version` | Print version |

### Session Management

| Command | Description |
|---------|-------------|
| `medula session create <prompt>` | Create session, returns QID |
| `medula session next` | Claim next pending session |
| `medula session complete <qid>` | Mark completed with result |
| `medula session fail <qid>` | Mark failed with error |
| `medula session retry <qid>` | Schedule retry with exponential backoff |
| `medula session list` | List all sessions (--app, --status filters) |
| `medula session show <qid>` | Show session details |

### Configuration

| Command | Description |
|---------|-------------|
| `medula config show` | Show config |
| `medula config set app <name>` | Set default app name |
| `medula capture` | Capture selected text from any app and queue it |

## Configuration

Single JSON file at `~/.config/medula/config.json`:

```json
{
  "app": "codex"
}
```

- `app` — default assistant name used when `--app` is not passed to `session create`

## Persistence

Bolt DB at `~/.config/medula/medula.db`. Tasks survive process kills and system reboots.

## Architecture

```
┌──────────────────────────────────────────┐
│              AI Assistant                  │
│  (Codex / Claude Code / Claude Desktop)   │
│  ┌──────────────────────────────────────┐ │
│  │  • Creates sessions via CLI          │ │
│  │  • Pulls next pending session        │ │
│  │  • Runs AI work (owns API keys)      │ │
│  │  • Reports result back               │ │
│  └──────────────────────────────────────┘ │
└──────────────────┬───────────────────────┘
                   │ medula session create/next/complete
                   ▼
┌──────────────────────────────────────────┐
│                Medula                      │
│  ┌──────────┐  ┌──────────────────────┐  │
│  │  Keeper  │  │  Session Store        │  │
│  │caffeinate│  │  Bolt DB (persistent) │  │
│  │  -dimsu  │  │  QID → Session (1:1) │  │
│  └──────────┘  │  by_app index         │  │
│                 │  by_status index      │  │
│  ┌──────────┐  │  backoff scheduler    │  │
│  │  Health  │  └──────────────────────┘  │
│  │ CPU/Mem  │                            │
│  │ Disk     │  Config: ~/.config/medula/ │
│  └──────────┘  config.json + medula.db   │
└──────────────────────────────────────────┘
```

## Validation Checklist

### P0 — Lifecycle
- [ ] `medula start` launches caffeinate (verify `pgrep caffeinate`)
- [ ] `medula stop` kills caffeinate, restores normal sleep
- [ ] `medula status` shows CPU, Memory, Disk, Uptime
- [ ] `medula status` warns when Mem > 90%, CPU > 90%, Disk > 90%

### P0 — Sessions
- [ ] `medula session create "prompt"` returns a 6-char QID
- [ ] `medula session create "prompt" --app codex` tags with app
- [ ] `medula session create` without --app uses config's default app
- [ ] `medula session next` claims the oldest pending session
- [ ] `medula session next --app codex` filters by app
- [ ] `medula session next` skips sessions in backoff
- [ ] `medula session complete <qid> --result "..."` marks completed
- [ ] `medula session fail <qid> --error "..."` marks failed
- [ ] `medula session retry <qid>` resets to pending with backoff delay
- [ ] `medula session list` shows all sessions with status
- [ ] `medula session show <qid>` shows full details

### P0 — Persistence
- [ ] Sessions survive process kill + restart
- [ ] Sessions survive system reboot (Bolt DB on disk)
- [ ] `medula recover` resets orphaned claimed → pending
- [ ] `medula clean` wipes all sessions

### P0 — Config
- [ ] `~/.config/medula/config.json` auto-created with defaults
- [ ] `medula config set app codex` updates the file
- [ ] `medula config show` reads and displays

### P0 — Build
- [ ] `go build ./...` passes
- [ ] `go vet ./...` passes

## File Structure

```
main.go              Entry point
cmd/
  root.go            Root cobra command
  start.go           Daemon: keeper + health monitor
  stop.go            Kill daemon
  recover.go         Reset orphaned sessions
  clean.go           Wipe all sessions
  session.go         Session subcommands
  config.go          Config subcommands
  status.go          Status + health
  version.go         Version
pkg/
  config/            JSON config (~/.config/medula/config.json)
  session/           Bolt DB session store + operations
  keeper/            macOS caffeinate manager
  health/            CPU/Memory/Disk checks
SPEC.md              Knowledge Base (this file)
AGENTS.md            Agent rules
README.md            User-facing docs
```
