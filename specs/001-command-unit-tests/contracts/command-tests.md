# Contract: Command Test Coverage

Minimum cases per command. Expected values come from current behavior (FR-009).
`--log-level` is global and covered once.

| Command | Success and options | Errors and edges |
|---------|---------------------|------------------|
| `check` | stack file, arguments, `--file`, `--app-name`, `--json`, `--csv`, `--parquet`, `--markdown`, `--date`, `--warn-days`, `--strict` | missing file, invalid YAML, missing keys, args with `--file`, bad date, negative warn days, unknown product (exit 2), strict violation (exit 1) |
| `check init` | default, `--output`, `--app-name`, `--app-id`, `--force` | file exists, unwritable path |
| `ci-github init` (and `ci-github`) | default, `--output`, `--force` | file exists, unwritable path |
| `list products` | default, `--json`, `--tree` | source unreachable |
| `list categories`, `list tags` | default, `--json` | source unreachable |
| `category`, `tag` | name, `--json` | missing argument, unknown name |
| `product` | one and several names, alias, `--json` | no argument, unknown name, invalid response |
| `product describe` | name, alias, `--json` | no argument, unknown name, API error |
| `product extended` | name, `--number`, `--all`, `--json` | no argument, unknown name, API error |
| `export duckdb` (and `export`) | default, `--output`, `--force`, `--skip-integrity` | file exists, API error leaves no file |
| `export sqlite` | default, `--output`, `--force`, `--skip-integrity` | file exists, API error |
| `cache status` | fresh, missing, stale | corrupted |
| `cache refresh` | creates and updates the three cache files | source unreachable |
| `cache clear` | removes cache | no cache |
| `about` | version and build fields | |
| `version` | exact version | |

## Run contract (FR-007)

| Need | Command |
|------|---------|
| All tests | `go test ./tests/cli` |
| One command | `go test ./tests/cli -run TestCheck` |
| Rewrite golden files | `go test ./tests/cli -update` |

Each command has one top-level test named after it (`TestCheck`, `TestCacheClear`, …) with
one subtest per case. `-run` patterns are anchored (`'^TestCheck$'`) when a name is a
prefix of another.
