# Medula Repository Review

This is the running review log for making Medula easier to understand, safer to run, and more useful to outside contributors. `SPEC.md` remains the source of truth; this file explains how the current repository maps to it and records decisions made during cleanup.

## What Medula Is

Medula is a macOS-first Go CLI daemon for AI-assistant work queues.

- It stores prompts as durable sessions in Bolt DB at `~/.config/medula/medula.db`.
- It keeps the machine awake with `/usr/bin/caffeinate -dimsu`.
- It never calls model providers and never stores API keys.
- Its public workflow is hotkey-first: setup, start, capture, queue, status, stop.
- The repository also contains lower-level queue, worker, launchd service, and optional proxy support for contributors and automation.

## Core Flow

```text
user or hotkey
  -> medula capture --clear
  -> Bolt DB stores pending session with a 6-character QID
  -> worker claims the next ready session
  -> desktop AI app receives the prompt
  -> Medula marks the session done, waiting, or retryable
```

## Important Packages

| Path | Responsibility |
| --- | --- |
| `cmd/` | Cobra CLI commands and daemon entry points |
| `pkg/session/` | Bolt DB persistence, status indexes, retry/backoff state |
| `pkg/config/` | JSON config at `~/.config/medula/config.json` |
| `pkg/keeper/` | `caffeinate` process lifecycle |
| `pkg/health/` | CPU, memory, disk, and uptime checks |
| `pkg/service/` | User launchd service plist and lifecycle helpers |
| `pkg/app/` | App-specific desktop automation adapters |
| `pkg/worker/` | Background workers that feed queue items into desktop apps |
| `pkg/mac/` | macOS automation primitives used by adapters |
| `pkg/proxy/` | Optional local proxy support for rate-limit detection |

## Findings In This Pass

| Area | Finding | Decision |
| --- | --- | --- |
| Config | `SPEC.md` requires `{ "app": "codex" }`, but config had no `app` field and no `config set app` command. | Restore the app field and use it when `session create` or `queue add` has no explicit app. |
| Store creation | Opening the default Bolt DB path can fail before `~/.config/medula` exists. | Ensure the database directory exists in `session.NewStore`. |
| Health thresholds | Spec says memory should warn above 90%; code used 98%. | Use 90% for memory to match the validation checklist. |
| Diagnostics | `doctor` reused an unrelated `err` value when checking Accessibility, so that check could pass incorrectly. | Check the `osascript` error directly. |
| Rate limits | `autoRetryFailed` tried to call `Retry` for `rate_limited` sessions, but `Retry` rejects that status. | Move expired rate-limited sessions back to pending instead of applying another backoff. |
| Desktop rate limits | Worker response capture treated visible rate-limit text as a successful response. | Detect visible rate-limit messages, parse reset timing when present, and pause the affected app queue until the reset time. |
| Prompt wrapping | Prompt prefixing only applied to the first worker job, so later jobs could ask avoidable clarifying questions. | Wrap every worker prompt when prompt wrapping is enabled and use markers to avoid double wrapping. |
| Capture duplication | Hotkey capture left the source prompt in the app input, so workers could paste the queued prompt on top of the original text. | Add `capture --clear`, use it in setup hotkeys, and restore the previous clipboard after capture. |
| Worker state | Worker state is read by the pool while the worker goroutine writes it. | Guard worker state, error, and job counters with a mutex. |
| QID generation | `generateQID` ignored `crypto/rand` errors. | Return the random source error with context. |
| Service lifecycle | `start` mixed daemon startup with first-run setup, and `stop` killed global `caffeinate` processes. | Add explicit `medula service ...` commands and stop only Medula-owned PIDs. |
| Setup reliability | Setup printed success even if capture Service files failed to write. | Return file-system errors from capture Service installation before claiming setup success. |
| Proxy CA generation | MITM CA generation ignored serial, directory, PEM, and private-key write errors. | Check and wrap certificate-generation errors; write the CA key with `0600` permissions. |
| Tests | `go test ./...` passed with no test files. | Add tests for config defaults, session lifecycle, retry/recover/clean, and launchd plist generation. |
| CLI surface | Public help exposed both `session` and `queue` command families, plus worker/service internals. | Keep the visible CLI hotkey-first: setup, start, stop, status, capture, queue, config, and maintenance commands. Hide manual task commands from normal help. |

## Open Source Readability Notes

- `README.md` should introduce both the stable session-queue workflow and the newer desktop-worker workflow without implying Medula is an AI client.
- `docs/ARCHITECTURE.md` currently reads like a redesign memo. It is useful history, but the project also needs a current architecture document.
- Public commands (`setup`, `start`, `stop`, `status`, `capture`, `queue`, `config`, `recover`, `clean`) should stay boring and predictable.
- Low-level commands (`session`, `worker`, `service`) should remain documented for contributors but hidden from the default help.
- Worker/app/proxy code should be described as macOS automation support, because it is inherently more fragile than the persistent queue core.

## Validation Commands

```bash
go build ./...
go vet ./...
go test ./...
```

## Current Validation Result

Last run in this pass:

- `go fmt ./...`
- `go build ./...`
- `go vet ./...`
- `go test ./...`
- `go build -o medula .`
- Isolated CLI smoke test with temporary `HOME`: `config show`, `config set app`, `session create`, `session next --app`, `session complete`, `session show`

Current OSS service pass adds:

- `medula service install/start/stop/status/uninstall`
- `docs/SERVICE.md`
- `SECURITY.md`
- Core Go tests for `pkg/config`, `pkg/session`, and `pkg/service`

Latest CLI install/start polish adds:

- `package.json` and `bin/medula` for local `npm link` development installs
- `medula start` setup preflight: skips when ready, offers setup in an interactive terminal when capture/hotkey/Accessibility are missing
- Capture Service and skhd setup prefer the npm-linked wrapper path when available, so hotkeys keep using the rebuilding local shim
- Active prompt dedupe: repeated captures for the same app return the existing QID while the session is pending, claimed, waiting for input, or rate-limited
- Live dashboard: `medula start --watch` and `medula watch` show queue counts, pending messages, active work, and reset waits
- Clipboard-safe capture/injection: Medula restores clipboard content only when no other app has changed it meanwhile
- No-proxy rate-limit detection: worker UI text checks run before generic no-response backoff, inspect text after the just-sent prompt when visible, and understand relative text plus reset times like `3pm`
- Retry transparency: fallback backoff preserves the UI scan reason on the session so `queue show` and `watch` explain why exact reset timing was not used

Latest validation:

- `go fmt ./...`
- `go test ./...`
- `go build ./...`
- `go vet ./...`
- `go build -o medula .`
- `git diff --check`
- CLI smoke checks: `medula --help`, `medula queue --help`, `medula service --help`
- Linked CLI smoke checks: `./bin/medula --help`, `medula --help`
- Isolated dedupe smoke test with temporary `HOME`: two identical `queue add` calls return the same QID and one visible queued session

Current Go line count (`wc -l`, includes blanks and comments):

- Production Go: 6,014 lines
- Go tests: 1,017 lines
- Total Go: 7,031 lines
