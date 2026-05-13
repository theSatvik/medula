# Medula

**Keep your Mac awake, queue tasks, route them to the right AI.**  

Medula is a CLI daemon that prevents macOS sleep, manages a priority task queue, intelligently routes tasks across AI providers (OpenAI, Anthropic, Ollama), and monitors system health — all while respecting rate limits.

```
medula start     Start the daemon
medula status    System health + daemon status
medula queue     Manage tasks
medula provider  Configure AI providers
```

## Quick Start

```bash
go install github.com/satvikshrivas/medula@latest

# Add an AI provider
medula provider add openai --type openai --api-key sk-... --model gpt-4o

# Run a task immediately
medula queue add "summarize this article" --now

# Start the daemon (keeps Mac awake + processes queue)
medula start
```

## Features

| Feature | Status |
|---------|--------|
| macOS sleep prevention (caffeinate) | P0 ✓ |
| Priority task queue (P0/P1/P2) | P0 ✓ |
| Worker pool (concurrent execution) | P0 ✓ |
| OpenAI / Anthropic / Ollama providers | P0 ✓ |
| Smart provider routing | P0 ✓ |
| System health monitor (CPU/Mem/Disk) | P0 ✓ |
| Immediate task execution | P0 ✓ |
| Rate-limit aware scheduling | P1 |
| Persistent queue storage | P1 |
| Slack/Discord notifications | P1 |

## Commands

```
  start       Start the daemon (keeper + queue workers + health monitor)
  stop        Stop Medula and release wake lock
  status      Show daemon status and system health
  queue
    add       Add a task to the queue (--now to run immediately)
    list      List queued tasks
  provider
    add       Add/update an AI provider
    list      List configured providers
    remove    Remove a provider
  config
    show      View full configuration
    edit      Open config in $EDITOR
    init      Create default config
  version     Print version
```

## Configuration

Auto-created at `~/.config/medula/config.yaml`:

```yaml
providers:
  - name: openai
    type: openai
    api_key: sk-...
    model: gpt-4o
    priority: 0
    rate_limit: 60
keeper:
  enabled: false
  reason: "Medula session active"
queue:
  max_concurrent: 3
health:
  interval_seconds: 60
```

## Architecture

```
┌─────────────┐    ┌──────────────┐    ┌─────────────┐
│   Keeper    │    │  Task Queue   │    │  AI Router  │
│ (caffeinate)│    │  P0 > P1 > P2│───▶│  select best│
│             │    │  Worker Pool │    │  provider   │
└─────────────┘    └──────────────┘    └──────┬──────┘
                                              │
              ┌───────────────────────────────┤
              ▼                ▼              ▼
        ┌──────────┐    ┌──────────┐    ┌──────────┐
        │  OpenAI  │    │ Anthropic│    │  Ollama  │
        └──────────┘    └──────────┘    └──────────┘
```
