# Research: Unit Tests for All Commands

## 1. Running commands that exit the process

- **Decision**: Re-execute the test binary. `TestMain` sees a marker environment variable,
  sets up the fake HTTP transport and version values, sets `os.Args`, and calls
  `cmd.Execute()`.
- **Rationale**: Commands call `os.Exit` and `log.Fatal`, and cobra commands are package
  globals that keep flag values. A subprocess gives real exit codes, clean state and
  non-terminal output (FR-011) with no production change.
- **Alternatives**: In-process execution (exits kill the test run; requires refactoring);
  `rogpeppe/go-internal/testscript` (good fit, but a new dependency); building a binary
  (contradicts the constitution).

## 2. Replacing the data source

- **Decision**: In the child process, replace `http.DefaultTransport` with one that serves
  `testdata/api/`. Any unlisted URL returns an error.
- **Rationale**: All Go requests use `http.Get`, which covers endoflife.date (including the
  hard-coded tag URL), the GitHub release check and raw product markdown. Unlisted URLs
  cannot reach the network (FR-004).
- **Alternatives**: Local test server with a configurable base URL (needs production changes
  and would miss hard-coded URLs).

## 3. Network access by DuckDB

- **Findings** (Linux, empty home): JSON, CSV and Parquet work offline (built in).
  `INSTALL sqlite` downloads from `extensions.duckdb.org` outside Go.
- **Decision**: Install the extension once into `tests/cli/.duckdb-cache/` (gitignored),
  then copy it into each `export sqlite` test home. CI caches that directory.
- **Rationale**: Treated as a build dependency, like Go modules, not as reference data.
- **Alternatives**: Commit the binaries (~54 MB per platform); read the contributor's own
  `~/.duckdb` (breaks FR-005); skip `export sqlite` offline (breaks SC-003).

## 4. Isolation

- **Decision**: Child environment built from scratch: `HOME`, `USERPROFILE`, `AppData`,
  `LocalAppData`, `XDG_CONFIG_HOME` and temp variables point into `t.TempDir()`; only
  `PATH` and Windows system variables are inherited. Working directory is also temporary.
- **Rationale**: `os.UserConfigDir` differs per system; this covers all three. It also
  prevents a local `.geol.yaml` or `CLICOLOR_FORCE` from changing results.

## 5. Determinism

- **Decision**: Pass `--date` to `check`, except in the one case without it (spec FR-006),
  which uses releases ended long ago or ending in 2999. Seed cache files at test time (so
  they are never older than 24 h). Compare databases by sorted queries, never by bytes.
  Exclude creation dates and durations from exact comparisons.
- **Rationale**: FR-006. Export code iterates maps, so row order is not stable.

## 6. Output checking

- **Decision**: Golden files for JSON, CSV and generated files; substring checks for
  decorated output and log messages. Parquet is read back and compared as rows. Golden
  files are rewritten only with an explicit `-update` flag. `.gitattributes` forces LF.
- **Rationale**: FR-010; avoids Windows line-ending differences.

## 7. Continuous integration

- **Decision**: New `test.yml` on pull requests with a three-system matrix, actions pinned
  by commit SHA like the existing workflows, `go-version-file: go.mod`, `CGO_ENABLED=1`.
- **Alternatives**: Extending the lint workflow (mixes concerns).
