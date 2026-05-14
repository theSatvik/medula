# Medula Usage Guide

## What Medula Does

Medula is a **session queue** for AI assistants. Think of it as a to-do list that your AI assistant reads from and writes to. It keeps your Mac awake while sessions are active and never goes near API keys.

---

## Quick Start

```bash
# Build
go build -o medula .

# Check everything works
./medula version
./medula status

# Set your default assistant
./medula config set app codex

# Start the daemon (keeps Mac awake, monitors health)
./medula start

# Create a session
./medula session create "refactor the authentication module"

# In another terminal — simulate the assistant pulling work
./medula session next

# Complete the session
./medula session complete <qid> --result "Done: refactored auth"

# Stop the daemon
./medula stop
```

---

## Integration Patterns

### Pattern 1: Codex / Claude Code (Terminal)

```
User writes prompt in Codex → hits hotkey
  → Codex runs:  medula session create "refactor auth" --app codex
  → Medula returns: abc123

Codex finishes current work → pulls next task
  → Codex runs:  medula session next --app codex
  → Medula returns: abc123    refactor auth

Codex completes the task
  → Codex runs:  medula session complete abc123 --result "done"
```

**What the user does:** Writes prompts, hits hotkey.
**What the assistant does:** Pulls from queue, does AI work, reports back.
**Medula:** Persists everything, keeps Mac awake.

### Pattern 2: Claude Desktop (Long Session)

```
User: "I'm going to bed, queue up tomorrow's tasks"
  → Claude runs:
    medula session create "review PR #42" --app claude-desktop
    medula session create "write tests for billing" --app claude-desktop
    medula session create "update API docs" --app claude-desktop
    medula start

Next morning — Claude Desktop starts, pulls work:
  → medula session next --app claude-desktop
```

### Pattern 3: Multiple Assistants, Same Queue

```bash
# Codex queues some work
medula session create "fix login bug" --app codex

# Claude Desktop queues other work
medula session create "design new dashboard" --app claude-desktop

# Each assistant pulls only its own work
medula session next --app codex           # returns only codex tasks
medula session next --app claude-desktop  # returns only claude-desktop tasks
```

---

## Adding Sessions

```bash
# Basic — uses default app from config
medula session create "refactor the auth module"

# With app tag
medula session create "design new landing page" --app claude-desktop

# The command returns a 6-character QID like "a3f8c2"
# Save this QID — you'll need it to report results
```

The prompt can be anything: a question, a code task, a research topic, instructions for the assistant.

### Piping From Stdin (No Argument)

When no argument is given, `create` reads from stdin:

```bash
echo "refactor the auth module" | medula session create
cat prompt.txt | medula session create      # from a file
pbpaste | medula session create             # from clipboard
```

This is the injection pattern:

```
User types prompt in Codex → hits hotkey
  → Codex runs:  echo "refactor auth" | medula session create
  → Medula stores in Bolt DB → returns QID
```

The hotkey can be bound to any tool that captures text and pipes it — macOS Automator,
Raycast, Alfred, Hammerspoon, or even a simple shell alias:

```bash
# Add to ~/.zshrc:
alias mq='medula session create'
alias mqp='pbpaste | medula session create'
```

Then just `mqp` to queue whatever's in your clipboard.

### Capture From Any App (Hotkey)

`medula capture` grabs whatever text you have selected in the **active application** and queues it:

```bash
# Select text anywhere → run:
medula capture
# ✓ queued a3f8c2 (47 chars)
```

It works by using AppleScript to copy the selection, then reading the clipboard. No argument needed — just select text and run.

**Install as a macOS Service to bind a hotkey:**

```bash
# One-time setup:
medula setup
```

That's it. It will:
1. Create config
2. Install the macOS Service
3. Bind `⌥⇧M` (Option+Shift+M) as the hotkey
4. Request Accessibility permissions if needed

If the auto-binding doesn't work on your macOS version, it opens System Settings for you. The setting is under:
**Services → Text → Queue in Medula**

Now anywhere on macOS — Codex, browser, Notes, terminal — select text and hit your hotkey. It queues instantly.

**The Wispr Flow loop:**

```
Voice type in Codex (Wispr Flow) → select the text → hit ⌥⇧M
  → medula capture fires
  → text gets stored in Bolt DB as a pending session
  → QID printed as notification

Assistant finishes current work → runs medula session next
  → pulls your voice-typed prompt
  → does the AI work
  → reports back via medula session complete
```

---

## Pulling Sessions

```bash
# Get the next pending session (any app)
medula session next

# Get the next pending session for a specific app
medula session next --app codex

# If there are no pending sessions, nothing is returned (exit 0)
```

What the assistant gets back:

```
a3f8c2    codex    refactor the auth module
```

Tab-separated: `QID`, `app`, `prompt`. Easy to parse in any shell script.

When a session is pulled, Medula marks it as **claimed**. Only pending sessions can be claimed. A claimed session cannot be pulled again by another assistant.

---

## Reporting Results

```bash
# Success
medula session complete a3f8c2 --result "refactored auth module, all tests passing"

# Failure
medula session fail a3f8c2 --error "rate limited by GitHub API"

# Retry (with exponential backoff)
medula session retry a3f8c2
# Session goes back to pending but won't be returned by `next` until backoff expires
```

Only **claimed** sessions can be completed, failed, or retried.

---

## Exponential Backoff

When `retry` is called, Medula waits longer each time before offering the session again:

| Retry | Delay   | When `next` returns it again |
|-------|---------|------------------------------|
| 1     | 5 min   | After 5 minutes              |
| 2     | 15 min  | After 20 minutes             |
| 3     | 45 min  | After 1 hour 5 minutes       |
| 4     | 135 min | After 3 hours 20 minutes     |
| 5     | 405 min | After ~10 hours              |

`session next` skips sessions that are still in their backoff window.

---

## Viewing Sessions

```bash
# List all sessions
medula session list

# Filter by app
medula session list --app codex

# Filter by status
medula session list --status pending
medula session list --status claimed
medula session list --status completed
medula session list --status failed

# Show full details of one session
medula session show a3f8c2
```

`list` output format (tab-separated):

```
a3f8c2    pending    codex    refactor the auth module
b4d9e3    completed  codex    write unit tests
c5f0a4    backoff    codex    deploy to production
```

The `backoff` status means the session is pending but currently in its retry delay window.

`show` output format:

```
QID:      a3f8c2
Prompt:   refactor the auth module
App:      codex
Status:   completed
Created:  2026-05-14 00:47:45
Claimed:  2026-05-14 00:47:45
Done:     2026-05-14 00:47:48
Result:   refactored auth module, all tests passing
Retries:  1
```

---

## Lifecycle Commands

```bash
medula start     # Start daemon

medula stop      # Stop daemon (also kills caffeinate)
                 # Sessions are NOT deleted — they persist in Bolt DB

medula recover   # After a crash: resets any "claimed" sessions back to "pending"
                 # This prevents orphaned sessions that no assistant will ever complete

medula clean     # Wipe ALL sessions from the queue
                 # Use with caution — this is permanent
```

### Start Daemon

```
$ medula start
  • Keeper active (system will stay awake)
  • App: codex
  • Sessions in queue: 3

✓ Medula running. Press Ctrl+C to stop.
```

The daemon keeps your Mac awake (`caffeinate -dimsu`), prints a health check every 60 seconds, and responds to Ctrl+C to shut down gracefully.

### Recover After Crash

If your laptop crashes or Medula is killed abruptly:

```bash
medula recover
# ✓ Recovered 2 orphaned session(s)
```

This finds any sessions that were `claimed` (an assistant pulled them but never reported back) and resets them to `pending` so another assistant can pick them up.

---

## Configuration

```bash
# Show current config
medula config show
# Config:  /Users/you/.config/medula/config.json
# App:     codex

# Set default app
medula config set app claude-desktop

# Set back to codex
medula config set app codex
```

Config file (`~/.config/medula/config.json`):

```json
{
  "app": "codex"
}
```

The `app` field is the default assistant name used when `--app` is not passed to `session create`.

---

## System Health

```bash
medula status
```

Output:

```
── Medula Status ──
  Daemon:  ✓ running        # medula start is active
  Keeper:  ✓ active         # caffeinate is running

── System Health ──
  CPU:     12.3%
  Memory:  65.1%
  Disk:    42.0%
  Uptime:  3d 14h 22m
  Status:  ✓ healthy
```

Thresholds (configurable in `pkg/health/health.go`):
- CPU > 90% → warning
- Memory > 90% → warning
- Disk > 90% → warning

---

## Full Reference

### `medula session create`

```
Usage:
  medula session create <prompt> [flags]

Flags:
  -a, --app string   Assistant app name (defaults to config)

Returns: 6-character QID
```

### `medula session next`

```
Usage:
  medula session next [flags]

Flags:
  -a, --app string   Filter by app

Returns: QID \t app \t prompt
         (nothing if queue empty)
```

### `medula session complete`

```
Usage:
  medula session complete <qid> [flags]

Flags:
  -r, --result string   Completion result
```

### `medula session fail`

```
Usage:
  medula session fail <qid> [flags]

Flags:
  -e, --error string   Error message
```

### `medula session retry`

```
Usage:
  medula session retry <qid>
```

### `medula session list`

```
Usage:
  medula session list [flags]

Flags:
  -a, --app string       Filter by app
  -s, --status string    Filter by status (pending, claimed, completed, failed)

Returns: tab-separated rows
```

### `medula session show`

```
Usage:
  medula session show <qid>
```

### `medula config`

```
Usage:
  medula config show
  medula config set <key> <value>

Keys:
  app    Default assistant name
```

---

## Common Workflows

### Daily Coding Session

```bash
# 1. Start the session
medula start

# 2. Queue tasks as they come up
medula session create "investigate CI failure"
medula session create "review PR #42"

# 3. Assistant pulls and completes each one
medula session next
medula session complete <qid> --result "found the issue: missing env var"

# 4. End of day
medula stop
```

### Handling Rate Limits

```bash
# Assistant hits a rate limit:
medula session fail <qid> --error "429 rate limited"

# Queue it for retry
medula session retry <qid>

# Medula will hold it for 5 minutes, then 15, then 45...
# The assistant can keep pulling other work in the meantime
# 'session next' automatically skips sessions in backoff
```

### After a Crash

```bash
# Laptop rebooted. Medula was killed.
medula recover
# ✓ Recovered 3 orphaned session(s)

medula start
# Daemon starts, sessions are still in the queue
```

### Multiple Assistants, Same Machine

```bash
# Codex user queues work:
medula session create "fix memory leak in cache layer" --app codex

# Claude Desktop user queues work:
medula session create "write API documentation" --app claude-desktop

# Each assistant filters its own:
medula session next --app codex           # only codex tasks
medula session next --app claude-desktop  # only claude-desktop tasks
```

---

## File Locations

| File | Purpose |
|------|---------|
| `~/.config/medula/config.json` | Configuration (JSON) |
| `~/.config/medula/medula.db` | Session database (Bolt DB) |
| `~/Library/Services/Medula Capture.workflow` | macOS Service for hotkey capture |

Delete `medula.db` to wipe all sessions. Delete `config.json` to reset config.
Remove `~/Library/Services/Medula Capture.workflow` to uninstall the hotkey service.
