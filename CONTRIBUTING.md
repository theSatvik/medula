# Contributing

## Getting Started

1. Fork the repo
2. `go build ./...` — verify it compiles
3. `go vet ./...` — check for issues
4. `go test ./...` — run tests

## Pull Requests

- Keep changes focused — one feature or fix per PR
- Update SPEC.md if the change affects behavior
- Update AGENTS.md if the change affects the agent workflow
- Run `go vet ./...` before submitting
- No API keys, no secrets, no provider credentials

## Code Style

- Follow standard Go conventions (`gofmt`, `golint`)
- No comments in source that explain *what* (the code says that)
- Comments should explain *why* something exists
- Wrap errors with context: `fmt.Errorf("context: %w", err)`
- Use `sync.Mutex` for state, `context.Context` for cancellation
- Avoid external dependencies — prefer stdlib + `bbolt`

## Testing

- Tests use the CLI commands against the Bolt DB directly
- Start with: `medula clean` to reset state
- Verify with: `medula session create`, `next`, `complete`
- End-to-end: run the full lifecycle and check results

## License

[MIT](LICENSE)
