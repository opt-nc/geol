package cli_test

import (
	"os"
	"testing"
	"time"
)

var cacheCounts = []string{"Number of products=3", "Number of tags=7", "Number of categories=3"}

func TestCacheStatus(t *testing.T) {
	t.Run("fresh", func(t *testing.T) {
		r := cachedEnv(t).ok("cache", "status")
		r.contains(t, cacheCounts...)
		r.contains(t, "Cache last updated")
		r.lacks(t, "older than 24 hours")
	})

	for _, c := range []struct {
		name    string
		setup   func(*env)
		message string
	}{
		{"missing", func(*env) {}, "cache not found"},
		{"stale", (*env).staleCache, "older than 24 hours"},
		{"corrupted", (*env).corruptedCache, "Trying to refresh the cache"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			c.setup(e)
			r := e.ok("cache", "status")
			r.contains(t, c.message)
			r.contains(t, cacheCounts...)
		})
	}

	t.Run("source unreachable", func(t *testing.T) {
		e := newEnv(t)
		e.routes[apiURL+"products"] = connectionError
		r := e.run("cache", "status")
		r.wantCode(t, 1)
		r.contains(t, "simulated connection error")
	})

	t.Run("extra argument is ignored", func(t *testing.T) {
		cachedEnv(t).ok("cache", "status", "extra").contains(t, cacheCounts...)
	})

	t.Run("log level", func(t *testing.T) {
		e := cachedEnv(t)
		for _, flag := range []string{"--log-level", "-l"} {
			e.ok("cache", "status", flag, "error").lacks(t, cacheCounts...)
		}
	})
}

func TestCacheRefresh(t *testing.T) {
	wantContent := func(t *testing.T, e *env) {
		t.Helper()
		for _, name := range cacheFiles {
			e.golden("cache/"+name, e.read(e.cacheFile(name)))
		}
	}

	t.Run("creates the cache", func(t *testing.T) {
		e := newEnv(t)
		e.ok("cache", "refresh").contains(t, cacheCounts...)
		wantContent(t, e)
	})

	t.Run("updates the cache", func(t *testing.T) {
		e := newEnv(t)
		e.staleCache()
		for _, name := range cacheFiles {
			e.write(e.cacheFile(name), "{}")
		}
		e.ok("cache", "refresh")
		wantContent(t, e)
		for _, name := range cacheFiles {
			info, err := os.Stat(e.cacheFile(name))
			if err != nil {
				t.Fatal(err)
			}
			if time.Since(info.ModTime()) > time.Hour {
				t.Errorf("%s was not rewritten", name)
			}
		}
	})

	t.Run("extra argument is ignored", func(t *testing.T) {
		newEnv(t).ok("cache", "refresh", "extra").contains(t, cacheCounts...)
	})

	for _, path := range []string{"products", "tags", "categories"} {
		t.Run(path+" unreachable", func(t *testing.T) {
			e := newEnv(t)
			e.routes[apiURL+path] = connectionError
			r := e.run("cache", "refresh")
			r.wantCode(t, 1)
			r.contains(t, "simulated connection error")
			e.wantNoFile(e.cacheFile(path + ".json"))
		})
	}
}

func TestCacheClear(t *testing.T) {
	wantCleared := func(t *testing.T, e *env) {
		t.Helper()
		for _, name := range cacheFiles {
			e.wantNoFile(e.cacheFile(name))
		}
	}

	t.Run("removes the cache", func(t *testing.T) {
		e := cachedEnv(t)
		e.write(e.cacheFile("other.txt"), "keep me")
		e.ok("cache", "clear").contains(t, "Cache file removed", "Tags file removed", "Categories file removed")
		wantCleared(t, e)
		e.wantFile(e.cacheFile("other.txt"), "keep me")
	})

	t.Run("no cache", func(t *testing.T) {
		e := newEnv(t)
		e.ok("cache", "clear")
		wantCleared(t, e)
	})

	t.Run("extra argument is ignored", func(t *testing.T) {
		e := cachedEnv(t)
		e.ok("cache", "clear", "extra")
		wantCleared(t, e)
	})
}
