package main

import (
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/opt-nc/geol/v2/internal/testutil"
	"github.com/opt-nc/geol/v2/utilities"
	"github.com/rogpeppe/go-internal/testscript"
)

var update = flag.Bool("update", false, "rewrite the expected outputs embedded in testdata/script/*.txtar")

func TestMain(m *testing.M) {
	testscript.Main(m, map[string]func(){
		"geol": func() {
			if url := os.Getenv("GEOL_TEST_API_URL"); url != "" {
				utilities.APIUrl = url
			}
			main()
		},
	})
}

// TestScripts runs the CLI end to end (exit codes, stdout, stderr) against the fake API.
// See testdata/script/*.txtar and https://pkg.go.dev/github.com/rogpeppe/go-internal/testscript.
func TestScripts(t *testing.T) {
	testscript.Run(t, testscript.Params{
		Dir:                 filepath.Join("testdata", "script"),
		UpdateScripts:       *update,
		RequireExplicitExec: true,
		Setup: func(env *testscript.Env) error {
			api := testutil.NewFakeAPI()
			env.Defer(api.Close)
			configHome := filepath.Join(env.WorkDir, ".config")
			env.Setenv("HOME", env.WorkDir)
			env.Setenv("XDG_CONFIG_HOME", configHome)
			env.Setenv("GEOL_TEST_API_URL", api.BaseURL())
			env.Setenv("NO_COLOR", "1")
			return testutil.WriteProductsCache(configHome)
		},
	})
}
