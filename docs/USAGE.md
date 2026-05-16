# Medula Usage Guide

## Quick Start

```bash
medula setup              # one-time: install service + hotkey
medula start              # daemon: keeps Mac awake + processes queue
# Type in any app → press ⌘⌥M → auto-queued
medula queue list         # see what's queued
medula stop               # when done
```

## The Flow

```
Type in Codex → press ⌘⌥M → queued → worker injects → AI responds → next
```

1. **Type a prompt** in your AI app (Codex, Claude Desktop, etc.)
2. **Press ⌘⌥M** — Medula captures it and adds to the queue
3. **Worker picks it up** — injects into the app, waits for response, marks complete
4. **Next prompt** — worker moves to the next in queue

No manual commands needed after setup. Just type and hotkey.

## Commands

### Lifecycle

| Command | What it does |
|---------|-------------|
| `medula start` | Daemon: keeps Mac awake + workers process queue |
| `medula start -R 30s -C 10s` | Custom response wait (30s) and cooldown (10s) |
| `medula start --proxy 8443` | Also start MITM proxy for rate-limit headers |
| `medula stop` | Stop daemon, release wake lock |
| `medula setup` | Install service + hotkey + permissions |
| `medula recover` | Reset orphaned sessions after a crash |
| `medula clean` | Wipe all sessions |
| `medula status` | Show daemon + health |
| `medula doctor` | Run diagnostics |
| `medula version` | Print version |

### Queue

| Command | What it does |
|---------|-------------|
| `medula queue add "prompt"` | Add a session (also reads from stdin) |
| `medula queue next` | Claim next pending session |
| `medula queue done <qid>` | Mark completed |
| `medula queue fail <qid>` | Mark failed |
| `medula queue retry <qid>` | Retry with exponential backoff |
| `medula queue list` | List all sessions |
| `medula queue show <qid>` | Show full session details |

### Capture

| Command | What it does |
|---------|-------------|
| `medula capture` | Grab text from current app and queue it |
| Press **⌘⌥M** | Same as `medula capture` (via skhd hotkey) |

## How It Works

### Worker Flow

1. Pick next pending session from queue
2. Inject prompt into the target app (clipboard paste + Return)
3. Wait for response time (default 30s, configurable with `-R`)
4. Check if conversation grew (Cmd+A + Cmd+C)
5. If yes → mark complete, wait cooldown, process next
6. If no (rate limited) → backoff and retry

### Rate Limiting

When rate limited:
- The worker waits and retries with exponential backoff: 5m → 15m → 45m → 135m
- Sessions show `↻ backoff` in the queue
- The daemon keeps your Mac awake during the entire backoff period
- When backoff expires, the worker automatically retries

For precise timing, use the optional proxy:
```bash
medula start --proxy 8443
# Configure AI app to use HTTPS_PROXY=http://127.0.0.1:8443
# Proxy intercepts API headers for exact reset time
```

### Prompt Wrapping

Every prompt gets prefixed with an instruction to prevent the AI from asking questions:
> *"Make all decisions yourself. Do NOT ask clarifying questions."*

Disable with `medula start -P ''`. Set custom text with `medula start -P "Your prefix. "`.

## Setup

```bash
medula setup
```

This does:
1. Installs Medula Capture macOS Service
2. Binds **⌘⌥M** as the global hotkey (via skhd)
3. Requests Accessibility permission if needed
4. Generates MITM CA cert (for optional proxy)

### Hotkey

The hotkey **⌘⌥M** (Cmd+Option+M) is managed by skhd, a lightweight hotkey daemon. It runs persistently (survives reboot) via launchd.

To change the hotkey, edit `~/.skhdrc`:
```
cmd + alt - m : /path/to/medula capture
```

## Session States

| Icon | Status | Meaning |
|------|--------|---------|
| `○` | pending | Waiting for a worker |
| `◐` | claimed | Worker is processing |
| `✓` | completed | Done |
| `✗` | failed | Failed |
| `↻` | backoff | Rate limited, waiting to retry |
| `?` | needs you | Needs manual input |
| `⏳` | wait | Rate limited (with timing) |

## File Locations

| File | Purpose |
|------|---------|
| `~/.config/medula/medula.db` | Session database (BoltDB) |
| `~/.config/medula/config.json` | Configuration (empty by default) |
| `~/.config/medula/medula-ca.pem` | CA cert for MITM proxy |
| `~/.config/medula/medula.log` | Daemon logs |
| `~/.skhdrc` | Hotkey configuration |
| `~/Library/Services/Medula Capture.workflow` | macOS Service (fallback) |
