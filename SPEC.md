# Medula — Specification

## Purpose

Medula is a **persistent session queue** for AI assistants. It keeps your Mac awake during work sessions, stores prompts from any assistant (Codex, Claude Code, Claude Desktop, Open Code) in a Bolt DB-backed queue, and hands them out one at a time on demand.

## Design Philosophy

Medula is a tool **for AI assistants**, not an AI client. It never calls a model, never stores an API key, and never talks to a provider.

```
User types prompt → hits hotkey
  → Medula runs: medula capture --clear
  → Medula stores in Bolt DB, returns QID

Worker is free → pulls next task
  → claims the next ready queued session for its app
  → injects the prompt into the desktop assistant

Desktop assistant responds → Medula records outcome
  → completed when a response is visible
  → needs input when the app asks for clarification
  → rate limited or retryable when output indicates waiting
```

### Key Principles
- **No API keys** — Medula never touches credentials. The assistant owns its keys.
- **No model providers** — Medula doesn't know what model runs the task. The app tag is the assistant name (`codex`, `claude-desktop`, `open-code`), not a model provider.
- **1:1 QID → Session** — Every QID maps to exactly one prompt. No multiple tasks per ID.
- **No active duplicates** — The same prompt is not enqueued twice for the same app while an existing session is pending, claimed, waiting for input, or rate-limited.
- **Persist on crash** — Bolt DB at `~/.config/medula/medula.db`. Survives reboot. `medula recover` resets orphaned sessions.

## Session Lifecycle

```
  ┌─────────┐
  │ pending │ ◄────────────────────────────┐
  └────┬────┘                              │
       │ worker claim                      │ retry/backoff expiry
       ▼                                   │ (exponential backoff)
  ┌─────────┐                              │
  │ claimed │                              │
  └────┬────┘                              │
       │                                   │
       ├── worker complete ───► ┌──────────┐
       │                         │completed │
       │                         └──────────┘
       │
       └── worker fail ─────────► ┌───────┐
                                │ failed │
                                └───────┘
                                     │ retry (with backoff)
                                     └────────────────────────────┘
```

### Exponential Backoff

When a retry is scheduled, Medula waits before offering the session again:

| Retry # | Delay  | Cumulative |
|---------|--------|------------|
| 1       | 5 min  | 5 min      |
| 2       | 15 min | 20 min     |
| 3       | 45 min | 65 min     |
| 4       | 135 min| 200 min    |
| 5       | 405 min| ~10 hrs    |

Workers skip sessions still in backoff.

When a desktop worker can read a visible rate-limit reset message, Medula should prefer that reset time over blind exponential probing and temporarily skip other work for the same app. Without the optional proxy, this is driven by UI text captured from the desktop app after prompt injection; when the just-sent prompt is visible, Medula inspects the text after that prompt first.

## Commands

### Main Flow

| Command | Description |
|---------|-------------|
| `medula setup` | Install capture/hotkey helpers |
| `medula start` | Start daemon (keeper + health monitor); offers setup if capture/hotkey permissions are missing |
| `medula start --watch` | Start daemon and keep a live terminal dashboard open |
| `medula stop` | Stop daemon, release wake lock |
| `medula status` | Show daemon status and system health |
| `medula watch` | Show a live queue dashboard for an already-running daemon |
| `medula capture --clear` | Capture and clear the source input after queueing |
| `medula queue` | Show queued work |
| `medula queue show <qid>` | Show session details |

### Maintenance

| Command | Description |
|---------|-------------|
| `medula recover` | Reset orphaned `claimed` → `pending` after crash |
| `medula clean` | Wipe all sessions from the queue |
| `medula version` | Print version |

### Advanced Commands

| Command | Description |
|---------|-------------|
| `medula service install` | Install Medula as a user launchd service |
| `medula service start` | Start the installed launchd service |
| `medula service stop` | Stop the launchd service |
| `medula service status` | Show launchd service status |
| `medula service uninstall` | Remove the launchd service |
| `medula session ...` | Low-level queue operations for scripts/debugging |
| `medula worker ...` | Low-level desktop worker controls |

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

- `app` — default assistant name used when capture or low-level session creation has no explicit app

## Persistence

Bolt DB at `~/.config/medula/medula.db`. Tasks survive process kills and system reboots.

## Architecture

```
┌──────────────────────────────────────────┐
│              AI Assistant                  │
│  (Codex / Claude Code / Claude Desktop)   │
│  ┌──────────────────────────────────────┐ │
│  │  • Receives prompts from worker      │ │
│  │  • Runs AI work (owns API keys)      │ │
│  │  • Shows response in its UI          │ │
│  └──────────────────────────────────────┘ │
└──────────────────┬───────────────────────┘
                   │ medula capture / worker claim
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
- [ ] `medula start` launches the daemon and owned `caffeinate` process
- [ ] `medula start` skips setup when capture/hotkey permissions are ready
- [ ] `medula start` offers one-time setup when capture/hotkey permissions are missing in an interactive terminal
- [ ] `medula start --watch` shows live queue counts and pending messages until Ctrl+C
- [ ] `medula stop` stops the daemon, releases the owned wake lock, and leaves unrelated `caffeinate` processes alone
- [ ] `medula status` shows CPU, Memory, Disk, Uptime
- [ ] `medula status` warns when Mem > 90%, CPU > 90%, Disk > 90%

### P0 — Queue
- [ ] `medula capture --clear` captures the frontmost prompt, queues it, and clears the source input
- [ ] Captured sessions receive a 6-char QID
- [ ] Captured sessions are tagged with the detected or configured app
- [ ] Duplicate active prompts for the same app return the existing QID instead of creating another session
- [ ] Capture restores the clipboard only if Medula still owns the clipboard content
- [ ] Workers claim the oldest pending session for their app
- [ ] Workers skip sessions in backoff or app-level rate-limit windows
- [ ] Completed work is marked `completed`
- [ ] Failed work is marked `failed` or scheduled for retry
- [ ] `medula queue` shows queued work with status
- [ ] `medula queue show <qid>` shows full details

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
package.json         Local npm link shim for developer installs
bin/medula           npm-linked wrapper that builds/runs the Go CLI
cmd/
  root.go            Root cobra command
  start.go           Daemon: keeper + health monitor
  stop.go            Kill daemon
  recover.go         Reset orphaned sessions
  clean.go           Wipe all sessions
  session.go         Session subcommands
  config.go          Config subcommands
  status.go          Status + health
  service.go         launchd service management
  version.go         Version
pkg/
  config/            JSON config (~/.config/medula/config.json)
  session/           Bolt DB session store + operations
  keeper/            macOS caffeinate manager
  health/            CPU/Memory/Disk checks
  service/           launchd plist + service lifecycle helpers
SPEC.md              Knowledge Base (this file)
AGENTS.md            Agent rules
README.md            User-facing docs
```
