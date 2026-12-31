// Package cli_test runs every geol command the way a user would: in a separate
// process, with a temporary home directory and reference data instead of the network.
package cli_test

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/opt-nc/geol/v2/cmd"
	"github.com/opt-nc/geol/v2/utilities"
)

const (
	childEnv  = "GEOL_TEST_CHILD"
	apiDirEnv = "GEOL_TEST_API"
	routesEnv = "GEOL_TEST_ROUTES"

	testVersion = "1.2.3"

	apiURL          = "https://endoflife.date/api/v1/"
	markdownURL     = "https://raw.githubusercontent.com/endoflife-date/endoflife.date/refs/heads/master/products/"
	githubLatestURL = "https://api.github.com/repos/opt-nc/geol/releases/latest"
)

// Route overrides replacing the reference response of one URL.
const (
	notFound        = "404"
	serverError     = "500"
	invalidJSON     = "invalid"
	emptyResult     = "empty"
	connectionError = "connection"
)

var update = flag.Bool("update", false, "rewrite golden files")

func TestMain(m *testing.M) {
	if os.Getenv(childEnv) == "1" {
		runGeol()
		os.Exit(0)
	}
	flag.Parse()
	os.Exit(m.Run())
}

// runGeol is the child process: it behaves like the geol binary.
func runGeol() {
	transport := &fakeTransport{dir: os.Getenv(apiDirEnv)}
	if err := json.Unmarshal([]byte(os.Getenv(routesEnv)), &transport.overrides); err != nil {
		fmt.Fprintln(os.Stderr, "invalid route overrides:", err)
		os.Exit(100)
	}
	http.DefaultTransport = transport

	utilities.Version = testVersion
	utilities.Commit = "abc1234"
	utilities.Date = "2026-01-02"
	utilities.BuiltBy = "tests"
	utilities.GoVersion = "go-test"
	utilities.PlatformOs = "testos"
	utilities.PlatformArch = "testarch"

	os.Args = append([]string{"geol"}, os.Args[1:]...)
	cmd.Execute()
}

type fakeTransport struct {
	dir       string
	overrides map[string]string
}

func (f *fakeTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	url := req.URL.String()
	switch f.overrides[url] {
	case connectionError:
		return nil, errors.New("simulated connection error")
	case notFound:
		return response(req, http.StatusNotFound, []byte("Not Found")), nil
	case serverError:
		return response(req, http.StatusInternalServerError, []byte("Server Error")), nil
	case invalidJSON:
		return response(req, http.StatusOK, []byte("{not json")), nil
	case emptyResult:
		return response(req, http.StatusOK, []byte(`{"result":[]}`)), nil
	}

	var file string
	switch {
	case url == githubLatestURL:
		file = "github-latest.json"
	case strings.HasPrefix(url, markdownURL):
		file = "markdown/" + strings.TrimPrefix(url, markdownURL)
		if _, err := os.Stat(filepath.Join(f.dir, file)); errors.Is(err, fs.ErrNotExist) {
			return response(req, http.StatusNotFound, []byte("Not Found")), nil
		}
	case strings.HasPrefix(url, apiURL):
		path := strings.TrimPrefix(url, apiURL)
		if product, version, ok := strings.Cut(path, "/releases/"); ok {
			return f.release(req, product, version)
		}
		file = path + ".json"
	default:
		return nil, fmt.Errorf("no reference response for %s", url)
	}

	body, err := os.ReadFile(filepath.Join(f.dir, filepath.FromSlash(file)))
	if err != nil {
		return nil, fmt.Errorf("no reference response for %s: %w", url, err)
	}
	return response(req, http.StatusOK, body), nil
}

// release answers products/<name>/releases/<version> from the product file.
func (f *fakeTransport) release(req *http.Request, product, version string) (*http.Response, error) {
	body, err := os.ReadFile(filepath.Join(f.dir, filepath.FromSlash(product)+".json"))
	if err != nil {
		return nil, fmt.Errorf("no reference response for %s: %w", req.URL, err)
	}
	var data struct {
		Result struct {
			Releases []map[string]any `json:"releases"`
		} `json:"result"`
	}
	if err := json.Unmarshal(body, &data); err != nil {
		return nil, err
	}
	for _, release := range data.Result.Releases {
		if release["name"] == version {
			found, err := json.Marshal(map[string]any{"result": release})
			if err != nil {
				return nil, err
			}
			return response(req, http.StatusOK, found), nil
		}
	}
	return response(req, http.StatusNotFound, []byte("Not Found")), nil
}

func response(req *http.Request, status int, body []byte) *http.Response {
	return &http.Response{
		Status:     fmt.Sprintf("%d %s", status, http.StatusText(status)),
		StatusCode: status,
		Proto:      "HTTP/1.1",
		Header:     http.Header{},
		Body:       io.NopCloser(bytes.NewReader(body)),
		Request:    req,
	}
}

// env is the isolated home and working directory of one test case.
type env struct {
	t      *testing.T
	home   string
	work   string
	tmp    string
	routes map[string]string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	root := t.TempDir()
	e := &env{
		t:      t,
		home:   filepath.Join(root, "home"),
		work:   filepath.Join(root, "work"),
		tmp:    filepath.Join(root, "tmp"),
		routes: map[string]string{},
	}
	for _, dir := range []string{e.home, e.work, e.tmp} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return e
}

// configDir is the geol configuration directory, as os.UserConfigDir resolves it in the child.
func (e *env) configDir() string {
	switch runtime.GOOS {
	case "windows":
		return filepath.Join(e.home, "AppData", "Roaming", "geol")
	case "darwin", "ios":
		return filepath.Join(e.home, "Library", "Application Support", "geol")
	default:
		return filepath.Join(e.home, ".config", "geol")
	}
}

func (e *env) environ() []string {
	apiDir, err := filepath.Abs(filepath.Join("testdata", "api"))
	if err != nil {
		e.t.Fatal(err)
	}
	routes, err := json.Marshal(e.routes)
	if err != nil {
		e.t.Fatal(err)
	}
	environ := []string{
		childEnv + "=1",
		apiDirEnv + "=" + apiDir,
		routesEnv + "=" + string(routes),
		"HOME=" + e.home,
		"USERPROFILE=" + e.home,
		"AppData=" + filepath.Join(e.home, "AppData", "Roaming"),
		"LocalAppData=" + filepath.Join(e.home, "AppData", "Local"),
		"XDG_CONFIG_HOME=" + filepath.Join(e.home, ".config"),
		"TMPDIR=" + e.tmp,
		"TMP=" + e.tmp,
		"TEMP=" + e.tmp,
		"GLAMOUR_STYLE=notty",
	}
	for _, name := range []string{"PATH", "SystemRoot", "SystemDrive", "windir", "ComSpec", "PATHEXT"} {
		if value, ok := os.LookupEnv(name); ok {
			environ = append(environ, name+"="+value)
		}
	}
	return environ
}

type result struct {
	args   []string
	code   int
	stdout string
	stderr string
}

var ansi = regexp.MustCompile("\x1b\\[[0-9;]*[a-zA-Z]")

// output is stdout followed by stderr, without terminal escape codes.
func (r result) output() string {
	return ansi.ReplaceAllString(r.stdout+"\n"+r.stderr, "")
}

// run executes "geol args..." in the isolated environment.
func (e *env) run(args ...string) result {
	e.t.Helper()
	executable, err := os.Executable()
	if err != nil {
		e.t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	command := exec.CommandContext(e.t.Context(), executable, args...)
	command.Dir = e.work
	command.Env = e.environ()
	command.Stdout = &stdout
	command.Stderr = &stderr

	r := result{args: args}
	if err := command.Run(); err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			e.t.Fatalf("geol %s: %v", strings.Join(args, " "), err)
		}
		r.code = exitErr.ExitCode()
	}
	r.stdout, r.stderr = stdout.String(), stderr.String()
	return r
}

// ok runs a command that must succeed.
func (e *env) ok(args ...string) result {
	e.t.Helper()
	r := e.run(args...)
	r.wantCode(e.t, 0)
	return r
}

func (r result) wantCode(t *testing.T, code int) {
	t.Helper()
	if r.code != code {
		t.Fatalf("geol %s: exit code %d, want %d\nstdout:\n%s\nstderr:\n%s",
			strings.Join(r.args, " "), r.code, code, r.stdout, r.stderr)
	}
}

// fails runs a command that must exit with an error and report the expected messages.
func (e *env) fails(messages []string, args ...string) result {
	e.t.Helper()
	r := e.run(args...)
	if r.code == 0 {
		e.t.Fatalf("geol %s: exit code 0, want an error\nstdout:\n%s\nstderr:\n%s",
			strings.Join(args, " "), r.stdout, r.stderr)
	}
	r.contains(e.t, messages...)
	return r
}

func (r result) contains(t *testing.T, parts ...string) {
	t.Helper()
	output := r.output()
	for _, part := range parts {
		if !strings.Contains(output, part) {
			t.Errorf("geol %s: output does not contain %q:\n%s", strings.Join(r.args, " "), part, output)
		}
	}
}

func (r result) lacks(t *testing.T, parts ...string) {
	t.Helper()
	output := r.output()
	for _, part := range parts {
		if strings.Contains(output, part) {
			t.Errorf("geol %s: output must not contain %q:\n%s", strings.Join(r.args, " "), part, output)
		}
	}
}

// line checks that one output line, such as a table row, holds all the parts.
func (r result) line(t *testing.T, parts ...string) {
	t.Helper()
	output := r.output()
next:
	for _, line := range strings.Split(output, "\n") {
		for _, part := range parts {
			if !strings.Contains(line, part) {
				continue next
			}
		}
		return
	}
	t.Errorf("geol %s: no line contains all of %q:\n%s", strings.Join(r.args, " "), parts, output)
}

// normalize makes line endings and temporary paths identical on every system.
func (e *env) normalize(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, e.configDir(), "<CONFIG>")
	text = strings.ReplaceAll(text, e.work, "<WORK>")
	return placeholderPath.ReplaceAllStringFunc(text, filepath.ToSlash)
}

var placeholderPath = regexp.MustCompile(`<(CONFIG|WORK)>[^\s"]*`)

// golden compares text with testdata/golden/<name>.
func (e *env) golden(name, text string) {
	e.t.Helper()
	path := filepath.Join("testdata", "golden", filepath.FromSlash(name))
	got := e.normalize(text)
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			e.t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			e.t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		e.t.Fatalf("%v (run with -update to create it)", err)
	}
	if wanted := strings.ReplaceAll(string(want), "\r\n", "\n"); got != wanted {
		e.t.Errorf("output differs from %s\n--- got ---\n%s\n--- want ---\n%s", path, got, wanted)
	}
}

// path resolves a name relative to the working directory.
func (e *env) path(name string) string {
	if filepath.IsAbs(name) {
		return name
	}
	return filepath.Join(e.work, filepath.FromSlash(name))
}

func (e *env) write(name, content string) string {
	e.t.Helper()
	path := e.path(name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		e.t.Fatal(err)
	}
	return path
}

func (e *env) read(name string) string {
	e.t.Helper()
	content, err := os.ReadFile(e.path(name))
	if err != nil {
		e.t.Fatal(err)
	}
	return string(content)
}

func (e *env) wantFile(name, content string) {
	e.t.Helper()
	if got := e.read(name); got != content {
		e.t.Errorf("%s changed: got %q, want %q", name, got, content)
	}
}

func (e *env) wantNoFile(name string) {
	e.t.Helper()
	if _, err := os.Stat(e.path(name)); !errors.Is(err, fs.ErrNotExist) {
		e.t.Errorf("%s must not exist (stat error: %v)", name, err)
	}
}

// stack copies testdata/stacks/<name> to the working directory and returns its file name.
func (e *env) stack(name string) string {
	e.t.Helper()
	content, err := os.ReadFile(filepath.Join("testdata", "stacks", name))
	if err != nil {
		e.t.Fatal(err)
	}
	e.write(name, string(content))
	return name
}

// dumpQuery renders the columns and rows of a query as text, to compare database content.
func dumpQuery(t *testing.T, db *sql.DB, query string) string {
	t.Helper()
	rows, err := db.Query(query)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	columns, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	out.WriteString(strings.Join(columns, "|") + "\n")
	values := make([]any, len(columns))
	pointers := make([]any, len(columns))
	for i := range values {
		pointers[i] = &values[i]
	}
	for rows.Next() {
		if err := rows.Scan(pointers...); err != nil {
			t.Fatal(err)
		}
		cells := make([]string, len(values))
		for i, value := range values {
			switch v := value.(type) {
			case nil:
				cells[i] = "NULL"
			case []byte:
				cells[i] = string(v)
			case time.Time:
				cells[i] = v.UTC().Format("2006-01-02 15:04:05")
			default:
				cells[i] = fmt.Sprint(v)
			}
		}
		out.WriteString(strings.Join(cells, "|") + "\n")
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// duckdbCache holds the DuckDB extensions, kept between runs.
const duckdbCache = ".duckdb-cache"

// installSQLiteExtension downloads the extension once; it is a build dependency,
// fetched by DuckDB itself and not part of the reference data.
var installSQLiteExtension = sync.OnceValues(func() (string, error) {
	dir, err := filepath.Abs(duckdbCache)
	if err != nil {
		return "", err
	}
	db, err := sql.Open("duckdb", "")
	if err != nil {
		return "", err
	}
	defer func() { _ = db.Close() }()
	_, err = db.Exec(fmt.Sprintf("SET extension_directory='%s'; INSTALL sqlite;", strings.ReplaceAll(dir, "'", "''")))
	return dir, err
})

// sqliteExtension makes the DuckDB SQLite extension available in the test home.
func (e *env) sqliteExtension() {
	e.t.Helper()
	dir, err := installSQLiteExtension()
	if err != nil {
		e.t.Fatalf("cannot install the DuckDB sqlite extension: the first run needs network access to extensions.duckdb.org: %v", err)
	}
	if err := os.CopyFS(filepath.Join(e.home, ".duckdb", "extensions"), os.DirFS(dir)); err != nil {
		e.t.Fatal(err)
	}
}

var cacheFiles = []string{"products.json", "tags.json", "categories.json"}

// cacheFile is the path of a file of the geol configuration directory.
func (e *env) cacheFile(name string) string {
	return filepath.Join(e.configDir(), name)
}

// freshCache fills the cache with the reference data, using geol itself.
func (e *env) freshCache() {
	e.t.Helper()
	routes := e.routes
	e.routes = map[string]string{}
	e.ok("cache", "refresh")
	e.routes = routes
}

func (e *env) staleCache() {
	e.t.Helper()
	e.freshCache()
	old := time.Now().Add(-48 * time.Hour)
	for _, name := range cacheFiles {
		if err := os.Chtimes(e.cacheFile(name), old, old); err != nil {
			e.t.Fatal(err)
		}
	}
}

func (e *env) corruptedCache() {
	e.t.Helper()
	e.freshCache()
	e.write(e.cacheFile("products.json"), "{not json")
}
