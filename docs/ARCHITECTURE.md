# Medula Architecture

`SPEC.md` is the source of truth for product behavior. This document explains how the current codebase is arranged.

## Layers

```text
CLI commands
  -> config and session store
  -> daemon
      -> keeper
      -> health monitor
      -> worker pool
          -> app adapters
              -> macOS automation primitives
```

## Stable Core

The stable core is the persistent queue:

- `pkg/session` owns Bolt DB buckets, session lifecycle, indexes, backoff, pause state, and crash recovery.
- `cmd/capture.go` and `cmd/queue.go` expose the public hotkey-first queue workflow.
- `cmd/session.go` exposes low-level queue commands for scripts and debugging.
- `pkg/config` stores the default app name in `~/.config/medula/config.json`.
- `pkg/service` owns launchd plist generation and user service lifecycle helpers.

The important invariant is one QID maps to one prompt. Medula stores queue state only; AI assistants own execution and credentials.

## Daemon

`cmd/start.go` starts a detached `medula daemon` process unless `--foreground` is passed. `cmd/service.go` installs and controls the same daemon through a user LaunchAgent. `cmd/daemon.go` then:

- writes `~/.config/medula/medula.pid`
- recovers orphaned claimed sessions
- starts the keeper
- optionally starts the proxy
- starts one worker per selected app
- logs health issues every minute
- handles termination signals

The daemon records PID files for itself and its owned `caffeinate` process. Stop commands signal those PIDs instead of killing unrelated system processes.

The daemon does not keep the Bolt DB open. It opens and closes the store per operation so foreground CLI commands can keep working.

## Keeper And Health

- `pkg/keeper` wraps `/usr/bin/caffeinate -dimsu`.
- `pkg/health` reads CPU, memory, disk, and uptime from macOS commands.
- `cmd/status.go` presents daemon, keeper, queue, and health state.

## Desktop Automation

Desktop automation is intentionally separate from the queue core:

- `pkg/app` defines app adapters such as Codex, Claude, Claudex, Perplexity, and OpenCode.
- `pkg/mac` provides AppleScript, clipboard, focus, and permission helpers.
- `pkg/worker` claims queue sessions for an app, injects prompts, waits, and marks sessions complete or retryable.

macOS focus and clipboard are global resources. Worker automation serializes those sections so two workers do not paste into the wrong app or overwrite each other's clipboard state.

## Optional Proxy

`pkg/proxy` can run a local proxy for rate-limit signal detection. It is optional and should remain isolated from the main queue lifecycle because Medula must not become a model provider client or credential store.

## Contributor Rules Of Thumb

- Keep `pkg/session` boring and durable.
- Keep CLI commands thin; move durable behavior into packages.
- Treat desktop automation as best-effort macOS integration.
- Keep low-level `session`, `worker`, and `service` commands documented for contributors but hidden from default help.
- Do not add API keys, provider SDKs, or model-specific credentials.
- Update `SPEC.md` when behavior changes, and update `REVIEW.md` when making architectural decisions.
