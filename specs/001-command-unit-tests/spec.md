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
   missing cache is verified.
2. **Given** an existing cache, **When** `cache refresh` and `cache clear` are tested,
   **Then** the update and the removal are verified.
3. **Given** a known version, **When** `version` and `about` are tested, **Then** the
   expected information is present.

### Edge Cases

- The data source is unreachable or returns an invalid response.
- The cache is missing, empty or corrupted.
- Arguments are missing or extra, or options are incompatible.
- The destination of a generated file already exists or is not writable.
- A result list is empty.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: Each of the 18 commands MUST have at least one success-case test that runs the
  command with its arguments, as a user does, and verifies its output, produced files and
  success or failure. Separate tests of internal functions are not required.
- **FR-002**: Each command that can fail (invalid argument, missing data, unreachable
  source) MUST have at least one error test verifying the message and the failure.
- **FR-003**: Each option that changes a command's result MUST be covered by at least one
  test.
- **FR-004**: Tests MUST run without network access, using reference data versioned in the
  repository.
- **FR-005**: Tests MUST NOT read or modify the contributor's cache or personal files.
- **FR-006**: Tests MUST give the same result regardless of execution order and current
  date.
- **FR-007**: Contributors MUST be able to run all tests, or those of a single command, with
  one documented command.
- **FR-008**: Tests MUST run automatically on every pull request on Linux, macOS and Windows,
  and block merging when they fail on any of them.
- **FR-009**: This work MUST NOT change the visible behavior of the commands. Defects found
  are reported and handled separately. A test that reveals an existing defect MUST be
  skipped only on the affected systems, with a link to the bug report.
- **FR-010**: Tests MUST compare machine-readable output and generated files exactly with a
  reference. For decorated terminal output, they MUST check key information only (names,
  statuses, messages), not colors, spacing or borders.
- **FR-011**: Tests MUST verify the non-interactive output of each command, as seen by
  scripts and pipelines. Displays shown only in an interactive terminal are out of scope.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: 18 of 18 commands have tests, and all of them pass on Linux, macOS and Windows,
  except those skipped with a linked bug report (FR-009).
- **SC-002**: The whole test suite runs in under 60 seconds on a development machine,
  excluding the first run.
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
