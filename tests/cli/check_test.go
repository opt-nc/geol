package cli_test

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// log.Fatal exits with 255. "geol check --help" documents 1 for strict violations and
// file errors; these tests keep the current behavior (spec FR-009).
const fatal = 255

const referenceDate = "2026-04-01"

func checkEnv(t *testing.T, stacks ...string) *env {
	t.Helper()
	e := newEnv(t)
	e.freshCache()
	for _, name := range stacks {
		e.stack(name)
	}
	return e
}

func TestCheck(t *testing.T) {
	t.Run("stack file as JSON", func(t *testing.T) {
		e := checkEnv(t, "ok.yaml")
		r := e.ok("check", "--file", "ok.yaml", "--date", referenceDate, "--json")
		e.golden("check/ok.json", r.stdout)
		r.contains(t, "Found skip:true for Old runtime 20")
	})

	t.Run("default stack file and report", func(t *testing.T) {
		e := checkEnv(t, "ok.yaml")
		e.write(".geol.yaml", e.read("ok.yaml"))
		for _, args := range [][]string{
			{"check", "--date", referenceDate},
			{"check", "--date", referenceDate, "--markdown"},
		} {
			r := e.ok(args...)
			r.contains(t, "## Shop", "92/100", "EOL (0): -", "WARN within 30 days (0): -", "UNKNOWN (0): -")
			r.line(t, "OK (3):", "Node.js 24", "CentOS 99")
			r.line(t, "Node.js", "24", "2028-04-30", "OK", "760", "false", "25")
		}
	})

	t.Run("component arguments", func(t *testing.T) {
		e := checkEnv(t)
		r := e.ok("check", "node@24", "nodejs@18", "--date", referenceDate, "--json")
		e.golden("check/arguments.json", r.stdout)
	})

	t.Run("app name", func(t *testing.T) {
		e := checkEnv(t)
		r := e.ok("check", "nodejs@24", "--app-name", "My Shop", "--date", referenceDate)
		r.contains(t, "## My Shop")
	})

	t.Run("warn days from the stack file", func(t *testing.T) {
		e := checkEnv(t, "warning.yaml")
		r := e.ok("check", "-f", "warning.yaml", "-d", referenceDate, "--json")
		e.golden("check/warning.json", r.stdout)
	})

	t.Run("warn days flag overrides the stack file", func(t *testing.T) {
		e := checkEnv(t, "warning.yaml")
		r := e.ok("check", "--file", "warning.yaml", "--date", referenceDate, "--warn-days", "10")
		r.contains(t, "WARN within 10 days (0): -", "OK (2):")
	})

	t.Run("reference date changes the status", func(t *testing.T) {
		e := checkEnv(t)
		r := e.ok("check", "nodejs@20", "--date", "2026-06-01")
		r.line(t, "Node.js", "20", "2026-04-30", "EOL", "-32", "26")
	})

	t.Run("without date", func(t *testing.T) {
		e := checkEnv(t, "no-date.yaml")
		r := e.ok("check", "--file", "no-date.yaml")
		r.line(t, "CentOS ended", "2021-12-31", "EOL")
		r.line(t, "CentOS future", "2999-12-31", "OK")
	})

	t.Run("CSV", func(t *testing.T) {
		e := checkEnv(t, "ok.yaml")
		r := e.ok("check", "--file", "ok.yaml", "--date", referenceDate, "--csv")
		e.golden("check/ok.csv", r.stdout)
	})

	t.Run("Parquet", func(t *testing.T) {
		e := checkEnv(t, "unknown.yaml")
		r := e.run("check", "--file", "unknown.yaml", "--date", referenceDate, "--parquet")
		r.wantCode(t, 2)
		path := e.write("report.parquet", r.stdout)
		db, err := sql.Open("duckdb", "")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = db.Close() })
		source := fmt.Sprintf("read_parquet('%s')", strings.ReplaceAll(filepath.ToSlash(path), "'", "''"))
		e.golden("check/parquet.txt", dumpQuery(t, db, "SELECT * FROM "+source+" ORDER BY software, version"))
	})

	t.Run("strict without violation", func(t *testing.T) {
		e := checkEnv(t, "ok.yaml")
		e.ok("check", "--file", "ok.yaml", "--date", referenceDate, "--strict")
	})

	t.Run("end of life without strict", func(t *testing.T) {
		e := checkEnv(t, "eol.yaml")
		r := e.ok("check", "--file", "eol.yaml", "--date", referenceDate)
		r.contains(t, "EOL (1): Node.js 18", "1 of 2 component is past end-of-life")
	})

	t.Run("strict violation", func(t *testing.T) {
		e := checkEnv(t, "eol.yaml")
		r := e.run("check", "--file", "eol.yaml", "--date", referenceDate, "-s")
		r.wantCode(t, fatal)
		r.contains(t, "EOL (1): Node.js 18", "Exiting with error due to strict mode")
	})

	t.Run("unknown components take precedence over strict", func(t *testing.T) {
		e := checkEnv(t, "unknown.yaml")
		r := e.run("check", "--file", "unknown.yaml", "--date", referenceDate, "--strict", "--json")
		r.wantCode(t, 2)
		e.golden("check/unknown.json", r.stdout)
		r.contains(t, "2 components could not be checked")
	})

	t.Run("API error", func(t *testing.T) {
		e := checkEnv(t)
		e.routes[apiURL+"products/nodejs/releases/24"] = serverError
		r := e.run("check", "nodejs@24", "--date", referenceDate)
		r.wantCode(t, 2)
		r.contains(t, "UNKNOWN (1): Node.js 24", "api error")
	})

	for _, c := range []struct {
		name     string
		stack    string
		args     []string
		code     int
		messages []string
	}{
		{"missing default file", "", nil, fatal, []string{"the file does not exist: .geol.yaml"}},
		{"missing file", "", []string{"--file", "absent.yaml"}, fatal, []string{"the file does not exist: absent.yaml"}},
		{"invalid YAML", "invalid.yaml", []string{"--file", "invalid.yaml"}, fatal, []string{"YAML format error"}},
		{"missing keys", "missing-keys.yaml", []string{"--file", "missing-keys.yaml"}, fatal, []string{
			"Missing or empty key: stack[0].version",
			"Missing or empty key: stack[1].name",
			"Missing or empty key: stack[1].id_eol",
			"Validation failed",
		}},
		{"arguments with file", "", []string{"nodejs@24", "--file", "ok.yaml"}, 1, []string{"--file are mutually exclusive"}},
		{"malformed argument", "", []string{"nodejs"}, 1, []string{"nvalid component"}},
		{"two output formats", "", []string{"--json", "--csv"}, 1, []string{"[csv json] were all set"}},
		{"bad date", "ok.yaml", []string{"--file", "ok.yaml", "--date", "01/04/2026"}, fatal, []string{"Invalid --date format"}},
		{"negative warn days", "ok.yaml", []string{"--file", "ok.yaml", "--warn-days=-1"}, fatal, []string{"Invalid --warn-days value: -1"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := checkEnv(t)
			if c.stack != "" {
				e.stack(c.stack)
			}
			r := e.run(append([]string{"check"}, c.args...)...)
			r.wantCode(t, c.code)
			r.contains(t, c.messages...)
		})
	}
}

func TestCheckInit(t *testing.T) {
	for _, c := range []struct {
		name   string
		args   []string
		file   string
		golden string
	}{
		{"default", nil, ".geol.yaml", "default.yaml"},
		{"output", []string{"--output", "stack.yaml"}, "stack.yaml", "default.yaml"},
		{"app name and id", []string{"-o", "stack.yaml", "--app-name", "My Shop", "--app-id", "myshop"}, "stack.yaml", "named.yaml"},
		{"components", []string{"nodejs@24", "centos@99"}, ".geol.yaml", "components.yaml"},
		{"components with app name", []string{"nodejs@24", "-a", "My Shop"}, ".geol.yaml", "components-named.yaml"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.ok(append([]string{"check", "init"}, c.args...)...)
			e.golden("check_init/"+c.golden, e.read(c.file))
		})
	}

	t.Run("existing file", func(t *testing.T) {
		e := newEnv(t)
		e.write(".geol.yaml", "mine")
		r := e.run("check", "init")
		r.wantCode(t, 1)
		r.contains(t, "the file .geol.yaml already exists")
		e.wantFile(".geol.yaml", "mine")
	})

	t.Run("force", func(t *testing.T) {
		e := newEnv(t)
		e.write(".geol.yaml", "mine")
		e.ok("check", "init", "--force")
		e.golden("check_init/default.yaml", e.read(".geol.yaml"))
	})

	t.Run("unwritable path", func(t *testing.T) {
		e := newEnv(t)
		e.write("blocker", "a file, not a directory")
		r := e.run("check", "init", "--output", "blocker/stack.yaml")
		r.wantCode(t, 1)
		r.contains(t, "failed to write template file")
	})

	t.Run("malformed argument", func(t *testing.T) {
		e := newEnv(t)
		r := e.run("check", "init", "nodejs@24", "centos")
		r.wantCode(t, fatal)
		r.contains(t, `invalid component "centos"`)
		e.wantNoFile(".geol.yaml")
	})
}

func TestCiGithubInit(t *testing.T) {
	const workflow = ".github/workflows/geol-action.yml"

	for _, command := range [][]string{{"ci-github", "init"}, {"ci-github"}} {
		name := strings.Join(command, " ")
		geol := func(args ...string) []string {
			return append(append([]string{}, command...), args...)
		}

		t.Run(name+" default", func(t *testing.T) {
			e := newEnv(t)
			e.ok(geol()...)
			e.golden("ci_github/workflow.yml", e.read(workflow))
		})

		t.Run(name+" output", func(t *testing.T) {
			e := newEnv(t)
			e.ok(geol("--output", "ci/geol.yml")...)
			e.golden("ci_github/workflow.yml", e.read("ci/geol.yml"))
			e.wantNoFile(workflow)
		})

		t.Run(name+" existing file", func(t *testing.T) {
			e := newEnv(t)
			e.write(workflow, "mine")
			r := e.run(geol()...)
			r.wantCode(t, 1)
			r.contains(t, "already exists")
			e.wantFile(workflow, "mine")
		})

		t.Run(name+" force", func(t *testing.T) {
			e := newEnv(t)
			e.write(workflow, "mine")
			e.ok(geol("--force")...)
			e.golden("ci_github/workflow.yml", e.read(workflow))
		})

		t.Run(name+" unwritable path", func(t *testing.T) {
			e := newEnv(t)
			e.write("blocker", "a file, not a directory")
			r := e.run(geol("-o", "blocker/geol.yml")...)
			r.wantCode(t, 1)
			e.wantFile("blocker", "a file, not a directory")
		})
	}

	t.Run("extra argument is ignored", func(t *testing.T) {
		e := newEnv(t)
		e.ok("ci-github", "init", "extra")
		e.golden("ci_github/workflow.yml", e.read(workflow))
	})
}
