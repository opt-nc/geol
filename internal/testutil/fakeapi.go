// Package testutil provides the offline test harness for geol: a fake endoflife.date API
// serving frozen fixtures, an isolated geol config directory, golden files and known-bug
// markers. It must only be imported from _test.go files.
package testutil

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// FixturesDir returns the absolute path of the frozen endoflife.date API v1 fixtures
// (refreshed with scripts/refresh_test_fixtures.py).
func FixturesDir() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "testdata", "api")
}

// FakeAPI is an httptest.Server mimicking the endoflife.date API v1: a request to
// /products/postgresql/releases/14 serves testdata/api/products/postgresql/releases/14.json,
// unknown paths answer 404 like the real API.
type FakeAPI struct {
	*httptest.Server

	mu       sync.Mutex
	statuses map[string]int
	hits     []string
}

// NewFakeAPI starts a FakeAPI. The caller must Close it.
func NewFakeAPI() *FakeAPI {
	api := &FakeAPI{statuses: map[string]int{}}
	api.Server = httptest.NewServer(http.HandlerFunc(api.serve))
	return api
}

// BaseURL returns the value to assign to utilities.APIUrl (with a trailing slash).
func (a *FakeAPI) BaseURL() string {
	return a.URL + "/"
}

// FailWith makes every request to path (e.g. "products/postgresql") answer with status.
func (a *FakeAPI) FailWith(path string, status int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.statuses[strings.Trim(path, "/")] = status
}

// Hits returns the paths requested so far, in order.
func (a *FakeAPI) Hits() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.hits...)
}

func (a *FakeAPI) serve(w http.ResponseWriter, r *http.Request) {
	path := strings.Trim(r.URL.Path, "/")

	a.mu.Lock()
	a.hits = append(a.hits, path)
	status, failing := a.statuses[path]
	a.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	if failing {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"message":"fake API failure"}`))
		return
	}

	// Only serve files inside the fixtures directory (no "..", no absolute paths).
	file := filepath.FromSlash(path) + ".json"
	if strings.Contains(path, "..") || !filepath.IsLocal(file) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"Not found"}`))
		return
	}
	data, err := os.ReadFile(filepath.Join(FixturesDir(), file))
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"Not found"}`))
		return
	}
	_, _ = w.Write(data)
}

// WriteProductsCache writes geol's products cache (<configHome>/geol/products.json) from the
// fixtures, in the format produced by utilities.FetchAndSaveProducts. A fresh cache keeps geol
// from refreshing it (and from calling GitHub) during tests.
func WriteProductsCache(configHome string) error {
	data, err := os.ReadFile(filepath.Join(FixturesDir(), "products.json"))
	if err != nil {
		return err
	}
	var resp struct {
		Result []struct {
			Name    string   `json:"name"`
			Aliases []string `json:"aliases"`
		} `json:"result"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return err
	}
	products := map[string][]string{}
	for _, p := range resp.Result {
		products[p.Name] = append([]string{p.Name}, p.Aliases...)
	}
	out, err := json.MarshalIndent(map[string]any{"products": products}, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Join(configHome, "geol")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "products.json"), out, 0o644)
}
