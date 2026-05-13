# Medula — Agent Rules

## Project Overview
Medula is a Go CLI tool that keeps macOS awake, manages a priority task queue, routes tasks to AI providers (OpenAI, Anthropic, Ollama), and monitors system health with rate-limit awareness.

## Build & Run
- `go build -o medula .` — build the binary
- `go build ./...` — check compilation
- `go vet ./...` — static analysis
- `./medula` (or `go run .`) — run the CLI
- `./medula start` — start daemon mode

## Project Structure
```
cmd/           — Cobra CLI commands
  root.go      — Root command + Execute()
  start.go     — Daemon: keeper + queue worker pool + health monitor
  stop.go      — Kill daemon and caffeinate
  status.go    — Show status + health report
  queue_cmd.go — Add/list tasks (immediate mode with --now)
  provider.go  — Add/list/remove AI providers
  config_cmd.go— Show/edit/init config
  version.go   — Version info
pkg/
  config/      — YAML config management (~/.config/medula/config.yaml)
  keeper/      — macOS caffeinate process manager
  queue/       — Priority queue (P0/P1/P2) + worker pool
  ai/          — Provider interface + OpenAI/Anthropic/Ollama clients + router
  health/      — CPU/Memory/Disk/Uptime checks
main.go        — Entry point
```

## Design Conventions
- **No comments** in source code unless it explains *why*, not *what*
- **Error handling**: always wrap errors with context using `fmt.Errorf("context: %w", err)`
- **Concurrency**: use `sync.Mutex` for state, `context.Context` for cancellation
- **Config**: YAML at `~/.config/medula/config.yaml`, auto-created with defaults
- **Providers**: implement `Complete(ctx, prompt)` interface; router auto-selects based on priority and task complexity
- **Rate limits**: providers track rate limits; tasks wait when limits reset (TODO: implement limit-aware scheduling)

## Key Commands
```
medula start              Daemon mode (keeper + queue + health)
medula queue add "..."    Queue a task (--now to run immediately)
medula provider add ...   Add AI provider
medula status             System health + daemon status
medula config show        View config
```

## P0 Features (MVP)
- [x] macOS sleep prevention (caffeinate)
- [x] Priority task queue (P0/P1/P2)
- [x] Worker pool for concurrent task execution
- [x] AI provider integration (OpenAI, Anthropic, Ollama)
- [x] Smart provider routing (simple tasks → Ollama, complex → cloud)
- [x] System health monitoring (CPU/Mem/Disk)
- [x] YAML config management
- [x] Immediate task execution mode (--now)

## P1 Features (Next)
- [ ] Rate-limit aware scheduling (wait for reset)
- [ ] Persistent task queue (bolt db / sqlite)
- [ ] Graceful shutdown with task draining
- [ ] Slack/Discord notifications for completed tasks
- [ ] Install script (brew tap)
- [ ] CI/CD pipeline
