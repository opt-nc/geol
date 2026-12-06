package testutil

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/opt-nc/geol/v2/utilities"
)

// RefDate is the fixed reference date used by tests instead of time.Now(): the day the
// #611 reproduction was written, a few days before the fixtures were frozen.
var RefDate = time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC)

// Date parses a YYYY-MM-DD date, failing the test on error.
func Date(t testing.TB, s string) time.Time {
	t.Helper()
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		t.Fatalf("invalid date %q: %v", s, err)
	}
	return d
}

// IsolateConfig points geol's config/cache directory (os.UserConfigDir) to a temporary
// directory and returns it. Uses t.Setenv, so the test must not call t.Parallel.
func IsolateConfig(t testing.TB) string {
	t.Helper()
	home := t.TempDir()
	configHome := filepath.Join(home, ".config")
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", configHome)
	return configHome
}

// UseFakeAPI starts a FakeAPI, points utilities.APIUrl to it, isolates geol's config
// directory and seeds the products cache through utilities.FetchAndSaveProducts.
// utilities.APIUrl is a global: tests using it must not call t.Parallel.
func UseFakeAPI(t testing.TB) *FakeAPI {
	t.Helper()
	IsolateConfig(t)

	api := NewFakeAPI()
	t.Cleanup(api.Close)

	previous := utilities.APIUrl
	utilities.APIUrl = api.BaseURL()
	t.Cleanup(func() { utilities.APIUrl = previous })

	if err := utilities.FetchAndSaveProducts(nil); err != nil {
		t.Fatalf("seeding products cache from the fake API: %v", err)
	}
	return api
}
