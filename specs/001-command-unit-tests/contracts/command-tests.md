# Contract: Command Test Coverage

Minimum cases per command. Expected values come from current behavior (FR-009).
`--log-level` is global and covered once.

Extra argument: one case per command showing it is rejected (`category`, `tag`,
`product describe`) or ignored (`list *`, `cache *`, `about`, `version`,
`export *`, `ci-github init`). `check init` reads extra arguments as `<id>@<version>`
components and rejects malformed ones.

| Command | Success and options | Errors and edges |
|---------|---------------------|------------------|
| `check` | stack file, arguments, `--file`, `--app-name`, `--json`, `--csv`, `--parquet`, `--markdown`, `--date`, without `--date`, `--warn-days`, `--strict` | missing file, invalid YAML, missing keys, args with `--file`, two output formats together, bad date, negative warn days, unknown product (exit 2), strict violation (exit 255, see spec FR-009) |
| `check init` | default, `--output`, `--app-name`, `--app-id`, `--force`, `<id>@<version>` arguments | file exists, unwritable path, malformed argument |
| `ci-github init` (and `ci-github`) | default, `--output`, `--force` | file exists, unwritable path |
| `list products` | default, `--json`, `--tree` | source unreachable, empty list, cache missing, stale, corrupted |
| `list categories`, `list tags` | default, `--json` | source unreachable, empty list |
| `category`, `tag` | name, `--json` | missing argument, unknown name, empty list |
| `product` | one and several names, alias, `--json` | no argument, unknown name, invalid response |
| `product describe` | name, alias, `--json` | no argument, unknown name, API error |
| `product extended` | name, `--number`, `--all`, `--json` | no argument, unknown name, API error, `--all` with `--number` |
| `export duckdb` (and `export`) | default, `--output`, `--force`, `--skip-integrity` | file exists, unwritable path, API error leaves no file |
| `export sqlite` | default, `--output`, `--force`, `--skip-integrity` | file exists, unwritable path, API error |
| `cache status` | fresh, missing, stale, corrupted | source unreachable while rebuilding |
| `cache refresh` | creates and updates the three cache files | source unreachable |
| `cache clear` | removes cache | no cache |
| `about` | version and build fields | |
| `version` | exact version | |

## Run contract (FR-007)

| Need | Command |
|------|---------|
| All tests | `go test ./tests/cli` |
| One command | `go test ./tests/cli -run '^TestCheck$'` |
| Rewrite golden files | `go test ./tests/cli -update` |

Each command has one top-level test named after it (`TestCheck`, `TestCacheClear`, …) with
one subtest per case. `-run` patterns are anchored (`'^TestCheck$'`) when a name is a
prefix of another.
