package testutil

import "testing"

// KnownBug marks a test reproducing an open bug. While the bug is still present
// (stillBroken), the test is skipped with a link to the issue, so it shows up in the
// report without blocking CI. Once the bug is fixed, the test fails to remind the fixer
// to remove the marker and turn it into a regular assertion.
func KnownBug(t testing.TB, issue int, stillBroken bool, details string) {
	t.Helper()
	if stillBroken {
		t.Skipf("known bug https://github.com/opt-nc/geol/issues/%d is still present: %s", issue, details)
	}
	t.Fatalf("bug https://github.com/opt-nc/geol/issues/%d looks fixed (%s): remove the testutil.KnownBug marker", issue, details)
}
