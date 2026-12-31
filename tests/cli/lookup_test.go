package cli_test

import (
	"strings"
	"testing"
)

func cachedEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t)
	e.freshCache()
	return e
}

func TestListProducts(t *testing.T) {
	t.Run("default", func(t *testing.T) {
		r := cachedEnv(t).ok("list", "products")
		r.contains(t, "+ centos", "+ claude", "+ nodejs", "3 products listed")
	})

	t.Run("JSON", func(t *testing.T) {
		e := cachedEnv(t)
		e.golden("lookup/list-products.json", e.ok("list", "products", "--json").stdout)
	})

	t.Run("tree", func(t *testing.T) {
		e := cachedEnv(t)
		for _, flag := range []string{"--tree", "-t"} {
			r := e.ok("list", "products", flag)
			r.line(t, "──", "node")
			r.line(t, "──", "anthropic-claude")
			r.contains(t, "3 products listed")
		}
	})

	t.Run("extra argument is ignored", func(t *testing.T) {
		cachedEnv(t).ok("list", "products", "extra").contains(t, "3 products listed")
	})

	for _, c := range []struct {
		name    string
		setup   func(*env)
		message string
	}{
		{"missing cache", func(*env) {}, "cache not found"},
		{"stale cache", (*env).staleCache, "older than 24 hours"},
		{"corrupted cache", (*env).corruptedCache, "Trying to refresh the cache"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			c.setup(e)
			r := e.ok("list", "products")
			r.contains(t, c.message, "+ nodejs", "3 products listed")
		})
	}

	t.Run("source unreachable", func(t *testing.T) {
		e := newEnv(t)
		e.routes[apiURL+"products"] = connectionError
		r := e.run("list", "products")
		r.wantCode(t, 1)
		r.contains(t, "simulated connection error")
	})

	t.Run("empty list", func(t *testing.T) {
		e := newEnv(t)
		e.routes[apiURL+"products"] = emptyResult
		e.ok("list", "products").contains(t, "0 products listed")
		e.golden("lookup/empty-list.json", e.ok("list", "products", "--json").stdout)
	})
}

func testListNames(t *testing.T, kind, first, count string) {
	t.Run("default", func(t *testing.T) {
		r := cachedEnv(t).ok("list", kind)
		r.contains(t, "+ "+first, count+" "+kind+" listed")
	})

	t.Run("JSON", func(t *testing.T) {
		e := cachedEnv(t)
		e.golden("lookup/list-"+kind+".json", e.ok("list", kind, "--json").stdout)
	})

	t.Run("extra argument is ignored", func(t *testing.T) {
		cachedEnv(t).ok("list", kind, "extra").contains(t, count+" "+kind+" listed")
	})

	t.Run("source unreachable", func(t *testing.T) {
		e := newEnv(t)
		e.routes[apiURL+kind] = connectionError
		r := e.run("list", kind)
		r.wantCode(t, 1)
		r.contains(t, "simulated connection error")
	})

	t.Run("empty list", func(t *testing.T) {
		e := newEnv(t)
		e.routes[apiURL+kind] = emptyResult
		e.ok("list", kind).contains(t, "0 "+kind+" listed")
		e.golden("lookup/empty-list.json", e.ok("list", kind, "--json").stdout)
	})
}

func TestListCategories(t *testing.T) {
	testListNames(t, "categories", "framework", "3")
}

func TestListTags(t *testing.T) {
	testListNames(t, "tags", "javascript-runtime", "7")
}

// testGroup covers the category and tag commands, which list the products of a group.
func testGroup(t *testing.T, command, plural, name, title string) {
	t.Run("name", func(t *testing.T) {
		r := cachedEnv(t).ok(command, name)
		r.line(t, "──", "nodejs")
		r.contains(t, "1 products listed for "+command+" '"+name+"'")
	})

	t.Run("JSON", func(t *testing.T) {
		e := cachedEnv(t)
		e.golden("lookup/"+command+".json", e.ok(command, name, "--json").stdout)
	})

	t.Run("empty list", func(t *testing.T) {
		e := cachedEnv(t)
		e.routes[apiURL+plural+"/"+name] = emptyResult
		e.ok(command, name).contains(t, "0 products listed")
		e.golden("lookup/empty-list.json", e.ok(command, name, "--json").stdout)
	})

	for _, c := range []struct {
		name    string
		args    []string
		message string
	}{
		{"missing argument", nil, "Please specify a " + command},
		{"extra argument", []string{name, "extra"}, "Please specify only one " + command},
		{"unknown name", []string{"nope"}, title + " 'nope' not found in cache"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := cachedEnv(t).run(append([]string{command}, c.args...)...)
			r.wantCode(t, fatal)
			r.contains(t, c.message)
		})
	}

	t.Run("API error", func(t *testing.T) {
		e := cachedEnv(t)
		e.routes[apiURL+plural+"/"+name] = serverError
		r := e.run(command, name)
		r.wantCode(t, fatal)
		r.contains(t, "not found on the API")
	})
}

func TestCategory(t *testing.T) {
	testGroup(t, "category", "categories", "framework", "Category")
}

func TestTag(t *testing.T) {
	testGroup(t, "tag", "tags", "javascript-runtime", "Tag")
}

func TestProduct(t *testing.T) {
	t.Run("one name", func(t *testing.T) {
		r := cachedEnv(t).ok("product", "nodejs")
		r.line(t, "nodejs", "26", "2026-05-05", "2029-04-30")
		r.lacks(t, "centos")
	})

	t.Run("several names and alias", func(t *testing.T) {
		r := cachedEnv(t).ok("product", "node", "CentOS")
		r.line(t, "nodejs", "26", "2029-04-30")
		r.line(t, "centos", "99", "2999-12-31")
	})

	t.Run("JSON", func(t *testing.T) {
		e := cachedEnv(t)
		e.golden("lookup/product.json", e.ok("product", "node", "centos", "nope", "--json").stdout)
	})

	for _, args := range [][]string{{"nope"}, {"nope", "--json"}} {
		t.Run("unknown "+strings.Join(args, " "), func(t *testing.T) {
			r := cachedEnv(t).run(append([]string{"product"}, args...)...)
			r.wantCode(t, fatal)
			r.contains(t, `Product "nope" not found`, "None of the products were found")
		})
	}

	t.Run("no argument", func(t *testing.T) {
		r := cachedEnv(t).run("product")
		r.wantCode(t, fatal)
		r.contains(t, "Please specify at least one product")
	})

	t.Run("invalid response", func(t *testing.T) {
		e := cachedEnv(t)
		e.routes[apiURL+"products/nodejs"] = invalidJSON
		r := e.run("product", "nodejs")
		r.wantCode(t, fatal)
		r.contains(t, "Error decoding JSON for nodejs")
	})
}

func TestProductDescribe(t *testing.T) {
	for _, name := range []string{"nodejs", "node"} {
		t.Run(name, func(t *testing.T) {
			r := cachedEnv(t).ok("product", "describe", name)
			r.contains(t, "# nodejs", "cross-platform JavaScript", "node --version", "repology.org/project/nodejs")
			r.lacks(t, "This section is not part of the description")
		})
	}

	t.Run("page named after an alias", func(t *testing.T) {
		r := cachedEnv(t).ok("product", "describe", "claude")
		r.contains(t, "# claude", "Anthropic Claude", "**Identifiers:** None")
	})

	t.Run("JSON", func(t *testing.T) {
		e := cachedEnv(t)
		e.golden("lookup/describe.json", e.ok("product", "describe", "node", "--json").stdout)
	})

	for _, c := range []struct {
		name    string
		args    []string
		code    int
		message string
	}{
		{"no argument", nil, 1, "Please specify exactly one product"},
		{"extra argument", []string{"nodejs", "centos"}, 1, "ccepts at most 1 arg"},
		{"unknown name", []string{"nope"}, 1, `Product "nope" not found`},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := cachedEnv(t).run(append([]string{"product", "describe"}, c.args...)...)
			r.wantCode(t, c.code)
			r.contains(t, c.message)
		})
	}

	t.Run("API error", func(t *testing.T) {
		e := cachedEnv(t)
		e.routes[apiURL+"products/nodejs"] = serverError
		r := e.run("product", "describe", "nodejs")
		r.wantCode(t, 1)
		r.contains(t, "Product nodejs not found on the API")
	})
}

// centos is the only product used here: its dates never change state (long past, 2999 or absent).
func TestProductExtended(t *testing.T) {
	t.Run("name", func(t *testing.T) {
		r := cachedEnv(t).ok("product", "extended", "centos")
		r.line(t, "99", "2020-01-01", "99.1", "2999-12-31")
		r.line(t, "~~8~~", "2019-09-24", "2021-12-31")
		r.contains(t, "## centos", "5 rows (5 shown)")
	})

	t.Run("number", func(t *testing.T) {
		e := cachedEnv(t)
		for _, flag := range []string{"--number=2", "-n=2"} {
			r := e.ok("product", "extended", "centos", flag)
			r.contains(t, "rolling", "5 rows (2 shown)")
			r.line(t, "...", "...")
			r.lacks(t, "2019-09-24")
		}
	})

	for _, args := range [][]string{{"--all"}, {"-a"}, {"--number", "0"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			r := cachedEnv(t).ok(append([]string{"product", "extended", "centos"}, args...)...)
			r.contains(t, "2011-07-10", "5 rows (5 shown)")
		})
	}

	t.Run("JSON", func(t *testing.T) {
		e := cachedEnv(t)
		e.golden("lookup/extended.json", e.ok("product", "extended", "centos", "-n", "3", "--json").stdout)
	})

	for _, c := range []struct {
		name    string
		args    []string
		code    int
		message string
	}{
		{"no argument", nil, fatal, "Please specify at least one product"},
		{"unknown name", []string{"nope"}, fatal, `Product "nope" not found`},
		{"negative number", []string{"centos", "--number=-1"}, fatal, "must be zero or positive"},
		{"all with number", []string{"centos", "--all", "--number", "2"}, 1, "[all number] were all set"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := cachedEnv(t).run(append([]string{"product", "extended"}, c.args...)...)
			r.wantCode(t, c.code)
			r.contains(t, c.message)
		})
	}

	t.Run("API error", func(t *testing.T) {
		e := cachedEnv(t)
		e.routes[apiURL+"products/centos"] = serverError
		r := e.run("product", "extended", "centos")
		r.wantCode(t, fatal)
		r.contains(t, "product centos not found on the API")
	})
}
