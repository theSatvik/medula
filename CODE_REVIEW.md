# Medula Code Review

Date: 2026-05-22

Scope: current local repository state after the open-source cleanup pass. This review follows `SPEC.md` as the behavior source of truth and focuses on correctness, reliability, security, and test gaps.

## Findings

### Fixed - Worker startup can report success before the worker has actually initialized

File: `pkg/worker/pool.go:56-76`

`Pool.Start` stores the worker, starts a goroutine, then immediately checks `for w.State() == StateStarting`. A newly constructed worker starts in `StateIdle`, so the loop usually does not wait for the goroutine to call `w.Start`, run adapter detection, or transition to `StateFailed`. This means `medula start` can print `Worker started` even if the adapter immediately fails or the app is not usable.

Impact: daemon startup can look healthy while no worker is actually running, which makes the hotkey queue appear broken later.

Resolution: `Pool.Start` now marks workers as starting before launching the goroutine, waits until startup exits `StateStarting`, times out instead of hanging forever, and unregisters failed workers. Added `TestPoolStartReportsWorkerDetectFailure`.

### Fixed - The installed capture Service calls `medula` by name, so the hotkey fails for local builds

File: `cmd/setup.go:118-120`

The generated Automator workflow runs:

```bash
medula capture --clear
```

The README quick start builds `./medula` locally and does not install it into `$PATH`. Automator also runs with a limited environment. If `medula` is not in `/opt/homebrew/bin`, `/usr/local/bin`, or `$HOME/go/bin`, setup still prints success, but the Cmd+Option+M flow will not queue anything.

Impact: the main product flow can fail immediately for a new contributor following the documented quick start.

Resolution: setup now resolves the current Medula executable, shell-quotes it, XML-escapes the generated workflow command, and writes the absolute binary path into both the Automator workflow and skhd config. Added `TestCaptureWorkflowUsesAbsoluteBinaryPath`.

### Fixed - Proxy rate-limit data is collected into an in-memory store that nothing consumes

File: `cmd/daemon.go:81-90`

`daemonRun` creates a fresh `proxy.NewStore()` and passes it into `proxy.NewProxy`, but the store is local to that block and is never connected to `pkg/session` or `pkg/worker`. Even if the proxy detects headers, workers will not pause app queues from that signal.

Impact: `medula start --proxy 8443` gives users the impression that proxy rate-limit timing affects scheduling, but the queue still depends on visible UI text and fallback retry behavior.

Resolution: proxy rate-limit updates now publish through `proxy.Store.OnUpdate`, and the daemon wires those updates into `session.RateLimitApp`, so proxy-detected reset times pause scheduling for that app. Added `TestRateLimitAppSkipsPendingSessionsForApp`.

### Fixed - HTTPS proxy mode does not parse response headers, so it cannot provide exact reset timing for normal API traffic

File: `pkg/proxy/proxy.go:195-201`, `pkg/proxy/proxy.go:214-260`

`inspectHeaders` is called only for plain HTTP requests. For HTTPS CONNECT traffic, the proxy performs a raw byte copy and only calls `inspectResponseBytes`, which logs body matches but does not parse headers or update the rate-limit store. Most AI API traffic is HTTPS, so the advertised "intercept API headers for exact reset time" path is effectively missing.

Impact: the optional proxy cannot deliver the core value it documents for real provider traffic.

Resolution: HTTPS CONNECT now terminates client TLS, reads decrypted HTTP requests, forwards them through an HTTP transport, and calls `inspectHeaders` on HTTPS responses before writing them back to the client.

### Fixed - Numeric `Retry-After` parsing is broken

File: `pkg/proxy/proxy.go:244-247`

The code uses `fmt.Sscanf(resetStr, "%d")` without a destination and then treats the returned item count as seconds. Numeric reset values will not parse as intended and will fall back to the default five-minute reset path.

Impact: even plain HTTP proxy traffic with `Retry-After: 60` will not schedule the actual reset time.

Resolution: numeric `Retry-After` values are parsed with `strconv.Atoi`, stored as seconds, and covered by `TestInspectHeadersStoresRetryAfter`.

### Fixed - Store mutation errors are swallowed in rate-limit and status updates

File: `pkg/session/session.go:527-538`, `pkg/session/session.go:553-565`

`RateLimit` and `UpdateStatus` ignore errors from index removal, JSON marshaling, Bolt writes, app-rate-limit writes, and status indexing. A failed write or index update can return nil to the caller while leaving the queue in a partially updated state.

Impact: queue state can become inconsistent and hard to diagnose, especially around rate-limited work where the app-level skip behavior depends on secondary buckets.

Resolution: status and rate-limit mutation paths now return errors from index removal, JSON marshaling, Bolt writes, app-rate-limit writes, and status indexing. Nearby lifecycle mutations were also tightened so `Complete`, `Fail`, `Retry`, and `Recover` do not silently ignore index/write errors.

### Fixed - `Next` trusts the status index without confirming the session is still pending

File: `pkg/session/session.go:175-189`, `pkg/session/session.go:207-225`

`Next` iterates `by_status/pending` and immediately claims the loaded session after app, retry, pause, and app-rate-limit checks. It does not verify `candidate.Status == StatusPending`. If the status index ever contains a stale pending key, `Next` can reclaim a session that is already completed, failed, or rate-limited.

Impact: one stale index entry can violate the 1:1 lifecycle and cause duplicate or out-of-order work.

Resolution: `Next` now verifies loaded sessions are still `pending`, deletes orphan/stale pending index entries inside the same transaction, and skips them before claiming work. Added `TestNextDeletesStalePendingIndex`.

### Fixed - Background `medula start` does not verify the daemon actually reached a healthy state

File: `cmd/start.go:61-72`

The background start path launches the child process, sleeps for one second, and prints success without checking whether the daemon wrote its PID file, kept running, started the keeper, or failed during startup.

Impact: startup failures can look successful, especially when `caffeinate`, PID-file writes, or worker initialization fail after the child process starts.

Resolution: background `medula start` now waits for the daemon PID file and owned keeper PID file, verifies both processes are live, and reports a log-path hint if readiness times out. Added `TestWaitForDaemonReadyWithPaths` and `TestWaitForDaemonReadyRequiresKeeper`.

### Fixed - Worker response capture ignores automation errors and converts them into retry noise

File: `pkg/worker/worker.go:260-281`

The response-capture block ignores errors from `pbcopy`, app focus, AppleScript selection/copy, `pbpaste`, and clipboard restore. If Accessibility is denied, focus fails, or clipboard access breaks, the worker records "no response" and retries the session instead of reporting the real local automation failure.

Impact: users see queue backoff/retry behavior for a machine-permission problem, which hides the actual fix.

Resolution: response capture now checks clipboard save/clear/read/restore, focus, and AppleScript copy errors and returns non-retryable local automation errors instead of retryable no-response failures. Clipboard restoration is handled through a deferred restore path. Added `TestLocalAutomationErrorIsNotRetryable`.

### Fixed - Queue listings are not ordered by creation or ready time

File: `pkg/session/session.go:333-354`

`List` iterates the `sessions` bucket directly, so output order is Bolt key order by QID, not creation time or the same order `Next` will claim work. The public `medula queue` command can therefore show a different "first" item than the worker will actually process.

Impact: confusing but not data corrupting.

Resolution: `Store.List` now sorts sessions by creation time, with pending/rate-limited backoff sessions ordered by their ready time. Added `TestListOrdersSessionsByCreatedAt` and `TestListOrdersBackoffSessionsByReadyTime`.

### Fixed - Unused retry configuration field creates ambiguity

File: `pkg/worker/pool.go:19`, `pkg/worker/pool.go:51-53`

`DefaultMaxQRetries` is assigned into `Worker.MaxQuestionRetries`, but `MaxQuestionRetries` is not used in the worker loop. The retry path uses `Worker.MaxRetries` instead.

Impact: future maintainers may believe retry limits are configurable when they are not.

Resolution: removed the unused `DefaultMaxQRetries` and `MaxQuestionRetries` fields, plus the daemon assignment that implied retry behavior was configurable there.

## Test Gaps

Resolved in this pass:

- `Pool.Start` readiness/failure behavior is covered by `TestPoolStartReportsWorkerDetectFailure`.
- Generated Automator workflow command path is covered by `TestCaptureWorkflowUsesAbsoluteBinaryPath`.
- Proxy `Retry-After` parsing is covered by `TestInspectHeadersStoresRetryAfter`.
- Proxy app-level scheduling integration is covered at the session boundary by `TestRateLimitAppSkipsPendingSessionsForApp`.
- Stale pending-index cleanup is covered by `TestNextDeletesStalePendingIndex`.
- Local worker automation failures are classified as non-retryable by `TestLocalAutomationErrorIsNotRetryable`.
- Queue ordering is covered by `TestListOrdersSessionsByCreatedAt` and `TestListOrdersBackoffSessionsByReadyTime`.

## Validation Run

Commands run during this review:

```bash
go fmt ./...
go test ./...
go vet ./...
go build ./...
go build -o medula .
git diff --check
./medula --help
```

## Suggested Fix Order

No remaining review findings are currently open in this file.
