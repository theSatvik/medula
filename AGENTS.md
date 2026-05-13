# Medula — Agent Rules

## Project Context

This is the **Medula** project at `~/Documents/Personal-Projects/Medula/`. A Go CLI daemon that keeps macOS awake and manages a persistent session queue for AI assistants (Codex, Claude Code, Claude Desktop, Open Code).

## Critical: Read These Files First

CRITICAL: Use SPEC.md as the Knowledge Base. Do not code anything outside of the context provided in the Knowledge Base files.

Before starting any task, ALWAYS read:
- `SPEC.md` — Full specification, acceptance criteria, validation checklist

## Core Rules

### Knowledge Base
- Always refer to SPEC.md. Do not code outside its scope.
- Read current file contents before editing.

### Communication
- No apologies, no understanding feedback, no unnecessary confirmations.
- No summaries unless explicitly asked.
- File-by-file changes, single chunk edits.
- Preserve existing code.

### Code Quality
- Explicit variable names, consistent Go style.
- No comments in source unless explaining *why*, not *what*.
- Wrap errors with `fmt.Errorf("context: %w", err)`.
- Use `sync.Mutex` for state, `context.Context` for cancellation.
- No API keys, no secrets, no provider credentials anywhere.

### Build & Run
- `go build -o medula .` — build binary
- `go build ./...` — check compilation
- `go vet ./...` — static analysis

### Project Structure
```
main.go              Entry point
cmd/                 Cobra CLI commands
  root.go            Root command
  start.go           Daemon + keeper
  stop.go            Shutdown
  recover.go         Crash recovery
  clean.go           Wipe queue
  session.go         Session CRUD
  config.go          Config management
  status.go          Health + status
  version.go         Version
pkg/
  config/            JSON config
  session/           Bolt DB session store
  keeper/            macOS caffeinate
  health/            System health checks
SPEC.md              Knowledge Base (read first)
AGENTS.md            This file
README.md            User-facing docs
```
