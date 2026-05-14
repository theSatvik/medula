# Medula — Architecture Redesign

## 1. Critique of Current Architecture

The current codebase has the right primitives but the wrong orchestration model.

**What exists:**
- BoltDB session store with status tracking and backoff
- AppleScript capture + hotkey service attempt
- caffeinate wrapper
- CLI commands for queue CRUD
- Diagnostics

**What's missing:**
- **No automation abstraction.** The queue stores prompts, but nothing actively feeds them into desktop apps. The architecture assumes an external actor (the user or assistant) pulls from the queue. That works for CLI tools. It does not work for desktop AI apps.
- **No worker concept.** Desktop apps don't "pull" work. You type into them. Medula needs a process that takes a pending session, focuses the target app, injects the prompt, and tracks the result.
- **Manual pull workflow is wrong for desktop.** `session next` makes sense when an assistant asks "got anything for me?" Desktop apps are passive — they sit there waiting for input. The automation layer must push, not pull.
- **App detection is fragile.** "Frontmost app" from AppleScript tells you what's on screen, not which app should receive the prompt. Workers must target a specific app by bundle ID, not by window ordering.
- **Hotkey via macOS Service is unreliable.** It breaks across macOS versions, requires System Settings navigation, and provides no feedback when it fails.
- **No state machine.** Session status transitions are implicit. Nothing prevents a completed session from being retried. No validation on state transitions.
- **Session list is raw.** Tab-separated output designed for machine parsing, not human reading.

## 2. Improved Architecture

```
┌──────────────────────────────────────────────────────────────┐
│                      Medula Daemon                             │
│                                                               │
│  ┌─────────────────┐    ┌──────────────┐    ┌──────────────┐ │
│  │   Queue Store    │    │  Scheduler   │    │    Keeper    │ │
│  │   (BoltDB)       │◄───│  picks jobs  │    │  (caffeinate)│ │
│  │                  │    │  routes to   │    │              │ │
│  │  sessions bucket │    │  workers     │    │  health tick │ │
│  │  by_status idx   │    └──────┬───────┘    └──────────────┘ │
│  │  by_app idx      │           │                              │
│  └─────────────────┘           │                              │
│                                ▼                              │
│                    ┌─────────────────────┐                    │
│                    │    Worker Pool       │                    │
│                    │  ┌─────────────────┐ │                    │
│                    │  │ claude worker   │─│──┐                │
│                    │  ├─────────────────┤ │  │                │
│                    │  │ claudex worker  │─│──┤                │
│                    │  ├─────────────────┤ │  │                │
│                    │  │ perplexity wkr  │─│──┤                │
│                    │  └─────────────────┘ │  │                │
│                    └─────────────────────┘  │                │
│                                              ▼                │
│                    ┌──────────────────────────────────────┐   │
│                    │         App Adapter Layer              │   │
│                    │  ┌────────┐ ┌────────┐ ┌──────────┐ │   │
│                    │  │ Claude │ │Claudex │ │Perplexity│ │   │
│                    │  │Desktop │ │Desktop │ │ Desktop  │ │   │
│                    │  └────┬───┘ └───┬────┘ └────┬─────┘ │   │
│                    └───────┼──────────┼───────────┼──────┘   │
│                            │          │           │           │
│                    ┌───────┴──────────┴───────────┴──────┐   │
│                    │      macOS Automation Layer           │   │
│                    │  • AppleScript                        │   │
│                    │  • Accessibility API                  │   │
│                    │  • Clipboard + pbcopy                 │   │
│                    │  • App focus                          │   │
│                    └──────────────────────────────────────┘   │
└──────────────────────────────────────────────────────────────┘
```

**Key insight:** The daemon is always-on. It maintains three loops:
1. **Scheduler loop** — polls the queue for ready jobs, assigns them to workers
2. **Worker loop** — one per active app, takes a job through the adapter lifecycle
3. **Health loop** — keeps Mac awake, logs health, watches for crashes

## 3. Proposed Module Layout

```
medula/
├── cmd/                        # Thin CLI layer. One file per command.
│   ├── root.go                 # Root + queue summary dashboard
│   ├── start.go                # Daemon entry (keeper + scheduler + workers)
│   ├── stop.go                 # Graceful shutdown
│   ├── setup.go                # One-time: service + hotkey helper + perms
│   ├── doctor.go               # Diagnostics
│   ├── worker.go               # Worker commands (start/stop/status/list)
│   ├── queue.go                # Queue commands (alias for session)
│   ├── capture.go              # Hotkey target command
│   ├── config.go               # Config display
│   └── version.go              # Version
├── pkg/
│   ├── app/                    # Desktop app adapters
│   │   ├── adapter.go          # AppAdapter interface
│   │   ├── claude.go           # Claude Desktop
│   │   ├── claudex.go          # Claudex (different bundle ID, window handling)
│   │   ├── perplexity.go       # Perplexity Desktop
│   │   └── registry.go         # Adapter registry + lookup by name
│   ├── worker/                 # Worker orchestration
│   │   ├── worker.go           # Single worker goroutine lifecycle
│   │   ├── pool.go             # Worker pool (map[app]*worker)
│   │   └── scheduler.go        # Queue poller, job dispatcher
│   ├── queue/                  # Persistent queue (BoltDB layer)
│   │   ├── store.go            # Store interface + BoltDB impl
│   │   ├── session.go          # Session struct + state machine
│   │   └── backoff.go          # Backoff schedule calculation
│   ├── mac/                    # macOS automation primitives
│   │   ├── applescript.go      # Run AppleScript, return result
│   │   ├── clipboard.go        # Save/restore/clear clipboard
│   │   ├── focus.go            # Activate app by bundle ID
│   │   └── permissions.go      # Check/request Accessibility + Automation
│   ├── hotkey/                 # Hotkey infrastructure
│   │   ├── service.go          # macOS Service management
│   │   └── daemon.go           # Hotkey listener (via daemon or helper)
│   ├── keeper/                 # Sleep prevention
│   │   └── keeper.go           # caffeinate lifecycle
│   └── health/                 # System health checks
│       └── health.go           # CPU/Mem/Disk
├── internal/
│   └── hotkey/                 # Embedded Swift source for helper
│       ├── main.swift
│       └── build.sh
├── docs/
│   ├── USAGE.md
│   └── ARCHITECTURE.md
├── SPEC.md
├── REVIEW.md
├── AGENTS.md
├── LICENSE
├── Makefile
└── README.md
```

**Key decision:** `pkg/mac/` is a distinct layer from `pkg/app/`. The `mac` package provides raw macOS automation primitives. The `app` package composes those primitives into app-specific adapters.

## 4. App Adapter Design

```go
// pkg/app/adapter.go

package app

import "context"

type Status int

const (
    StatusUnknown Status = iota
    StatusNotInstalled
    StatusRunning
    StatusReady           // Window focused and accepting input
    StatusBusy            // Generating/processing
)

type InputMethod int

const (
    InputClipboard InputMethod = iota  // Copy + Cmd+V paste
    InputAX                            // Accessibility API set value
    InputAppleScript                   // tell app to set text
)

type Capabilities struct {
    Focus         bool
    Inject        bool
    DetectBusy    bool
    DetectDone    bool
    ReadResponse  bool
    InputMethod   InputMethod
}

type Adapter interface {
    Name() string
    BundleID() string
    
    // Detect returns the app's current status
    Detect(ctx context.Context) (Status, error)
    
    // Focus brings the app window to front
    Focus(ctx context.Context) error
    
    // Inject sends a prompt to the app's input field
    // Must handle: focus, clipboard save/restore, paste, error recovery
    Inject(ctx context.Context, prompt string) error
    
    // IsBusy returns true if the app is currently generating
    // MVP: always returns false (user marks complete manually)
    // Future: poll via AX or OCR
    IsBusy(ctx context.Context) (bool, error)

    Capabilities() Capabilities
}
```

**Adapter implementations:**

```go
// pkg/app/claude.go

type ClaudeDesktop struct{}

func (c *ClaudeDesktop) Name() string       { return "claude" }
func (c *ClaudeDesktop) BundleID() string    { return "com.anthropic.claude" }

func (c *ClaudeDesktop) Detect(ctx context.Context) (Status, error) {
    // osascript -e 'application "Claude" is running'
    // If running, check if window exists and is responsive
}

func (c *ClaudeDesktop) Focus(ctx context.Context) error {
    // osascript -e 'tell application "Claude" to activate'
}

func (c *ClaudeDesktop) Inject(ctx context.Context, prompt string) error {
    // 1. Save clipboard
    // 2. echo prompt | pbcopy
    // 3. Focus app (redundant but safe)
    // 4. osascript -e 'tell application "System Events" to keystroke "v" using command down'
    // 5. Wait 500ms
    // 6. Press Return (osascript keystroke return)
    // 7. Restore clipboard
    // 8. Return error if any step fails
}

func (c *ClaudeDesktop) IsBusy(ctx context.Context) (bool, error) {
    // MVP: return false. User marks complete manually.
    // Future: check for "stop" button visibility via AX API
    return false, nil
}
```

**Injection flow with clipboard preservation:**

```
1. Read clipboard → store in `originalClipboard`
2. Write prompt to clipboard: `echo prompt | pbcopy`
3. Focus app: `tell app "Claude" to activate`
4. Wait 200ms
5. Paste: `tell app "System Events" to keystroke "v" using command down`
6. Wait 500ms (give app time to process paste)
7. Send Return: `keystroke return`
8. Wait 1s
9. Restore clipboard: `echo originalClipboard | pbcopy`
   With timeout: if restore takes >2s, log warning and continue
```

This is the simplest reliable injection path. No Accessibility API needed for MVP.

## 5. Worker Lifecycle State Machine

```
                  ┌──────────┐
                  │  Stopped │
                  └────┬─────┘
                       │ worker.Start()
                       ▼
                  ┌──────────┐
             ┌────│ Starting │──┐
             │    └────┬─────┘  │
             │         │        │
             │    ┌────┘        │ adapter.Detect() failed
             │    ▼             │ → log "app not found"
             │  ┌──────────┐    │ → stay stopped
             │  │  Idle    │◄───┘
             │  └────┬─────┘
             │       │ scheduler assigns job
             │       ▼
             │  ┌──────────┐
             │  │ Claiming │── DB: pending → claimed
             │  └────┬─────┘
             │       │
             │       ▼
             │  ┌──────────┐
             │  │ Focusing │── adapter.Focus()
             │  └────┬─────┘
             │       │
             │       ▼
             │  ┌──────────┐
             │  │ Injecting│── adapter.Inject()
             │  └────┬─────┘
             │       │
             │       ▼
             │  ┌──────────┐
             │  │ Awaiting │── poll adapter.IsBusy()
             │  └────┬─────┘    timeout after N minutes
             │       │
             │  ┌────┴────┐
             │  ▼         ▼
             │  Done    Failed
             │  │         │
             │  │    ┌────┴────┐
             │  │    ▼         ▼
             │  │  Retry    Dead
             │  │    │         │
             │  │    └────┬────┘
             │  │         ▼
             │  │    ┌──────────┐
             │  │    │ Pending  │── DB: claimed → pending
             │  │    │(backoff) │── next_retry_at set
             │  │    └──────────┘
             │  │         │ (scheduler will re-dispatch after backoff)
             │  ▼         ▼
             │  ┌──────────┐
             └──│  Idle    │── back to polling for next job
                └──────────┘
```

**Worker goroutine pseudocode:**

```go
func (w *Worker) Run(ctx context.Context) {
    for {
        select {
        case <-ctx.Done():
            return  // graceful shutdown
        default:
        }

        job, err := w.queue.Next(w.appName)
        if err != nil || job == nil {
            time.Sleep(w.pollInterval)  // 5s default
            continue
        }

        // Execute the job lifecycle
        err = w.executeJob(ctx, job)

        if err != nil {
            // Determine if retryable
            if isRetryable(err) && job.RetryCount < maxRetries {
                w.queue.Retry(job.QID)
            } else {
                w.queue.Fail(job.QID, err.Error())
            }
        } else {
            w.queue.Complete(job.QID, "")
        }
    }
}

func (w *Worker) executeJob(ctx context.Context, job *Session) error {
    adapter := w.adapter

    // 1. Focus app
    if err := adapter.Focus(ctx); err != nil {
        return fmt.Errorf("focus: %w", err)
    }

    // 2. Inject prompt
    if err := adapter.Inject(ctx, job.Prompt); err != nil {
        return fmt.Errorf("inject: %w", err)
    }

    // 3. Mark completed (no response tracking for MVP)
    return nil
}
```

## 6. Recommended macOS Automation Stack

### Layer Priority (MVP)

| Operation | Method | Reliability | Notes |
|-----------|--------|-------------|-------|
| Focus app | AppleScript `activate` | ★★★★★ | Built-in, reliable, app-independent |
| Check running | AppleScript `running` | ★★★★★ | Always works |
| Inject text | Clipboard + Cmd+V | ★★★★☆ | Fast, atomic, trashes clipboard (save/restore) |
| Inject text (alt) | AppleScript `keystroke` | ★★★☆☆ | Slow for long prompts, unreliable timing |
| Detect busy | AX API (future) | ★★★☆☆ | Can detect "Stop" button visibility |
| Detect busy | OCR (future) | ★★☆☆☆ | Fragile, slow, overengineered for MVP |

### Clipboard Strategy

```
saveClipboard():
    out ← pbpaste   (capture current clipboard)
    store in memory

restoreClipboard(original):
    if original is empty:
        echo "" | pbcopy        (clear clipboard)
    else:
        echo original | pbcopy
    start timeout goroutine (2s)
    if timeout: log warning, continue anyway

injectPrompt(prompt):
    saveClipboard()
    echo prompt | pbcopy
    focusApp()
    sleep(200ms)
    keystroke "v" using command down   (Cmd+V)
    sleep(500ms)
    keystroke return                    (send prompt)
    sleep(1s)
    restoreClipboard()
```

### Timing Budget Per Injection

| Step | Time |
|------|------|
| Save clipboard | ~50ms |
| Copy prompt | ~50ms |
| Focus app | ~200ms |
| Wait for focus | ~200ms |
| Paste (Cmd+V) | ~50ms |
| Wait for paste | ~500ms |
| Send Return | ~50ms |
| Wait for submit | ~1s |
| Restore clipboard | ~50ms |
| **Total** | **~2.1s** |

This is fast enough. The bottleneck is the AI app's response time (10-60s), not the injection.

## 7. Recommended Hotkey Strategy

**The macOS Service approach is unreliable.** Three alternatives ranked by reliability + simplicity:

### Option A: Hammerspoon (MVP — Recommended)

Hammerspoon is a macOS automation tool with a Lua scripting engine. It has a bulletproof global hotkey API.

**Provide this as `~/.hammerspoon/init.lua` snippet:**

```lua
hs.hotkey.bind({"option", "shift"}, "M", function()
  hs.execute("/usr/local/bin/medula capture")
end)

-- Optional: show queue count in menu bar
local menubar = hs.menubar.new()
function updateQueueCount()
  local out = hs.execute("/usr/local/bin/medula queue list --status pending | wc -l")
  menubar:setTitle("🧠 " .. tostring(tonumber(out) or 0))
end
hs.timer.new(30, updateQueueCount):start()
```

**Pros:** Reliable, open source, lightweight, no cgo, also provides menu bar
**Cons:** User must install Hammerspoon (free, open source)

### Option B: Medula Daemon + Carbon HotKey (Medium Term)

Register a global hotkey directly in the Medula daemon process using the Carbon HotKey API via cgo. When the daemon is running (`medula start`), the hotkey is live.

**Pros:** No external dependency, one less thing to install
**Cons:** Requires cgo (Carbon API is C), complicates build, daemon must be running

### Option C: Swift Helper + Launch Agent (Long Term)

`medula setup` compiles `internal/hotkey/main.swift` with `swiftc` and installs it as a launch agent.

```swift
// internal/hotkey/main.swift
import Carbon
import Cocoa

let hotKeyId = EventHotKeyID(signature: 0x4D4544, id: 1)
var hotKeyRef: EventHotKeyRef?

func hotkeyHandler(event: EventRef?, userData: UnsafeMutableRawPointer?) -> OSStatus {
    let task = Process()
    task.executableURL = URL(fileURLWithPath: "/usr/local/bin/medula")
    task.arguments = ["capture"]
    try? task.run()
    return noErr
}

let spec = EventTypeSpec(eventClass: OSType(kEventClassKeyboard),
                         eventKind: UInt32(kEventHotKeyPressed))
InstallEventHandler(GetApplicationEventTarget(), hotkeyHandler, 1, &spec, nil, nil)
RegisterEventHotKey(UInt32(kVK_ANSI_M), cmdKey + optionKey + shiftKey, hotKeyId,
                    GetApplicationEventTarget(), 0, &hotKeyRef)
RunApplicationEventLoop()
```

Compile: `swiftc -o ~/.config/medula/hotkey-helper internal/hotkey/main.swift`

Install as launch agent:
```xml
<!-- ~/Library/LaunchAgents/com.medula.hotkey.plist -->
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN"
  "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key>
    <string>com.medula.hotkey</string>
    <key>Program</key>
    <string>~/.config/medula/hotkey-helper</string>
    <key>RunAtLoad</key>
    <true/>
    <key>KeepAlive</key>
    <true/>
</dict>
</plist>
```

**Pros:** Most reliable, no background app, native macOS
**Cons:** Requires Swift compilation at setup time

### Recommendation

- **MVP:** Provide both the macOS Service (existing) AND Hammerspoon config
- **Phase 2:** Build the Swift helper + launch agent
- **Phase 3:** Optionally embed Carbon hotkey in daemon via cgo

For immediate improvements: update `medula setup` to ask "Install Hammerspoon hotkey?" and write the Lua config automatically.

## 8. Queue Design Critique

### Current Issues

**1. `medula clean` deletes everything**
`clean` drops and recreates BoltDB buckets. This loses all history including completed sessions. Rename to `flush` for pending-only, or add `--all` flag.

**2. No per-app pause/resume**
If Claude is rate-limited, you should be able to pause only Claude jobs while Perplexity keeps running. Currently all jobs compete equally.

**3. No pending jobs**
Need a `list --app claude --status pending` equivalent for the scheduler to efficiently find work.

**4. No aged priority**
A P1 job that's been waiting 3 hours should probably take priority over a P0 job created 30 seconds ago. Current FIFO-within-priority doesn't handle this.

**5. BoltDB index maintenance**
The current `by_status` and `by_app` indexes are maintained manually in Go code. They're correct but add cognitive overhead. Consider switching to SQLite when this becomes painful.

### Recommended Changes

- Add `app_paused` bucket: if app key exists, skip that app in scheduler
- Add `scheduled_at` field for delayed execution
- Add `priority` back (P0/P1/P2) with aging: `effective_priority = priority - hours_since_creation * 0.1`
- Move to Store interface now (swap BoltDB for SQLite later without changing workers)

## 9. BoltDB vs SQLite Analysis

| Factor | BoltDB | SQLite (modernc.org/sqlite, no CGO) |
|--------|--------|--------------------------------------|
| Dependencies | Pure Go | Pure Go |
| Schema | None | SQL DDL |
| Migrations | Application-level | SQL migrations (golang-migrate) |
| Query flexibility | Prefix scan + cursor | Full SQL |
| Index management | Manual index buckets | CREATE INDEX |
| Concurrent reads | Yes | Yes (WAL mode) |
| Concurrent writes | Single writer | Single writer (WAL allows read) |
| File size (10k sessions) | ~2MB | ~1MB |
| Backup | File copy (holder must release lock) | .backup or VACUUM INTO |
| Corruption resilience | Lower (single B-tree) | Higher (journal/WAL) |
| Ecosystem | Minimal | Rich (GUI tools, analysis) |

**Recommendation: Stay on BoltDB for now.**

The BoltDB interface is simple: 10 operations. Bolt handles them all well. Switching to SQLite would add migration management, query construction, and schema design — none of which adds user value right now.

**Design for swapability:**
```go
type Store interface {
    Create(*Session) error
    Get(qid string) (*Session, error)
    Next(app string) (*Session, error)
    Complete(qid, result string) error
    Fail(qid, errMsg string) error
    Retry(qid string) error
    List(app string, status Status) ([]*Session, error)
    Count() (int, error)
    Clean() error
    Pause(app string) error
    Resume(app string) error
    Recover() (int, error)
    Close() error
}
```

When you hit the need for "show me my hourly job completion rate over the last week" — that's when you switch to SQLite.

## 10. Concurrency and Reliability Concerns

### 1. BoltDB Single Writer Contention

**Risk:** Daemon + CLI commands contend on BoltDB file lock.
**Mitigation:** Single-process architecture. Worker pool runs inside the daemon process as goroutines. CLI commands (`session list`, `session create`) run in separate processes but only briefly hold the lock.

Current fix (open/close per operation) is correct. Monitor for issues.

### 2. Stale Claimed Sessions

**Risk:** Worker crash during injection. Session stays `claimed` forever.
**Mitigation:** Two-tier recovery:
- Manual: `medula recover` (exists)
- Automatic: Daemon health check resets claimed sessions older than N minutes (configurable, default 30m)

```go
func (s *Store) AutoRecover(ctx context.Context, maxAge time.Duration) (int, error) {
    // Find all claimed sessions where claimed_at < now - maxAge
    // Reset them to pending
    // Log recovered count
}
```

### 3. Clipboard Corruption

**Risk:** Worker saves clipboard, injects prompt, but crashes before restoring. User pastes and gets a random prompt.
**Mitigation:**
- Restore with defer + timeout
- Never restore blank (leave corrupted clipboard rather than clearing it)
- Log when clipboard can't be restored

### 4. App Not Responding

**Risk:** Worker tries to focus Claude Desktop, but the app is hung or showing a modal dialog.
**Mitigation:**
- Timeout on Focus (5s)
- Retry 3x with 1s backoff
- If all fail, mark session as failed with "app not responding"
- Log the app state for diagnostics

### 5. Multiple Workers for Same App

**Risk:** Two workers try to inject into the same Claude Desktop simultaneously.
**Mitigation:** Enforce one worker per app in the pool. Pool rejects duplicate registration.

```go
type Pool struct {
    mu      sync.Mutex
    workers map[string]*Worker  // key: app name
}

func (p *Pool) Start(app string) error {
    p.mu.Lock()
    defer p.mu.Unlock()
    if _, exists := p.workers[app]; exists {
        return fmt.Errorf("worker already running for %s", app)
    }
    // create and start worker
}
```

### 6. Daemon Crash During Injection

**Risk:** Power loss or SIGKILL while clipboard is corrupted and session is `claimed`.
**Mitigation:**
- `medula recover` resets claimed → pending (exists)
- Future: AutoRecover on daemon start
- Clipboard state is inherently ephemeral — can't survive crash. Accept this.

### 7. Rate Limit Detection

**Risk:** Worker keeps injecting despite app showing "rate limited" error.
**Mitigation for MVP:** Cooldown between jobs per app (configurable, default 30s).
**Future:** Detect rate limit indicators (modal dialog text, specific UI state) via AX API.

## 11. UX Improvements

### Command Shortcuts

```
Current              →  New
────────────────────────────────────────────
session create       →  queue add
session next         →  queue next
session complete     →  queue done
session fail         →  queue fail
session retry        →  queue retry
session list         →  queue list  (or just `queue` or `ls`)
session show         →  queue show
```

Aliases so both work. `queue` is shorter and more intuitive.

### Dashboard (`medula` with no args)

```
  Medula Queue
  ─────────────────────
  3 pending · 1 running · 12 done today

  Next:
  ○ a3f8c2  claude    "refactor the auth module"
  ◐ b4d9e3  claudex   "write unit tests"         [claimed 2m ago]
  ↻ c5f0a4 perplexity "summarize this article"   [retry in 4m]

  Workers:
  ✓ claude     running   (1 active)
  ✓ claudex    idle
  ✗ perplexity stopped   (not installed)

  Daemon:  ✓ running    Keeper: ✓ active
```

### Worker Status

```
medula worker status

  Worker      Status     Jobs Today   Last Active
  ────────────────────────────────────────────────
  claude      ● running  12           2m ago
  claudex     ○ idle      3          15m ago
  perplexity  ✗ stopped   0           never (not installed)
```

### Capture Feedback

When hotkey fires:
1. macOS notification: "✓ queued a3f8c2 (Claude, 142 chars)"
2. Optional: sound effect (but don't be annoying)

## 12. Security and Privacy

### Threat Model

- **User's prompts may contain sensitive information** (passwords, API keys, business data, personal info)
- **Attacker with local access** could read the BoltDB file
- **Attacker with local access** could use the hotkey to queue malicious prompts
- **Medula itself is not networked** (no cloud, no telemetry, no tracking)

### Protections

| Concern | Mitigation |
|---------|-----------|
| DB on disk, unencrypted | Document that prompts live unencrypted at ~/.config/medula/medula.db. Recommend FileVault. No plans to add encryption (complex, key management burden). |
| Clipboard contains prompt | Clear clipboard after injection. Log warning if restore fails. |
| Hotkey can be triggered accidentally | Visual feedback (notification) on every capture. Undo not in MVP — user can `medula queue fail <qid>` to discard. |
| Adapter has AX access | AX permissions are scoped per-app in System Settings. Medula only uses AX for the specific target app. Document what permissions are needed and why. |
| Shell injection in AppleScript | All AppleScript strings are parameterized via Go. Prompt content is not interpolated into script templates — it's piped via clipboard. |
| No telemetry | Medula never sends data anywhere. No homebrew analytics, no crash reporting, no opt-out pings. |

### Permission Checklist

What `medula setup` requests:
1. **Accessibility** (for CGEvent paste in some adapters)
2. **Automation** (for controlling target apps: "Medula may control Claude")
3. **Files & Folders** (for ~/.config/medula/)

These are the minimum. Document exactly why each is needed.

## 13. Implementation Roadmap by Phase

### Phase 1: Worker Foundation (2-3 weeks)

1. Define `pkg/app/adapter.go` interface
2. Implement `pkg/mac/clipboard.go` (save/restore with timeout)
3. Implement `pkg/mac/focus.go` (activate by bundle ID)  
4. Implement `pkg/mac/applescript.go` (run script, return result/error)
5. Implement Claude Desktop adapter (`pkg/app/claude.go`)
6. Implement Claudex adapter (`pkg/app/claudex.go`)
7. Implement Perplexity adapter (`pkg/app/perplexity.go`)
8. Create worker goroutine (`pkg/worker/worker.go`)
9. Create worker pool (`pkg/worker/pool.go`)
10. Wire into `medula start` (daemon spawns configured workers)
11. Add `medula worker start/stop/status/list` CLI commands

**Integration test:** `medula session create "translate hello" --app claude` + `medula worker start --app claude` → watch it focus Claude Desktop and paste the prompt.

### Phase 2: Daemon + Pool (1 week)

1. Move scheduler logic into daemon (`pkg/worker/scheduler.go`)
2. Add per-app pause/resume (`medula queue pause --app claude`)
3. Add configurable cooldown between jobs per app
4. Add AutoRecover on daemon start (reset stale claimed sessions)
5. Add `medula queue` aliases (`add`, `done` instead of `create`, `complete`)

### Phase 3: Hotkey Reliability (1 week)

1. Write `internal/hotkey/main.swift`
2. Add `medula setup --hotkey` that compiles Swift helper + installs launch agent
3. Keep macOS Service as fallback
4. Add Hammerspoon config generator (`medula setup --hammerspoon`)

### Phase 4: Hardening (1-2 weeks)

1. Add logging to file (`~/.config/medula/medula.log`, log rotation)
2. Add heartbeat to claimed sessions (worker ticks every 30s)
3. Add TTL for sessions (auto-fail pending sessions older than 24h)
4. Add comprehensive error wrapping with stack traces
5. Add `medula doctor` with deep checks (already started)

### Phase 5: Extensions (Future)

1. CLI provider adapters (Claude Code via stdin, Codex via API)
2. Read response (AX API text field reading, or just "user can see it")
3. Web dashboard (read-only queue view, optional)
4. Multi-machine sync (optional, requires network layer)

## 14. What Should Be MVP vs Future

| Feature | MVP | Phase 2 | Phase 3 | Future |
|---------|-----|---------|---------|--------|
| Queue → desktop injection | ✓ | | | |
| Claude Desktop adapter | ✓ | | | |
| Claudex adapter | ✓ | | | |
| Perplexity adapter | ✓ | | | |
| Clipboard save/restore | ✓ | | | |
| Per-app cooldown | ✓ | | | |
| `medula queue` aliases | ✓ | | | |
| Per-app pause/resume | | ✓ | | |
| AutoRecover (stale sessions) | | ✓ | | |
| Graceful shutdown | | ✓ | | |
| Heartbeat on claimed jobs | | ✓ | | |
| Logging to file | | ✓ | | |
| Session TTL | | ✓ | | |
| Swift hotkey helper | | | ✓ | |
| Hammerspoon support | | | ✓ | |
| Completion detection (AX) | | | | ✓ |
| CLI provider adapters | | | | ✓ |
| Web dashboard | | | | ✓ |
| OCR response reading | | | | ✗ (don't build) |
| Multi-machine sync | | | | ✓ (optional) |
| Menu bar app | | | | ✓ (SwiftUI) |

## 15. What NOT to Build Yet

**Do not build OCR.** OCR for detecting "is Claude done generating" sounds useful but introduces: screen recording permission, per-OCR-engine dependency, training/false positives, 1-5s per poll, and breakage when app UI changes. Even TextMate's creators would tell you to wait.

**Do not build a web dashboard.** It needs a local HTTP server, port selection, CORS, auth (even basic auth is complexity), and a frontend framework. The CLI + `queue list` is sufficient for MVP.

**Do not build multi-machine sync.** BoltDB doesn't support it. You'd need a network protocol, conflict resolution, and an API. Build this when you have users asking for it.

**Do not build CLI provider adapters** (Claude Code, Codex, OpenCode). You explicitly said this is future. The app adapter interface is designed to be extended later.

**Do not build response reading.** "Read the response from the app" is a separate feature. For MVP, the user just sees the result in the app. They mark it complete manually. This is honest about what the automation can do.

**Do not build a menu bar app.** SwiftUI + menu bar extras is a separate product. Wait until the core is solid and you have users.

## 16. Concrete Technical Suggestions

### 1. Use `pbcopy`/`pbpaste`, not `NSPasteboard` (via cgo)

`pbcopy` and `pbpaste` are shell commands that read/write the general clipboard. They work in any context. No cgo needed.

```go
func writeClipboard(text string) error {
    cmd := exec.Command("pbcopy")
    cmd.Stdin = strings.NewReader(text)
    return cmd.Run()
}

func readClipboard() (string, error) {
    out, err := exec.Command("pbpaste").Output()
    if err != nil {
        return "", err
    }
    return strings.TrimSpace(string(out)), nil
}
```

### 2. For focus, use `open -b <bundle-id>`, not just AppleScript activate

```bash
open -b com.anthropic.claude
```

This is more reliable than `tell app "Claude" to activate` because it works even if the app isn't running (it launches), and it doesn't require the app name to be localized.

Fallback to `osascript -e 'tell application id "com.anthropic.claude" to activate'` if `open -b` doesn't focus the existing window.

### 3. For injection timeout, use context with deadline

```go
ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
defer cancel()
err := adapter.Inject(ctx, prompt)
```

Every adapter method should accept a context. This prevents workers from hanging on unresponsive apps.

### 4. For polling interval, use exponential backoff on empty queue

```go
pollInterval := 5 * time.Second
maxInterval := 60 * time.Second
emptyCount := 0

for {
    job := queue.Next(app)
    if job == nil {
        emptyCount++
        sleepTime := pollInterval * time.Duration(min(emptyCount, 12))
        if sleepTime > maxInterval {
            sleepTime = maxInterval
        }
        time.Sleep(sleepTime)
        continue
    }
    emptyCount = 0
    // process job
}
```

When the queue is full, you poll every 5s. When empty for a minute, you're polling every 60s. Responsive but not wasteful.

### 5. For retry, distinguish error types

```go
type InjectionError struct {
    Retryable bool
    Cause     string
    Cooldown  time.Duration  // suggested wait before retry
}

func isRetryable(err error) bool {
    var ie *InjectionError
    if errors.As(err, &ie) {
        return ie.Retryable
    }
    return false  // unknown errors are not retryable
}
```

- **App not focused** → retry in 1s (transient)
- **Clipboard write failed** → retry in 2s (transient)
- **App busy** → retry in 5s (transient, expected)
- **Rate limited** → retry in 5m (permanent for a while)
- **App not installed** → don't retry (permanent)
- **Timeout** → don't retry (job is too long or app is hung)

### 6. For the daemon, use a simple signal-based lifecycle

```go
func RunDaemon(ctx context.Context) error {
    sigCh := make(chan os.Signal, 1)
    signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

    keeper := keeper.New()
    keeper.Start()
    defer keeper.Stop()

    pool := worker.NewPool(queue)
    pool.StartAll(configuredApps)
    defer pool.Stop()

    healthTicker := time.NewTicker(60 * time.Second)

    for {
        select {
        case <-ctx.Done():
            return nil
        case <-sigCh:
            return nil
        case <-healthTicker.C:
            report, _ := health.Check()
            if !report.IsHealthy {
                log.Printf("⚠ health: %v", report.Issues)
            }
        }
    }
}
```

No external process management, no PID files, no systemd. Just signals.

## 17. Edge Cases and Failure Modes

### Complete Table of Failure Modes

| Failure | Detection | Recovery | User Impact |
|---------|-----------|----------|-------------|
| App not installed | `adapter.Detect()` returns `StatusNotInstalled` | Worker refuses to start, logs error, `worker status` shows "not installed" | Session stays pending |
| App not running | `adapter.Detect()` returns `StatusNotRunning` | Worker launches via `open -b`, waits 5s, retry detect | Brief delay |
| App is busy generating | `adapter.IsBusy()` → true | Worker waits 10s, retry | Session injection delayed |
| Clipboard save fails | `pbpaste` exits non-zero | Log warning, proceed without save | User's clipboard overwritten |
| Clipboard restore fails | `pbcopy` exits non-zero | Log warning, leave clipboard as-is | User's clipboard has prompt text |
| Injection (Cmd+V) fails | App not focused, or AX denied | Retry focus + inject 3x, then fail | Session moves to failed |
| App shows error dialog | Unexpected dialog blocks paste | Focus may fail, timeout triggers | Session fails after timeout |
| Prompt is 10,000 chars | Unusually long | Clip to 100KB, log warning | Truncated prompt |
| Prompt has emoji/special chars | AppleScript keystroke may mangle | Clipboard paste doesn't have this issue | Works correctly |
| Daemon killed with SIGKILL | No chance to cleanup | `medula recover` on restart | Stale claimed sessions |
| System sleep (caffeinate failed) | caffeinate process died | Health check detects missing caffeinate, restarts it | Brief window where system can sleep |
| BoltDB file locked | Another medula process running | Error "DB locked", suggest `medula stop` | User must kill duplicate |
| App updates UI | Dialog buttons move, AX paths break | Adapter version-detects app, fails gracefully | Worker stops processing that app |
| User switches app during injection | Focused app changes after focus but before paste | Worker re-focuses before paste (belt and suspenders) | Slight delay, still works |
| Memory pressure | Health check reports >90% | Log warning, continue (Go GC handles this) | No direct impact |

## 18. Suggested Command Structure (Final)

```
medula                              Queue dashboard
  start                             Start daemon (keeper + workers + health)
  stop                              Stop daemon gracefully
  setup                             One-time setup
  doctor                            Run diagnostics

  queue                             Queue management
    add <prompt>                    Add session (stdin if no arg)
    next [--app]                    Claim next pending
    done <qid> [--result ...]       Mark completed
    fail <qid> --error "..."        Mark failed  
    retry <qid>                     Schedule retry with backoff
    list [--app] [--status]         List sessions (table with icons)
    show <qid>                      Full session details
    pause [--app]                   Pause queue for an app
    resume [--app]                  Resume queue for an app

  worker                            Worker management
    start --app <name>              Start worker for specific app
    stop --app <name>               Stop worker
    status [--app]                  Show worker state (running/idle/stopped/error)
    list                            List all workers

  capture                           Capture selected text (hotkey target)

  config show                       Show config path
  status                            System health + daemon status
  version                           Print version
```

## 19. Suggested Folder Structure (Final)

```
medula/
├── main.go
├── cmd/
│   ├── root.go
│   ├── start.go
│   ├── stop.go
│   ├── setup.go
│   ├── doctor.go
│   ├── worker.go
│   ├── queue.go
│   ├── capture.go
│   ├── config.go
│   └── version.go
├── pkg/
│   ├── app/
│   │   ├── adapter.go
│   │   ├── claude.go
│   │   ├── claudex.go
│   │   ├── perplexity.go
│   │   └── registry.go
│   ├── worker/
│   │   ├── worker.go
│   │   ├── pool.go
│   │   └── scheduler.go
│   ├── queue/
│   │   ├── store.go
│   │   ├── session.go
│   │   └── backoff.go
│   ├── mac/
│   │   ├── applescript.go
│   │   ├── clipboard.go
│   │   ├── focus.go
│   │   └── permissions.go
│   ├── hotkey/
│   │   ├── service.go
│   │   └── daemon.go
│   ├── keeper/
│   │   └── keeper.go
│   └── health/
│       └── health.go
├── internal/
│   └── hotkey/
│       ├── main.swift
│       └── build.sh
├── docs/
│   ├── USAGE.md
│   └── ARCHITECTURE.md
├── scripts/
│   ├── install-service.sh
│   └── setup-hammerspoon.sh
├── SPEC.md
├── REVIEW.md
├── AGENTS.md
├── CONTRIBUTING.md
├── CODE_OF_CONDUCT.md
├── LICENSE
├── Makefile
└── README.md
```

## 20. Swift or Not Swift?

**Keep the core in Go.** The queue, CLI, workers, adapters, and daemon lifecycle are all well-served by Go's concurrency model, fast compilation, and single-binary distribution.

**Use Swift only for the hotkey helper.** Swift is installed on every macOS machine (`xcrun swift` or `/usr/bin/swiftc`). A 40-line Swift file that registers a Carbon hotkey and runs `medula capture` is the right tool for that job. Compile it at `medula setup` time — no pre-built binaries, no cgo in the main binary.

**Never use cgo.** Every cgo dependency doubles build complexity, breaks cross-compilation, and creates a maintenance burden. The clipboard, AppleScript, and app focus APIs are all accessible from Go via `os/exec`. The only thing cgo would buy you is direct CGEvent calls, which aren't needed for MVP (AppleScript `keystroke` + clipboard is sufficient).

**If a menu bar app is ever built, use SwiftUI.** But that's a separate binary in the repo, not a rewrite of the core. Communicate between the menu bar app and Medula via `medula queue list --json` (or a future local HTTP API).

**Verdict:** Go core, thin Swift wrappers where macOS demands it. Compile Swift at setup time. No cgo. Single-binary distribution for the core, optional helper binaries for hotkey and menu bar.
