package cli_test

import (
	"strings"
	"testing"
)

func TestAbout(t *testing.T) {
	for _, args := range [][]string{{"about"}, {"about", "extra"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			r := newEnv(t).ok(args...)
			for _, field := range [][2]string{
				{"GitVersion:", testVersion},
				{"GitCommit:", "abc1234"},
				{"BuildDate:", "2026-01-02"},
				{"BuiltBy:", "tests"},
				{"GoVersion:", "go-test"},
				{"Platform:", "testos/testarch"},
				{"Licence:", "Apache-2.0"},
			} {
				r.line(t, field[0], field[1])
			}
		})
	}
}

// Only the printed version number is checked, not the comparison with the latest release.
func TestVersion(t *testing.T) {
	for _, args := range [][]string{{"version"}, {"version", "extra"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			r := newEnv(t).ok(args...)
			if first, _, _ := strings.Cut(r.stdout, "\n"); strings.TrimSpace(first) != testVersion {
				t.Errorf("version = %q, want %q", first, testVersion)
			}
		})
	}
}
