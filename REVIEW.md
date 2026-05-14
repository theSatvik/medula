# Medula — Requirements vs Implementation Review

This document maps every requirement you gave me to what was actually built, with reasoning for each decision.

---

## 1. Core Concept

| You Said | What I Built | Status |
|----------|-------------|--------|
| CLI tool that keeps Mac open | `medula start` launches `caffeinate -dimsu` | ✓ |
| Task queue | Bolt DB-backed session store at `~/.config/medula/medula.db` | ✓ |
| Queue persists if laptop dies | Bolt DB is a file on disk — survives reboot, crash, anything | ✓ |
| AI tool integration | `medula capture` + Service hotkey — detects frontmost app, queues text | ✓ |
| Queue per AI provider/session/generic | Every session has an `app` tag (codex, claude-desktop, etc.) — `next --app` filters by it. Sessions are 1:1 with QID | ✓ |
| Rate limit handling | `medula session retry <qid>` sets exponential backoff (5m → 15m → 45m → …). `next` skips backed-off sessions | ✓ |
| System health checks | `medula status` shows CPU/Memory/Disk, warns at >90% thresholds | ✓ |
| Verification | `medula doctor` runs full diagnostics | ✓ |

---

## 2. What Was Removed (Iterations)

### Round 1: Removed AI Providers

```
pkg/ai/         — OpenAI/Anthropic/Ollama client code (deleted)
cmd/provider.go — provider add/list/remove commands (deleted)
```

**Why:** You said Medula should never touch API keys. It's a tool FOR assistants, not an AI client. The assistant (Codex, Claude) owns the keys and does the work. Medula just queues.

### Round 2: Removed App Config Default

```
config.go       — `app` field removed (config is now empty JSON)
session.go      — no more fallback to config's default app
```

**Why:** You said a person can have multiple assistants running. A single default app doesn't make sense. Now `medula capture` auto-detects the frontmost app via AppleScript and uses that as the tag. `session create` without `--app` leaves the app field empty.

### Round 3: Removed Daemon DB Lock

```
start.go        — daemon now opens/closes DB per operation
```

**Why:** The old code held Bolt DB open the entire time `medula start` ran. Any other command (`session list`, `session create`) would get a "timeout" error because Bolt only allows one writer at a time. Now each command opens, reads/writes, and closes immediately.

---

## 3. Architecture Decisions

### Why Bolt DB Instead of SQLite

| Factor | Bolt DB | SQLite |
|--------|---------|--------|
| Dependencies | Pure Go (no CGO) | Needs CGO or `modernc.org/sqlite` |
| File format | Single `.db` file | Single `.db` file |
| Concurrency | One writer at a time (file lock) | One writer at a time (file lock) |
| Simplicity | Key-value, no schema | Need SQL schema + migrations |
| Production use | Used by etcd, Kubernetes, BoltDB | Used everywhere |

Bolt DB was chosen because it's simpler (no schema, no migrations) and has no CGO dependency. The single-writer constraint is irrelevant for Medula — only one command runs at a time.

### Why macOS Service Instead of a Background App

A background `.app` bundle with a global hotkey listener would be more reliable, but:
- Requires Swift/ObjC toolchain to build
- Creates a running process in the background
- Harder to distribute (need to compile for each macOS version)

The macOS Service approach is zero-install (just drop a `.workflow` bundle in `~/Library/Services/`), works with any keyboard shortcut via System Settings, and doesn't add a background process.

**Trade-off:** The hotkey binding via `defaults write` is fragile across macOS versions. The fallback opens System Settings for manual binding.

### Why QID Instead of UUID

QID is a 6-character alphanumeric string (e.g. `a3f8c2`) instead of a 36-char UUID. This is what a human would type back when reporting results. UUIDs are machine-friendly, QIDs are human-friendly.

---

## 4. CLI Command Map

| Your Request | Implemented Command | Notes |
|-------------|-------------------|-------|
| Start the daemon | `medula start` | Launches caffeinate + health monitor |
| Stop daemon | `medula stop` | Kills caffeinate |
| Recover from crash | `medula recover` | Resets orphaned `claimed` → `pending` |
| Clean queue | `medula clean` | Wipes all sessions from Bolt DB |
| Add task to queue | `medula session create "prompt"` | Also reads from stdin |
| | `medula capture` | Grabs selected text + hotkey |
| Pull next task | `medula session next` | Claims oldest pending, skips backoff |
| Mark complete | `medula session complete <qid>` | Stores result |
| Mark failed | `medula session fail <qid> --error` | Stores error |
| Retry with backoff | `medula session retry <qid>` | 5m → 15m → 45m → 135m → 405m |
| View queue | `medula` | Summary dashboard |
| | `medula session list` | Table with status icons |
| View one session | `medula session show <qid>` | Full details |
| Health check | `medula status` | CPU/Mem/Disk |
| Diagnostics | `medula doctor` | Verifies binary, DB, service, hotkey, permissions |
| Setup | `medula setup` | One-command: install service + bind hotkey + check perms |
| Version | `medula version` | — |

---

## 5. File Structure (Final)

```
medula/
├── main.go                        # Entry point (7 lines)
├── cmd/
│   ├── root.go                    # Root command + queue summary
│   ├── start.go                   # Daemon: keeper + health monitor
│   ├── stop.go                    # Kill daemon + caffeinate
│   ├── setup.go                   # One-time setup: service + hotkey + perms
│   ├── recover.go                 # Reset orphaned sessions
│   ├── clean.go                   # Wipe all sessions
│   ├── doctor.go                  # Diagnostics
│   ├── status.go                  # System health
│   ├── session.go                 # Session CRUD + list with table output
│   ├── capture.go                 # AppleScript-based text capture
│   ├── config.go                  # Config display
│   └── version.go                 # Version
├── pkg/
│   ├── session/session.go         # Bolt DB store + operations + backoff
│   ├── config/config.go           # JSON config (empty — no fields)
│   ├── keeper/keeper.go           # macOS caffeinate wrapper
│   └── health/health.go           # CPU/Memory/Disk checks
├── docs/
│   └── USAGE.md                   # Full usage guide
├── scripts/
│   └── install-service.sh         # Legacy service installer
├── SPEC.md                        # Knowledge Base
├── AGENTS.md                      # Agent rules
├── CONTRIBUTING.md                # Open source contributor guide
├── CODE_OF_CONDUCT.md             # Contributor covenant
├── LICENSE                        # MIT
├── Makefile                       # build/test/lint
└── README.md                      # User-facing docs
```

---

## 6. Open Questions (Not Yet Resolved)

| Question | Current Status |
|----------|---------------|
| Hotkey service not capturing from Codex | `medula doctor` can verify. If binary is found + service is installed + hotkey is registered, the issue might be macOS not loading the service. Manual binding in System Settings → Services → Text → Queue in Medula always works. |
| Need for a real-time UI | Currently CLI-only. Could add `medula ui` (TUI) or a menu bar app. |
| Multi-user support | Not built. Bolt DB is per-user at `~/.config/medula/`. |
| Session expiry / TTL | Not built. Sessions stay in the DB forever unless `clean` or manually deleted. |

---

## 7. What Needs Attention (Bugs)

| Issue | Root Cause | Fix Applied |
|-------|-----------|-------------|
| `medula session list` returns "timeout" | `medula start` held Bolt DB lock open continuously | Daemon now opens/closes DB per operation |
| Hotkey doesn't fire | Service workflow XML referenced `iTerm2` as AMApplication | Removed — now uses empty string |
| Hotkey doesn't fire | `defaults write com.apple.services` may not register on all macOS versions | Fallback opens System Settings |
| Setup bindHotkey reports success but hotkey doesn't work | `pbs` needs to be killed to reload services | Done in setup |
| `medula` (no args) shows "queue is empty" when sessions exist | Root command wasn't wired | Now runs summary dashboard |
