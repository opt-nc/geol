# Tasks: Unit Tests for All Commands

**Input**: Design documents from `specs/001-command-unit-tests/`

**Prerequisites**: [plan.md](./plan.md), [spec.md](./spec.md), [research.md](./research.md),
[data-model.md](./data-model.md), [contracts/command-tests.md](./contracts/command-tests.md),
[quickstart.md](./quickstart.md)

**Organization**: Tasks are grouped by user story. The tests are the deliverable of this
feature.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependency on an unfinished task)
- **[Story]**: US1, US2 or US3 (see spec.md)

## Rules for every test task

- Expected values come from current behavior. No production code change (spec FR-009).
- One top-level test per command, one subtest per case, named after the scenario
  (contracts, "Run contract"; spec SC-005). The cases are the command's row in the contract,
  including its extra-argument case.
- Compare output as required by spec FR-010: golden files for JSON, CSV and generated files,
  content comparison for databases and Parquet, and in-place checks for decorated output.
- Review each golden file written with `-update` before keeping it.
- If a test reveals a defect, follow spec FR-009: ask the user before publishing the GitHub
  issue, then skip only on the affected systems with the issue link in the message.

## Phase 1: Setup

- [X] T001 [P] Create `.gitattributes` forcing LF line endings for `tests/cli/testdata/**`,
  and verify no existing tracked file is renormalized (`git status`)
- [X] T002 [P] Add `tests/cli/.duckdb-cache/` to `.gitignore`, and make sure the existing
  `*.duckdb` and `*.sqlite` patterns hide no file under `tests/cli/testdata/`

## Phase 2: Foundational (blocks all user stories)

**Purpose**: Shared runner, isolation and reference data.

- [X] T003 Create `tests/cli/harness_test.go` (package `cli_test`) with the runner from
  research.md §1: `TestMain` detects a marker environment variable, sets the
  `utilities.Version`, `Commit`, `Date`, `BuiltBy`, `GoVersion`, `PlatformOs` and
  `PlatformArch` variables to fixed values (see `main.go`), sets `os.Args` and calls
  `cmd.Execute()`. The run helper takes `data-model.md` `Command case.args` and
  `Command case.setup`, and returns `Command case.exit code`, `Command case.stdout / stderr`.
  Declare the `-update` flag
- [X] T004 In `tests/cli/harness_test.go`, add isolation per research.md §4 and spec FR-005:
  temporary home and working directory, a child environment built from scratch with
  `GLAMOUR_STYLE=notty`, and a helper returning the `geol` configuration directory for
  Linux, macOS and Windows
- [X] T005 In `tests/cli/harness_test.go`, replace `http.DefaultTransport` in the child with
  one serving `tests/cli/testdata/api/`, where any unlisted URL returns an error. Support
  per-case route overrides: 404, 500, invalid JSON, empty result list, connection error
  (`data-model.md` `Reference dataset` rules)
- [X] T006 [P] Create `tests/cli/testdata/api/` responses for every URL requested in
  `cmd/` and `utilities/` (products, one product, one release, categories, tags, one
  category, one tag, GitHub latest release, raw product Markdown), trimmed from real
  responses with source URL and capture date in `tests/cli/testdata/api/README.md`. Satisfy
  `data-model.md` `Reference dataset.Products`, `Reference dataset.Releases`,
  `Reference dataset.Tags, categories`, `Reference dataset.Markdown pages` and
  `Reference dataset.GitHub release`, including the 2999 releases and a product for
  `product extended` whose dates are only long past, in 2999 or absent
- [X] T007 In `tests/cli/harness_test.go`, add the comparison helpers: golden file match with
  `-update`, normalization limited to line endings, path separators and configuration
  directory, exclusion of values that vary between runs (creation dates, durations, cache
  modification time) (spec FR-010), same-line assertion for decorated output, and checks on
  `data-model.md` `Command case.files` (created, unchanged, removed). Failures name
  `Command case.name`
- [X] T008 In `tests/cli/harness_test.go`, add cache seeding for `data-model.md`
  `Cache states.missing`, `Cache states.fresh`, `Cache states.stale` and
  `Cache states.corrupted`; build fresh files by running `cache refresh` against the fake
  source
- [X] T009 Validate the foundation with temporary cases in `tests/cli/harness_test.go`
  (a successful command, a failing command, an unlisted URL), run `go test ./tests/cli`,
  confirm your own `geol` configuration directory is unchanged, then remove the temporary
  cases

**Checkpoint**: A command runs in isolation against the reference data.

## Phase 3: User Story 1 - Protect end-of-life checks (Priority: P1) 🎯 MVP

**Goal**: A regression in `check`, `check init` or `ci-github init` is detected.

**Independent Test**: `go test ./tests/cli -run 'TestCheck|TestCiGithubInit'` passes, and a
temporary change to a status, exit code or generated file makes it fail.

- [X] T010 [P] [US1] Create input stacks in `tests/cli/testdata/stacks/`: all OK, warning,
  end-of-life with strict, unknown product, invalid YAML, missing keys, and far past/2999
  releases for the case without `--date`
- [X] T011 [US1] Write `TestCheck` success and option cases in `tests/cli/check_test.go`,
  with golden files in `tests/cli/testdata/golden/check/`; read Parquet back and compare
  rows; the case without `--date` checks statuses only (spec FR-006)
- [X] T012 [US1] Add the `TestCheck` error and exit-code cases (codes 1 and 2) to
  `tests/cli/check_test.go`
- [X] T013 [US1] Write `TestCheckInit` in `tests/cli/check_test.go` with golden files in
  `tests/cli/testdata/golden/check_init/`; include a success case with `<id>@<version>`
  arguments and an error case with a malformed one; the unwritable destination is a path
  inside a regular file
- [X] T014 [US1] Write `TestCiGithubInit` in `tests/cli/check_test.go`, covering both
  `ci-github init` and `ci-github`, with golden files in
  `tests/cli/testdata/golden/ci_github/`
- [X] T015 [US1] Run the independent test; temporarily change a `check` status label in
  `cmd/check/check.go`, confirm `TestCheck` fails and names the case, then revert and
  confirm `git diff cmd/` is empty

**Checkpoint**: MVP complete.

## Phase 4: User Story 2 - Protect lookups and exports (Priority: P2)

**Goal**: Lookups and exports return the right data in the offered formats.

**Independent Test**:
`go test ./tests/cli -run 'TestList|TestCategory|TestTag|TestProduct|TestExport'` passes.

- [X] T016 [P] [US2] Write `TestListProducts` in `tests/cli/lookup_test.go`, including the
  missing, stale and corrupted cache cases, with golden files in
  `tests/cli/testdata/golden/lookup/`
- [X] T017 [US2] Write `TestListCategories` and `TestListTags` in
  `tests/cli/lookup_test.go`
- [X] T018 [US2] Write `TestCategory` and `TestTag` in `tests/cli/lookup_test.go`
- [X] T019 [US2] Write `TestProduct` in `tests/cli/lookup_test.go`
- [X] T020 [US2] Write `TestProductDescribe` in `tests/cli/lookup_test.go`
- [X] T021 [US2] Write `TestProductExtended` in `tests/cli/lookup_test.go`, including the
  `--all` with `--number` rejection; use only products whose dates cannot change state over
  time (`data-model.md` `Reference dataset` rules)
- [X] T022 [P] [US2] Write `TestExportDuckdb` in `tests/cli/export_test.go`, covering both
  `export` and `export duckdb`; compare tables, columns and rows ignoring order, excluding
  creation dates and durations
- [X] T023 [US2] In `tests/cli/harness_test.go`, add the DuckDB SQLite extension setup from
  research.md §3: install once into `tests/cli/.duckdb-cache/`, copy into the test home
  under `.duckdb/extensions/`, and fail with a clear message if the first install has no
  network
- [X] T024 [US2] Write `TestExportSqlite` in `tests/cli/export_test.go` (depends on T023),
  comparing content as in T022
- [X] T025 [US2] Run the independent test on `tests/cli/lookup_test.go` and
  `tests/cli/export_test.go`

**Checkpoint**: User Stories 1 and 2 pass independently.

## Phase 5: User Story 3 - Protect cache and information commands (Priority: P3)

**Goal**: Cache management and information commands are protected.

**Independent Test**: `go test ./tests/cli -run 'TestCache|TestAbout|TestVersion'` passes.

- [X] T026 [P] [US3] Write `TestCacheStatus`, `TestCacheRefresh` and `TestCacheClear` in
  `tests/cli/cache_test.go`; cover the global `--log-level` flag once in `TestCacheStatus`
- [X] T027 [P] [US3] Write `TestAbout` and `TestVersion` in `tests/cli/info_test.go`; for
  `version`, assert only the printed version number
- [X] T028 [US3] Run the independent test on `tests/cli/cache_test.go` and
  `tests/cli/info_test.go`

**Checkpoint**: All 18 commands have tests.

## Phase 6: Polish and cross-cutting concerns

- [X] T029 [P] Create `.github/workflows/test.yml`: on pull requests, Linux, macOS and
  Windows matrix, `CGO_ENABLED=1`, `go-version-file: go.mod`, actions pinned by commit SHA
  as in the other workflows, cache for `tests/cli/.duckdb-cache/`, run
  `go test -shuffle=on ./tests/cli`
- [X] T030 [P] Document the three commands of the run contract, the first-run network need
  and golden file updates in `CONTRIBUTING.md`
- [X] T031 Compare the flags declared in `cmd/` and the contract rows with the cases in
  `tests/cli/`: every command-specific flag and every mutually exclusive group is covered
  (spec FR-003)
- [X] T032 Run `gofmt -l tests/` and `golangci-lint run ./tests/...`; fix findings
- [X] T033 Run the [quickstart.md](./quickstart.md) scenarios: 18 commands, under 60 s,
  10 shuffled runs without network with identical results, configuration directory,
  `~/.duckdb` and working tree unchanged. Report any scenario that cannot be run on this
  machine
- [ ] T034 After the pull request is opened, confirm the three jobs pass, and that the
  `export sqlite` tests make no network access on macOS and Windows; if they do, find
  another method (plan.md, "Risks")
- [ ] T035 Manual, repository maintainer: mark the three jobs of
  `.github/workflows/test.yml` as required in branch protection (spec FR-008)

## Dependencies and execution order

- Phase 1 → Phase 2 → user stories → Phase 6.
- T003 → T004 → T005 → T007 → T008 → T009. T006 can run alongside them and must be done
  before T008.
- US1, US2 and US3 are independent of each other once Phase 2 is done.
- Tasks writing the same test file run in order.
- T034 needs T029 and an open pull request; T035 needs T034.

## Parallel opportunities

- Phase 1: T001 and T002.
- Phase 2: T006 alongside the harness tasks.
- US1: T010 before the test cases; `check_test.go` tasks are sequential.
- US2: `lookup_test.go` (T016–T021) alongside `export_test.go` (T022–T024).
- US3: T026 alongside T027.
- Phase 6: T029 and T030.

```text
# US2, two workers
Worker A: T016 → T021 in tests/cli/lookup_test.go
Worker B: T022 → T024 in tests/cli/export_test.go and tests/cli/harness_test.go
```

## Implementation strategy

1. **MVP**: Phases 1 to 3, then stop and validate the three end-of-life commands.
2. Add US2, validate, then US3.
3. Finish with CI and documentation. The feature is complete only after T035.
