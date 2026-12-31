# Implementation Plan: Unit Tests for All Commands

**Branch**: `001-command-unit-tests` | **Date**: 2026-12-31 | **Spec**: [spec.md](./spec.md)

## Summary

Add command-level tests for the 18 `geol` commands. Each test runs a command in a
subprocess of the test binary, in an isolated home and working directory, with HTTP served
from versioned reference data. No production code changes. See [research.md](./research.md).

## Technical Context

**Language/Version**: Go, version from `go.mod` (1.27.5)

**Primary Dependencies**: Standard library `testing` only; no new module

**Storage**: Reference data and expected outputs under `tests/cli/testdata/`

**Testing**: `go test`; CGO required (DuckDB, SQLite)

**Target Platform**: Linux, macOS, Windows

**Project Type**: CLI

**Performance Goals**: Suite under 60 s, excluding compilation and first-run setup (SC-002)

**Constraints**: No network during tests; no access to personal files; no visible behavior
change

**Scale/Scope**: 18 commands, no existing tests

## Constitution Check

| Principle | Assessment | Status |
|-----------|------------|--------|
| I. Terminal-first UX | Tests protect output, errors and exit codes | Pass |
| II. endoflife.date is the data source | Reference data is used by tests only | Pass |
| III. CLI is the source of truth | Tests observe defaults, never redefine behavior | Pass |
| IV. Safe, simple delivery | No new dependency, no abstraction in the product | Pass |
| V. Quality gates | Adds the missing automated tests to CI | Pass |
| Constraints | `go test` only; no manual binary build | Pass |

Re-check after design: unchanged, all pass.

## Project Structure

### Documentation (this feature)

```text
specs/001-command-unit-tests/
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/command-tests.md
└── tasks.md          # created by /speckit-tasks
```

### Source Code (repository root)

```text
tests/cli/
├── harness_test.go   # TestMain, subprocess runner, isolation, fake HTTP, golden files
├── check_test.go     # check, check init, ci-github init
├── lookup_test.go    # list *, category, tag, product *
├── export_test.go    # export sqlite, export duckdb
├── cache_test.go     # cache *
├── info_test.go      # about, version
└── testdata/
    ├── api/          # reference responses
    ├── stacks/       # input stack files
    └── golden/       # expected machine-readable output

.github/workflows/test.yml   # new: Linux, macOS, Windows matrix
.gitattributes               # new: LF line endings for test data and templates
.gitignore                   # add the DuckDB extension cache
CONTRIBUTING.md              # how to run the tests
```

**Structure Decision**: One test package outside `cmd/`, because every test goes through the
root command (`cmd.Execute`) as a user does.

## Risks and Follow-ups

- **DuckDB SQLite extension** (FR-004): `export sqlite` needs a ~54 MB extension that
  DuckDB downloads itself. The harness installs it once into a gitignored directory; that
  first run needs network. Verified on Linux: once installed it loads and attaches without
  download, and the command's unchanged `INSTALL` step makes no network connection. Not
  verified on macOS or Windows; if either one accesses the network, find another method
  before the feature is considered complete.
- **Windows/macOS**: nothing was run there. CGO builds of the tests are expected to work on
  GitHub runners and must be confirmed by the first CI run.
- **Existing defects**: handled per FR-009 (targeted skip with a bug link).
- **Merge blocking** (FR-008): a maintainer must mark the three test jobs as required in
  branch protection; this cannot be done from a file in the repository.

## Complexity Tracking

No constitution violations.
