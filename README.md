# Medula

**Persistent session queue for AI assistants on macOS.** Medula keeps your Mac awake, stores prompts in a durable local queue, and lets assistants or desktop workers process them one at a time.

Medula is not an AI client. It never calls model APIs, never stores API keys, and never knows which model is doing the work.

## Quick Start

```bash
git clone https://github.com/theSatvik/medula
cd medula
npm link

medula setup
medula start --watch
medula status
medula stop
```

`npm link` installs a local developer shim. The actual CLI is still Go; the shim builds the local binary when needed and then runs it.
If setup is missing, `medula start` will offer to run the one-time setup before starting the daemon.

## What It Does

- Stores sessions in Bolt DB at `~/.config/medula/medula.db`
- Creates short 6-character QIDs for human-friendly tracking
- Captures prompts with a macOS hotkey
- Avoids duplicate active prompts for the same app
- Shows a live terminal dashboard with counts and pending messages
- Feeds queued prompts into supported desktop AI apps
- Retries rate-limited work when the reset time expires
- Reads visible rate-limit reset text from the app even without the optional proxy
- Keeps macOS awake with `caffeinate`

## Daily Flow

1. Run `medula setup` once.
2. Run `medula start --watch`. If setup is missing, start will offer to run it.
3. Type a prompt in an AI app.
4. Press Cmd+Option+M to queue it and clear the source input.
5. Leave the dashboard with Ctrl+C; Medula keeps running.

## Desktop Automation

The repository also includes macOS automation for desktop AI apps:

- `medula setup` installs capture helpers and checks permissions
- `medula capture` copies selected text from the frontmost app into the queue
- `medula capture --clear` also clears the source input after queueing
- `medula start --worker claude` runs a worker that injects queued prompts into Claude Desktop

Desktop automation depends on macOS Accessibility, clipboard, and app focus behavior, so the persistent queue is the most reliable core and the worker layer is intentionally isolated.

## Commands

| Command | Purpose |
| --- | --- |
| `medula setup` | Install capture and hotkey helpers |
| `medula start` | Start daemon, keeper, health monitor, and workers |
| `medula start --watch` | Start daemon and show the live queue dashboard |
| `medula stop` | Stop daemon and release wake lock |
| `medula status` | Show daemon and system health |
| `medula watch` | Show the live queue dashboard |
| `medula queue` | Show queued work |
| `medula queue show <qid>` | Show one queued item |
| `medula config show` | Show paths and default app |
| `medula config set app <name>` | Set default assistant app |
| `medula recover` | Reset orphaned claimed sessions after a crash |
| `medula clean` | Wipe all sessions |
| `medula doctor` | Run local diagnostics |

## Development

```bash
npm link
go build ./...
go vet ./...
go test ./...
```

Read `SPEC.md` first when changing behavior. `REVIEW.md` contains the current repository audit and cleanup notes. See `docs/SERVICE.md` for launchd service behavior.

## License

MIT
