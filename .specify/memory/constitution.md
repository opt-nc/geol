<!--
Sync Impact Report
- Version change: (unfilled template) → 1.0.0
- Modified principles: none renamed (all principles newly defined)
- Added sections: Core Principles I–V, Technical Constraints, Development Workflow, Governance
- Removed sections: none
- Follow-up TODOs:
  - Ratification date set to the first commit date (2025-08-11) as a proxy; confirm with
    maintainers.
-->

# geol Constitution

## Core Principles

### I. Terminal-First UX

`geol` MUST deliver a first-class command-line experience, at least on par with
`hugovk/norwegianblue`. Output MUST be readable for humans by default and MUST offer
machine-readable formats (e.g. JSON) where relevant. Errors MUST go to stderr and use
non-zero exit codes. Rationale: the CLI is the product; UX is its main differentiator.

### II. endoflife.date Is the Data Source

EOL data MUST come from the endoflife.date API (or its local cache). The CLI MUST NOT
duplicate or invent lifecycle data. Cache behaviour MUST be explicit and degrade gracefully
when the network is unavailable. Rationale: correctness of EOL information is the core value.

### III. The CLI Is the Source of Truth

`geol` owns defaults, thresholds, and status semantics. Downstream integrations
(e.g. `opt-nc/geol-action`, CI helpers) MUST inherit CLI defaults, forward options only
when explicitly set, and MUST NOT reimplement thresholds or statuses. Rationale: a single
definition prevents divergent behaviour across tools.

### IV. Safe, Simple Delivery

Releases MUST be automated (GoReleaser, container image, Homebrew tap) and versioned with
Semantic Versioning. Commits MUST follow Conventional Commits. Dependencies MUST be
scanned (osv-scanner) and kept current. New dependencies and abstractions MUST be justified
(YAGNI). Rationale: easier and safer delivery is an explicit project goal.

### V. Quality Gates

Code MUST pass `golangci-lint` and existing tests before merge. New behaviour and bug
fixes MUST include focused tests where practical. Breaking CLI changes (flags, output
formats, exit codes) MUST be documented and trigger a MAJOR version bump. Rationale:
users script against `geol`, so stability matters.

## Technical Constraints

- Language: Go (version pinned in `go.mod`); module path `github.com/opt-nc/geol/v2`.
- CLI stack: cobra with the Charm libraries (fang, bubbletea, lipgloss, glamour).
- Contributors MUST try the CLI with `go run .`; documentation and suggested commands
  MUST NOT require building binaries manually.
- Task automation lives in `Taskfile.yml`; user-facing changes MUST update the docs.

## Development Workflow

- Work happens through pull requests reviewed against this constitution.
- Commit messages and PR titles MUST follow Conventional Commits.
- User-facing changes MUST update `README.md` and/or the website docs.
- CI (lint, security scan, container test) MUST be green before merge.
- Follow `CONTRIBUTING.md` and `CODE_OF_CONDUCT.md`.

## Governance

This constitution supersedes other practices. Amendments require a pull request describing
the change and rationale, maintainer approval, and a migration note when existing code is
affected. Versioning follows Semantic Versioning: MAJOR for incompatible principle removals
or redefinitions, MINOR for new or materially expanded principles, PATCH for clarifications.
All PRs and reviews MUST verify compliance; deviations MUST be justified in the PR.

**Version**: 1.0.0 | **Ratified**: 2025-08-11 | **Last Amended**: 2026-12-31
