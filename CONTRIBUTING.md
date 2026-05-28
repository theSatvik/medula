# Contributing

## Getting Started

1. Fork the repo
2. `npm link` — expose `medula` on your PATH for local development
3. `go build ./...` — verify it compiles
4. `go vet ./...` — check for issues
5. `go test ./...` — run unit tests

## Pull Requests

- Keep changes focused — one feature or fix per PR
- Update SPEC.md if the change affects behavior
- Update AGENTS.md if the change affects the agent workflow
- Run `go vet ./...` before submitting
- Add or update tests for session store, config, service lifecycle, or CLI behavior when those areas change
- No API keys, no secrets, no provider credentials

## Code Style

- Follow standard Go conventions (`gofmt`, `golint`)
- No comments in source that explain *what* (the code says that)
- Comments should explain *why* something exists
- Wrap errors with context: `fmt.Errorf("context: %w", err)`
- Use `sync.Mutex` for state, `context.Context` for cancellation
- Avoid external dependencies — prefer stdlib + `bbolt`

## Testing

- Unit tests should use temporary config and database paths
- Manual end-to-end checks can use `medula clean`, `session create`, `next`, and `complete`
- macOS automation changes should be tested manually with Accessibility permission enabled

## License

[MIT](LICENSE)
