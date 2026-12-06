First try refore full work.

## 🧪 Tests

- every fix comes with a test reproducing the bug, every feature with its tests
- run `task test` (and `task coverage`) before opening a PR: tests are offline, see the README "🧪 Tests" section
- a test reproducing a still-open bug uses `testutil.KnownBug(t, <issue>, …)`
