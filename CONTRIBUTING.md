# Contributing

It's early. The most useful thing you can do is run the core (sequential / parallel-worktree /
dashboard on Claude) on a real project and file what breaks. The core is in scope; the
disabled engines (Codex, Cursor, Gemini, …) are out of scope for now — see
`internal/engine/types.go`.

## Working on it

```bash
cd web && npm ci && npm run build && cd ..   # builds the embedded dashboard
go build ./... && go vet ./... && go test ./...
```

`go test ./...` must pass. There's a `Taskfile.yml` if you have [Task](https://taskfile.dev).

## PRs

Keep them small and focused. New behavior comes with a test. Match the surrounding style — Go
tests live next to their source (`foo.go` → `foo_test.go`), table-driven for edge cases. If you're
touching the dashboard, `cd web && npm run build` should stay green (TypeScript strict mode).

A disabled engine you want back is a one-line change in `internal/engine/types.go` — open an issue
first so we can talk about supporting it.
