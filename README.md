# Medula

**Persistent session queue for AI assistants.** Keeps your Mac awake, stores prompts, hands them out one at a time.

```bash
medula start                          # daemon mode (keeper + health)
medula session create "refactor auth"  # returns QID: a3f8c2
medula session next                    # assistant pulls next task
medula session complete a3f8c2 -r done # report back
medula stop                           # release wake lock
```

## How It Works

Medula is a tool **for** AI assistants, not an AI client itself. It never stores API keys, never calls a model, and doesn't know what runs your tasks.

```
User → hotkey → assistant creates session → Medula stores in Bolt DB
                                            ↓
Assistant is free → pulls next → runs AI work → reports result
```

### Session Lifecycle

```
create → pending → next → claimed → complete → done
                                   → fail → retry (5m / 15m / 45m / ...) → pending
```

## Install

```bash
git clone https://github.com/satvikshrivas/medula
cd medula
go build -o medula .
```

Requires Go 1.22+ and macOS (for `caffeinate`).

## Commands

### Lifecycle
| Command | What it does |
|---------|-------------|
| `start` | Daemon: keeps Mac awake, monitors health |
| `stop` | Stop daemon, release wake lock |
| `recover` | Reset orphaned sessions after a crash |
| `clean` | Wipe all sessions |
| `status` | Show daemon + CPU/Mem/Disk health |
| `version` | Print version |

### Sessions
| Command | What it does |
|---------|-------------|
| `session create <prompt>` | Create session, returns 6-char QID |
| `session next` | Claim next pending session |
| `session complete <qid> -r "..."` | Mark completed |
| `session fail <qid> -e "..."` | Mark failed |
| `session retry <qid>` | Retry with exponential backoff |
| `session list` | List all sessions |
| `session show <qid>` | Show session details |

### Config
| Command | What it does |
|---------|-------------|
| `config show` | Show config |
| `config set app <name>` | Set default assistant name |

## Configuration

`~/.config/medula/config.json`:
```json
{ "app": "codex" }
```

## Persistence

Bolt DB at `~/.config/medula/medula.db`. Survives reboots, crashes, everything.

## Integration

### Codex / Claude Code / Claude Desktop / Open Code

```bash
# User types a prompt and hits a hotkey → assistant runs:
medula session create "translate this to french"

# Assistant is free → pulls work:
medula session next

# Assistant completes the work:
medula session complete <qid> --result "Voici la traduction..."
```

No SDK, no library, no API keys. Just shell commands.

## Architecture

```
┌──────────────────┐   CLI commands    ┌──────────────────────┐
│  AI Assistant     │ ──────────────►  │       Medula          │
│  (owns API keys)  │ ◄──────────────  │  ┌──────────────────┐│
│                   │   QID + result   │  │  Bolt DB Session  ││
└──────────────────┘                   │  │  Store            ││
                                       │  ├──────────────────┤│
                                       │  │  Keeper (awake)  ││
                                       │  ├──────────────────┤│
                                       │  │  Health Monitor  ││
                                       │  └──────────────────┘│
                                       └──────────────────────┘
```

## License

MIT
