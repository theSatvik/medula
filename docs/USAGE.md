# Medula Usage Guide

## Quick Start

```bash
npm link                  # one-time: expose medula on your PATH
medula setup              # one-time: install capture helper + hotkey
medula start --watch      # daemon + live queue dashboard
# Type in any app → press ⌘⌥M → auto-queued
medula watch              # reopen the dashboard later
medula stop               # when done
```

`medula start` checks the capture service, hotkey, and Accessibility permission. If any of them are missing in an interactive terminal, it offers to run setup first; if everything is ready, it skips setup.
`medula start --watch` keeps a live dashboard open with total counts, pending messages, active work, and rate-limit waits. Press Ctrl+C to leave the dashboard; the daemon keeps running.

## The Flow

```
Type in Codex → press ⌘⌥M → queued → worker injects → AI responds → next
```

1. **Type a prompt** in your AI app (Codex, Claude Desktop, etc.)
2. **Press ⌘⌥M** — Medula captures it and adds to the queue
3. **Worker picks it up** — injects into the app, waits for response, marks complete
4. **Next prompt** — worker moves to the next in queue

Pressing the hotkey twice on the same prompt does not create duplicate active work for the same app; Medula reuses the existing QID.
Medula uses the macOS clipboard briefly for capture/injection and restores it only if no other app has changed it meanwhile.

No manual commands needed after setup. Just type and hotkey.

## Commands

### Lifecycle

| Command | What it does |
|---------|-------------|
| `medula start` | Daemon: keeps Mac awake + workers process queue |
| `medula start --watch` | Start daemon and show a live terminal dashboard |
| `medula start -R 30s -C 10s` | Custom response wait (30s) and cooldown (10s) |
| `medula start --proxy 8443` | Also start MITM proxy for rate-limit headers |
| `medula stop` | Stop daemon, release wake lock |
| `medula setup` | Install capture helper, hotkey, and permissions |
| `medula recover` | Reset orphaned sessions after a crash |
| `medula clean` | Wipe all sessions |
| `medula status` | Show daemon + health |
| `medula doctor` | Run diagnostics |
| `medula watch` | Reopen the live queue dashboard |
| `medula version` | Print version |

### Queue

| Command | What it does |
|---------|-------------|
| `medula queue` | List queued work |
| `medula queue show <qid>` | Show full session details |

### Config

| Command | What it does |
|---------|-------------|
| `medula config show` | Show config path, DB path, and default app |
| `medula config set app <name>` | Set the default app used by captured sessions |

### Capture

| Command | What it does |
|---------|-------------|
| `medula capture` | Grab text from current app and queue it |
| `medula capture --clear` | Queue the text, then clear the source input |
| Press **⌘⌥M** | Same as `medula capture --clear` after setup |

## How It Works

### Worker Flow

1. Pick next pending session from queue
2. Inject prompt into the target app (clipboard paste + Return)
3. Wait for response time (default 30s, configurable with `-R`)
4. Check if conversation grew (Cmd+A + Cmd+C)
5. If yes → mark complete, wait cooldown, process next
6. If rate-limited text is visible, store the reset time and retry when it expires

### Rate Limiting

When rate limited:
- The worker copies the visible conversation text from the app after it sends a prompt
- If the just-sent prompt is visible in that text, it checks the text after that prompt first
- It looks for reset text like `try again in 12 minutes`, `resets at 7:50 PM`, or `try again at 3pm`
- If reset text is found, Medula waits until that time before sending more work to that app
- If no reset text is found, the session falls back to a short retry delay
- If no rate-limit text is visible at all, the worker treats it as a normal no-response retry and uses exponential backoff
- Sessions show `↻ backoff` in the queue
- `medula queue show <qid>` and `medula watch` show whether the wait came from UI rate-limit text or fallback backoff
- When the wait expires, the worker automatically retries

For precise timing, use the optional proxy:
```bash
medula start --proxy 8443
# Configure AI app to use HTTPS_PROXY=http://127.0.0.1:8443
# Proxy intercepts API headers for exact reset time
```

### Prompt Prefix

Worker prompts are wrapped by default so desktop AI apps are nudged to proceed without asking avoidable clarifying questions. To customize it:

```bash
medula start -P "Make reasonable decisions and proceed.\n\n"
```

Disable wrapping with:

```bash
medula start -P ''
```

## Setup

```bash
medula setup
```

This does:
1. Installs the Medula Capture macOS Service
2. Binds **⌘⌥M** as the global hotkey (via skhd)
3. Requests Accessibility permission if needed
4. Generates MITM CA cert (for optional proxy)

Login service management is available for contributors and advanced users:

```bash
medula service install
medula service start
```

### Hotkey

The hotkey **⌘⌥M** (Cmd+Option+M) is managed by skhd, a lightweight hotkey daemon. It runs persistently (survives reboot) via launchd.

To change the hotkey, edit `~/.skhdrc`:
```
cmd + alt - m : /path/to/medula capture --clear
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
| `~/.config/medula/config.json` | Configuration, including default app |
| `~/.config/medula/medula-ca.pem` | CA cert for MITM proxy |
| `~/.config/medula/medula.log` | Daemon logs |
| `~/.skhdrc` | Hotkey configuration |
| `~/Library/Services/Medula Capture.workflow` | macOS Service (fallback) |
