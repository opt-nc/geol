# Coverage and Reliability Checklist: Unit Tests for All Commands

**Purpose**: Author self-check for blocking requirement gaps before `/speckit-tasks`
**Created**: 2026-12-31
**Feature**: [spec.md](../spec.md) | [plan.md](../plan.md) | [contract](../contracts/command-tests.md)

**Review Ownership**: This checklist is a reviewer-owned requirements-quality review artifact.
Mark an item `[x]` only when the reviewer determines the requirements-quality criterion is
satisfied.

**Marker Semantics**: `[x]` means the criterion has been reviewed and satisfied for requirements
quality. It does not mean implementation work is complete.

## Command, Option and Error Coverage

- [x] CHK001 Is there an agreed way to decide which options "change a command's result", so that the option lists in the contract can be judged complete? [Clarity, Spec §FR-003, Contract]
- [x] CHK002 Is it defined which commands "can fail", including whether `about` and `version` need error cases when the latest-release lookup is unavailable? [Ambiguity, Spec §FR-002, Contract]
- [x] CHK003 Are the "empty result list" edge cases assigned to specific commands in the contract? [Gap, Spec §Edge Cases]
- [x] CHK004 Is it specified which commands need missing-cache, stale-cache and corrupted-cache cases, beyond `cache status`? [Coverage, Spec §Edge Cases, Contract]
- [x] CHK005 Are requirements for extra arguments and incompatible options defined for every command where they apply? [Coverage, Spec §Edge Cases]
- [x] CHK006 Are expectations for `check` without `--date` defined, given that every planned case passes a fixed date? [Gap, Spec §FR-003, §FR-006]
- [x] CHK007 Is "key information" for decorated output identified precisely enough for each command to tell a sufficient assertion from a weak one? [Measurability, Spec §FR-010]

## Requirement Consistency

- [x] CHK008 Is "tests run without network access, using versioned reference data" consistent with the planned first-run download of the DuckDB SQLite extension? [Conflict, Spec §FR-004, Plan §Risks]
- [x] CHK009 Is "compare exactly with a reference" reconciled with comparing databases and Parquet by content and leaving out dates and durations? [Consistency, Spec §FR-010, Research §5–6]
- [x] CHK010 Is it clear whether SC-001 is met when a command's only success case is skipped for an existing defect? [Ambiguity, Spec §FR-001, §FR-009, §SC-001]
- [x] CHK011 Are "internal adjustments are allowed" and the plan's "no production code changes" intentionally aligned? [Consistency, Spec §Assumptions, Plan §Summary]

## Reliability and Cross-Platform

- [x] CHK012 Are expected differences between systems (path separators, line endings, file locations) addressed for exact comparisons? [Coverage, Spec §FR-008, §FR-010]
- [x] CHK013 Is the "destination is not writable" case defined in a way that is achievable on all three systems? [Clarity, Spec §Edge Cases, §FR-008]
- [x] CHK014 Is it specified which files and environment settings count as "personal" and must be isolated on each system? [Clarity, Spec §FR-005, §SC-004]
- [x] CHK015 Are the reference machine and "first run" defined well enough to measure the 60-second limit, and does the limit apply to CI? [Measurability, Spec §SC-002]

## Dependencies and Assumptions

- [x] CHK016 Is the unverified assumption that `export sqlite` stays offline once its extension is installed recorded with a fallback? [Assumption, Plan §Risks, Spec §SC-003]
- [x] CHK017 Is responsibility for making the three test jobs required assigned, so that "block merging" has a clear acceptance condition? [Dependency, Spec §FR-008, Plan §Risks]
- [x] CHK018 Is it specified who reports an existing defect, where, and what a skipped test must reference? [Completeness, Spec §FR-009]
- [x] CHK019 Are requirements defined for keeping reference data faithful to the real data source's response shape, given that real-source tests are out of scope? [Gap, Spec §Assumptions, Data Model]

## Notes

- Mark items `[x]` only after review confirms the requirement-quality criterion is satisfied
- Leave items unchecked when they still require clarification, correction, or reviewer evaluation
- `/speckit-implement` reads checklist checkbox state as a gate and must not modify markers
- `checklists/requirements.md` has a separate built-in lifecycle maintained by `/speckit-specify` and `/speckit-clarify`
- Add comments or findings inline
- Items are numbered sequentially for easy reference
