package cli_test

import (
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"
)

// dumpDatabase renders every table with its sorted rows. Creation dates are left out.
func dumpDatabase(t *testing.T, e *env, driver, file, tablesQuery string) string {
	t.Helper()
	if _, err := os.Stat(e.path(file)); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open(driver, e.path(file))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()

	var out strings.Builder
	tables := strings.Fields(dumpQuery(t, db, tablesQuery))[1:]
	for _, table := range tables {
		columns := "*"
		if table == "about" {
			columns = "git_version, git_commit, go_version, platform, github_url"
		}
		query := fmt.Sprintf("SELECT %s FROM %s", columns, table)
		count := len(strings.Split(strings.SplitN(dumpQuery(t, db, query+" LIMIT 0"), "\n", 2)[0], "|"))
		order := make([]string, count)
		for i := range order {
			order[i] = fmt.Sprint(i + 1)
		}
		fmt.Fprintf(&out, "== %s\n%s", table, dumpQuery(t, db, query+" ORDER BY "+strings.Join(order, ", ")))
	}
	return out.String()
}

func dumpDuckDB(t *testing.T, e *env, file string) string {
	return dumpDatabase(t, e, "duckdb", file,
		"SELECT table_name FROM duckdb_tables() WHERE NOT temporary ORDER BY table_name")
}

func dumpSQLite(t *testing.T, e *env, file string) string {
	return dumpDatabase(t, e, "sqlite3", file,
		"SELECT name FROM sqlite_master WHERE type = 'table' ORDER BY name")
}

// count runs a query returning a single number, as text.
func count(t *testing.T, e *env, driver, file, query string) string {
	t.Helper()
	db, err := sql.Open(driver, e.path(file))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	return strings.Fields(dumpQuery(t, db, query))[1]
}

type exportFormat struct {
	golden      string
	file        string
	driver      string
	constraints string
	dump        func(*testing.T, *env, string) string
	newEnv      func(*testing.T) *env
}

func testExport(t *testing.T, format exportFormat, command ...string) {
	export := func(args ...string) []string {
		return append(append([]string{"export"}, command...), args...)
	}

	t.Run("default", func(t *testing.T) {
		e := format.newEnv(t)
		e.ok(export()...).contains(t, "created successfully at "+format.file)
		e.golden(format.golden, format.dump(t, e, format.file))
		if got := count(t, e, format.driver, format.file, format.constraints); got == "0" {
			t.Error("the database has no primary key")
		}
	})

	t.Run("output", func(t *testing.T) {
		e := format.newEnv(t)
		e.ok(export("--output", "custom.db")...)
		e.golden(format.golden, format.dump(t, e, "custom.db"))
		e.wantNoFile(format.file)
	})

	t.Run("existing file", func(t *testing.T) {
		e := format.newEnv(t)
		e.write(format.file, "keep me")
		r := e.run(export()...)
		r.wantCode(t, fatal)
		r.contains(t, "already exists")
		e.wantFile(format.file, "keep me")
	})

	for _, flag := range []string{"--force", "-f"} {
		t.Run(flag, func(t *testing.T) {
			e := format.newEnv(t)
			e.write(format.file, "old")
			e.ok(export(flag)...)
			e.golden(format.golden, format.dump(t, e, format.file))
		})
	}

	t.Run("extra argument is ignored", func(t *testing.T) {
		e := format.newEnv(t)
		e.ok(export("extra", "-o", "custom.db")...)
		e.golden(format.golden, format.dump(t, e, "custom.db"))
	})

	t.Run("unwritable path", func(t *testing.T) {
		e := format.newEnv(t)
		e.write("file", "")
		e.fails(nil, export("-o", "file/geol.db")...)
	})

	for _, path := range []string{"products/centos", "categories", "tags"} {
		t.Run("API error on "+path, func(t *testing.T) {
			e := format.newEnv(t)
			e.routes[apiURL+path] = serverError
			r := e.run(export()...)
			r.wantCode(t, fatal)
			r.contains(t, "API returned status 500")
			e.wantNoFile(format.file)
		})
	}
}

var duckdbFormat = exportFormat{
	golden:      "export/duckdb.txt",
	file:        "geol.duckdb",
	driver:      "duckdb",
	constraints: "SELECT count(*) FROM duckdb_constraints() WHERE constraint_type = 'PRIMARY KEY'",
	dump:        dumpDuckDB,
	newEnv:      cachedEnv,
}

func TestExportDuckdb(t *testing.T) {
	t.Run("export", func(t *testing.T) {
		testExport(t, duckdbFormat)
	})

	t.Run("export duckdb", func(t *testing.T) {
		testExport(t, duckdbFormat, "duckdb")
	})

	t.Run("skip integrity", func(t *testing.T) {
		e := cachedEnv(t)
		e.ok("export", "duckdb", "--skip-integrity")
		e.golden("export/duckdb.txt", dumpDuckDB(t, e, "geol.duckdb"))
		if got := count(t, e, "duckdb", "geol.duckdb", duckdbFormat.constraints); got != "0" {
			t.Errorf("%s primary keys, want none", got)
		}
	})
}

func TestExportSqlite(t *testing.T) {
	format := exportFormat{
		golden:      "export/sqlite.txt",
		file:        "geol.sqlite",
		driver:      "sqlite3",
		constraints: "SELECT count(*) FROM sqlite_master WHERE sql LIKE '%PRIMARY KEY%'",
		dump:        dumpSQLite,
		newEnv: func(t *testing.T) *env {
			t.Helper()
			e := cachedEnv(t)
			e.sqliteExtension()
			return e
		},
	}
	testExport(t, format, "sqlite")

	t.Run("skip integrity", func(t *testing.T) {
		e := format.newEnv(t)
		e.ok("export", "sqlite", "--skip-integrity")
		e.golden(format.golden, dumpSQLite(t, e, format.file))
		if got := count(t, e, format.driver, format.file, format.constraints); got != "0" {
			t.Errorf("%s tables with a primary key, want none", got)
		}
	})
}
