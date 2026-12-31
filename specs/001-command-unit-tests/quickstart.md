# Quickstart: Validate the Command Tests

Valid once the tasks are implemented.

## Prerequisites

- Go version from `go.mod`, and a C compiler (CGO)
- Network on the first run only (Go modules, DuckDB SQLite extension)

## Run

See the [run contract](./contracts/command-tests.md).

## Validation scenarios

| Check | How | Expected |
|-------|-----|----------|
| All commands covered (SC-001) | `go test ./tests/cli -v` | A passing test for each of the 18 commands; any skip shows a bug link |
| Speed (SC-002) | `go test ./tests/cli -count=1`, second run | Under 60 s |
| Offline and stable (SC-003) | Disconnect, `go test ./tests/cli -count=10 -shuffle=on` | All pass |
| Isolation (SC-004) | Compare your `geol` configuration directory, `~/.duckdb` and `git status` before and after | Unchanged |
| Regressions caught | Temporarily change a status label in `check`, rerun | `TestCheck` fails and names the case (SC-005); revert |
| Three systems (FR-008) | Open a pull request | Linux, macOS and Windows jobs pass |
