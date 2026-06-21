# Example: markdown task list (sequential)
#
#   yara --tasks docs/examples/tasks.md
#
# Checkbox lines are the tasks. The loop flips [ ] to [x] as it finishes each.
# No config block, no parallelism — the simplest way to drive a loop.

- [ ] Add a `--format json|table` flag to the `report` command, default `table`
- [ ] Move the table-rendering code into `internal/report/render.go`
- [ ] Add table-driven tests for both output formats
- [x] Sketch the CLI surface (already done)
