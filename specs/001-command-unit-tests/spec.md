# Feature Specification: Unit Tests for All Commands

**Feature Branch**: `001-command-unit-tests`

**Created**: 2026-12-31

**Status**: Draft

**Input**: User description: "Create unit tests for all commands" (translated from French)

## Clarifications

### Session 2026-12-31

- Q: Should each test run a command the way a user does, or test the internal functions behind it? → A: Run each command with its arguments and check its output, files and success or failure.
- Q: How closely should the tests check what a command prints? → A: Exact match for machine-readable output and generated files, key information only for decorated terminal output.
- Q: On which operating systems must the tests pass for every pull request? → A: Linux, macOS and Windows.
- Q: Should the tests also cover what appears only in an interactive terminal? → A: No, test only the non-interactive output seen by scripts and pipelines.
- Q: When a new test reveals an existing bug, what should happen to that test? → A: Skip it on the affected system, with a link to a bug report.

## User Scenarios & Testing *(mandatory)*

The users of this feature are `geol` contributors and maintainers.

Commands in scope (18). The bare `export` and `ci-github` forms are alternative entry points
of `export duckdb` and `ci-github init`, and are tested with them.

| Group | Commands |
|-------|----------|
| Lookup | `list products`, `list categories`, `list tags`, `category`, `tag`, `product`, `product describe`, `product extended` |
| End-of-life checks | `check`, `check init`, `ci-github init` |
| Export | `export sqlite`, `export duckdb` |
| Cache | `cache status`, `cache refresh`, `cache clear` |
| Information | `about`, `version` |

### User Story 1 - Protect end-of-life checks (Priority: P1)

A contributor changes `geol` and immediately knows whether `check`, `check init` or
`ci-github init` no longer behave as before.

**Why this priority**: These commands are used in scripts and pipelines, where a regression
blocks deliveries or wrongly lets them through.

**Independent Test**: Run the tests for these three commands alone, then confirm that a
deliberate change to a status, exit code or generated file makes them fail.

**Acceptance Scenarios**:

1. **Given** a stack containing an end-of-life product, **When** the `check` tests run,
   **Then** they verify the reported status and the command result.
2. **Given** a missing or invalid stack file, **When** the tests run, **Then** they verify
   the error message and the command failure.
3. **Given** an empty directory, **When** the `check init` and `ci-github init` tests run,
   **Then** they verify the created files and their content.

---

### User Story 2 - Protect lookups and exports (Priority: P2)

A contributor verifies that lookup and export commands return the right data in the offered
formats.

**Why this priority**: This is everyday usage. An error is visible but less blocking than a
failing pipeline check.

**Independent Test**: Run the lookup and export tests alone against a known reference
dataset.

**Acceptance Scenarios**:

1. **Given** reference data, **When** a lookup command is tested, **Then** the expected
   items appear in the output.
2. **Given** an unknown product, category or tag, **When** the command is tested, **Then**
   the expected error or message is verified.
3. **Given** reference data, **When** an export is tested, **Then** the produced file
   contains the expected data and an existing file is not overwritten without an explicit
   request.

---

### User Story 3 - Protect cache and information commands (Priority: P3)

A contributor verifies cache management and information commands.

**Why this priority**: These are low-risk support commands.

**Independent Test**: Run the tests for these five commands in a clean environment.

**Acceptance Scenarios**:

1. **Given** no cache, **When** `cache status` is tested, **Then** the message reporting the
   missing cache and the creation of the cache are verified.
2. **Given** an existing cache, **When** `cache refresh` and `cache clear` are tested,
   **Then** the update and the removal are verified.
3. **Given** a known version, **When** `version` and `about` are tested, **Then** the
   expected information is present.

### Edge Cases

- The data source is unreachable or returns an invalid response.
- The cache is missing, stale (older than 24 hours) or corrupted: covered on `cache status`
  and `list products`.
- Arguments are missing, or options are incompatible.
- Extra arguments: rejected by `category`, `tag` and `product describe`;
  `check init` reads them as `<id>@<version>` components and rejects malformed ones;
  silently ignored by `list products`, `list categories`, `list tags`, the three `cache`
  commands, `about`, `version`, the two `export` commands and `ci-github init`. Both
  behaviors are tested.
- The destination of a generated file already exists or cannot be written, for `check init`,
  `ci-github init`, `export duckdb` and `export sqlite`. "Cannot be written" is reproduced
  by giving a path inside a regular file (e.g. `notes.txt/result.yaml`).
- A result list is empty (`category`, `tag`, `list products`, `list categories`,
  `list tags`).

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: Each of the 18 commands MUST have at least one success-case test that runs the
  command with its arguments, as a user does, and verifies its output, produced files and
  success or failure. Separate tests of internal functions are not required.
- **FR-002**: Each command that can fail (invalid argument, missing data, unreachable
  source) MUST have at least one error test verifying the message and the failure.
  `about` and `version` have no failure case: for `version`, only the printed version number
  is checked, not the latest-release message.
- **FR-003**: Every command-specific flag MUST be covered by at least one test, and the
  global `--log-level` flag by one test overall. Each group of mutually exclusive flags MUST
  have one rejection test. Command aliases and the built-in `--help` and `--version` flags
  are out of scope.
- **FR-004**: Tests MUST run without network access, using reference data versioned in the
  repository. The only exception is a one-time setup download of build dependencies (Go
  modules and the DuckDB SQLite extension), kept in a directory ignored by Git.
- **FR-005**: Tests MUST NOT read or modify the contributor's cache or personal files: the
  home directory (including `~/.duckdb`), the configuration directory holding the `geol`
  cache, files in the directory where the tests are started (e.g. `.geol.yaml`), and
  environment variables that change results. Commands run with a temporary home and working
  directory and a neutral environment.
- **FR-006**: Tests MUST give the same result regardless of execution order and current
  date. At least one `check` test MUST run without `--date`, using dates far enough in the
  past and future for the statuses never to change, and checking statuses only.
- **FR-007**: Contributors MUST be able to run all tests, or those of a single command, with
  one documented command.
- **FR-008**: Tests MUST run automatically on every pull request on Linux, macOS and Windows,
  and block merging when they fail on any of them. A repository maintainer MUST mark the
  three test jobs as required in branch protection after their first successful run; the
  feature is not complete until this is done.
- **FR-009**: This work MUST NOT change the visible behavior of the commands. Defects found
  are reported and handled separately. A test that reveals an existing defect MUST be
  skipped only on the affected systems, with a link to the bug report. The test author
  opens that report as a GitHub issue in `opt-nc/geol`, giving the command, the affected
  system and reproduction steps; the skip message shows the issue link and the system.
  Known exception (maintainer decision, no issue filed yet): `geol check` documents exit
  code 1 for `--strict` violations and file-level errors but exits with 255. Tests expect
  the current 255 and are not skipped.
- **FR-010**: Tests MUST compare machine-readable output and generated files exactly with a
  reference. Database and Parquet files are compared by content (tables, columns and rows,
  ignoring row order). Values that change on each run, such as creation dates and durations,
  are excluded. For decorated terminal output, they MUST check key information only (names,
  statuses, messages), not colors, spacing or borders. Each piece of information MUST be
  checked in its place: a status on the same line as its component, counts with their
  values, and error messages naming the offending value. Before comparing, tests MUST
  neutralize differences between systems in line endings, path separators and the location
  of the configuration directory; no other difference is tolerated.
- **FR-011**: Tests MUST verify the non-interactive output of each command, as seen by
  scripts and pipelines. Displays shown only in an interactive terminal are out of scope.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: 18 of 18 commands have tests, and all of them pass on Linux, macOS and Windows,
  except those skipped with a linked bug report (FR-009). Every command has at least one
  success test that passes on all three systems: if its only success test is skipped, the
  feature is not complete until the defect is fixed in a separate pull request.
- **SC-002**: The whole test suite runs in under 60 seconds on a contributor's machine,
  excluding compilation and the one-time setup download (FR-004). In CI the limit is
  indicative only.
- **SC-003**: 10 consecutive runs without network give 10 identical results.
- **SC-004**: After a run, no personal file of the contributor has been created, modified or
  deleted.
- **SC-005**: Every failure identifies the command and scenario concerned.

## Assumptions

- "All commands" means the 18 commands above. Automatically generated help and shell
  completion are out of scope.
- No code coverage percentage is imposed. Coverage targets commands, their options and their
  errors.
- Internal adjustments to make commands testable are allowed, with no behavior change
  (FR-009).
- End-to-end tests against the real data source are out of scope.
- Reference data is taken from real API responses, trimmed to a few products, with its
  source and capture date recorded. Values such as dates may be edited for the scenarios.
  It is updated when `geol` adapts to an API change.
