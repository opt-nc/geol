First try refore full work.

## Command tests

Every `geol` command is tested in [`tests/cli`](tests/cli). Each test runs the command in a
separate process, with a temporary home directory and reference responses
([`tests/cli/testdata/api`](tests/cli/testdata/api)) instead of the network. You need the Go
version of `go.mod` and a C compiler (CGO).

| Need | Command |
|------|---------|
| All tests | `go test ./tests/cli` |
| One command | `go test ./tests/cli -run '^TestCheck$'` |
| Rewrite golden files | `go test ./tests/cli -update` |

The first run needs network access: Go downloads the modules and DuckDB installs its SQLite
extension into `tests/cli/.duckdb-cache/`. Later runs work offline.

When you change an output on purpose, rewrite the golden files with `-update`, then review
the diff of `tests/cli/testdata/golden` before committing it.

