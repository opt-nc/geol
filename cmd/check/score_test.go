package check

import (
	"strings"
	"testing"

	"github.com/opt-nc/geol/v2/internal/testutil"
)

func TestStandardEolScore(t *testing.T) {
	ref := testutil.RefDate
	in := func(days int) string { return ref.AddDate(0, 0, days).Format("2006-01-02") }

	tests := []struct {
		name          string
		eolDate       string
		isLatest      bool
		version       string
		latestVersion string
		isLts         bool
		isLatestLts   bool
		want          int
	}{
		{name: "past EOL", eolDate: in(-1), version: "14", latestVersion: "18", want: 0},
		{name: "past EOL even if latest", eolDate: in(-1), isLatest: true, version: "18", latestVersion: "18", want: 0},
		{name: "EOL today is not past EOL", eolDate: in(0), version: "14", latestVersion: "18", want: 30},
		{name: "nearing EOL non LTS", eolDate: in(10), version: "14", latestVersion: "18", want: 30},
		{name: "nearing EOL LTS", eolDate: in(10), version: "22", latestVersion: "26", isLts: true, want: 35},
		{name: "nearing EOL latest LTS", eolDate: in(10), version: "26", latestVersion: "26", isLts: true, isLatestLts: true, want: 45},
		{name: "last day of risk window", eolDate: in(riskThresholdDays - 1), version: "14", latestVersion: "18", want: 30},
		{name: "risk window over, major lag", eolDate: in(riskThresholdDays), version: "14", latestVersion: "18", want: 60},
		{name: "latest version", eolDate: in(1000), isLatest: true, version: "18", latestVersion: "18", want: 100},
		{name: "same version as latest", eolDate: in(1000), version: "18", latestVersion: "18", want: 100},
		{name: "unknown latest version", eolDate: in(1000), version: "18", latestVersion: "", want: 100},
		{name: "no EOL date and latest", eolDate: "", isLatest: true, version: "1.27", latestVersion: "1.27", want: 100},
		{name: "invalid EOL date is ignored", eolDate: "not-a-date", isLatest: true, version: "18", latestVersion: "18", want: 100},
		{name: "major lag non LTS", eolDate: in(1000), version: "17", latestVersion: "18", want: 60},
		{name: "major lag LTS", eolDate: in(1000), version: "22", latestVersion: "26", isLts: true, want: 75},
		{name: "major lag latest LTS", eolDate: in(1000), version: "24", latestVersion: "25", isLts: true, isLatestLts: true, want: 95},
		{name: "minor lag", eolDate: in(1000), version: "1.26", latestVersion: "1.27", want: 80},
		{name: "non semver, different major", eolDate: in(1000), version: "jammy", latestVersion: "noble", want: 60},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := standardEolScore(tt.eolDate, ref, tt.isLatest, tt.version, tt.latestVersion, tt.isLts, tt.isLatestLts)
			if got != tt.want {
				t.Errorf("standardEolScore() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestIsVersionLts(t *testing.T) {
	activeLts := []string{"26", "24", "22"}
	tests := []struct {
		version       string
		activeLts     []string
		latestLts     string
		wantLts       bool
		wantLatestLts bool
	}{
		{version: "26", activeLts: activeLts, latestLts: "26", wantLts: true, wantLatestLts: true},
		{version: "22", activeLts: activeLts, latestLts: "26", wantLts: true},
		{version: "22.11.0", activeLts: activeLts, latestLts: "26", wantLts: true},
		{version: "25", activeLts: activeLts, latestLts: "26"},
		{version: "20", activeLts: activeLts, latestLts: "26"},
		{version: "2", activeLts: activeLts, latestLts: "26"},
		{version: "24.04.1", activeLts: []string{"26.04", "24.04"}, latestLts: "26.04", wantLts: true},
		{version: "26", activeLts: nil, latestLts: ""},
	}
	for _, tt := range tests {
		t.Run(tt.version, func(t *testing.T) {
			gotLts, gotLatestLts := isVersionLts(tt.version, tt.activeLts, tt.latestLts)
			if gotLts != tt.wantLts || gotLatestLts != tt.wantLatestLts {
				t.Errorf("isVersionLts(%q) = (%v, %v), want (%v, %v)", tt.version, gotLts, gotLatestLts, tt.wantLts, tt.wantLatestLts)
			}
		})
	}
}

func scoredRows(scores ...int) []stackTableRow {
	rows := make([]stackTableRow, len(scores))
	for i, s := range scores {
		rows[i] = stackTableRow{EolHealthScore: s}
	}
	return rows
}

func TestComputeStackScore(t *testing.T) {
	tests := []struct {
		name      string
		scores    []int
		wantValue int
		wantColor string
	}{
		{name: "empty stack", scores: nil, wantValue: 100, wantColor: "green"},
		{name: "all up to date", scores: []int{100, 100, 100}, wantValue: 100, wantColor: "green"},
		{name: "green threshold", scores: []int{80}, wantValue: 80, wantColor: "green"},
		{name: "average rounded up to green", scores: []int{80, 79}, wantValue: 80, wantColor: "green"},
		{name: "just below green", scores: []int{79}, wantValue: 79, wantColor: "orange"},
		{name: "orange threshold", scores: []int{50}, wantValue: 50, wantColor: "orange"},
		{name: "just below orange", scores: []int{49}, wantValue: 49, wantColor: "red"},
		{name: "two EOL of three", scores: []int{0, 0, 100}, wantValue: 33, wantColor: "red"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := computeStackScore(scoredRows(tt.scores...))
			if got.Value != tt.wantValue || got.Color != tt.wantColor {
				t.Errorf("computeStackScore(%v) = %+v, want value %d color %s", tt.scores, got, tt.wantValue, tt.wantColor)
			}
			if got.Message == "" {
				t.Error("empty message")
			}
		})
	}
}

// One component past EOL must never be summarized as "all up to date".
func TestComputeStackScoreWithEolComponent(t *testing.T) {
	cases := map[string][]int{
		"1 EOL of 5":  {0, 100, 100, 100, 100},
		"2 EOL of 10": {0, 0, 100, 100, 100, 100, 100, 100, 100, 100},
	}
	for name, scores := range cases {
		t.Run(name, func(t *testing.T) {
			rows := scoredRows(scores...)
			rows[0].Status = "EOL"
			got := computeStackScore(rows)
			broken := strings.Contains(got.Message, "All software components are up to date")
			testutil.KnownBug(t, 611, broken, "score "+got.Color+" \""+got.Message+"\"")
		})
	}
}

func TestCheckRequiredKeys(t *testing.T) {
	valid := stackItem{Name: "PostgreSQL", Version: "17", IdEol: "postgresql"}
	tests := []struct {
		name           string
		stack          []stackItem
		wantMissing    []string
		wantDuplicates int
		wantConstraint int
	}{
		{name: "valid", stack: []stackItem{valid}},
		{name: "empty stack", stack: nil, wantMissing: []string{"stack"}},
		{
			name:        "missing keys",
			stack:       []stackItem{{}},
			wantMissing: []string{"stack[0].name", "stack[0].version", "stack[0].id_eol"},
		},
		{name: "duplicate names", stack: []stackItem{valid, valid}, wantDuplicates: 1},
		{
			name:        "unknown lts_strategy",
			stack:       []stackItem{{Name: "n", Version: "22", IdEol: "nodejs", LtsStrategy: "newest"}},
			wantMissing: []string{"stack[0].lts_strategy must be 'any' or 'latest', got 'newest'"},
		},
		{
			name:        "grace days without latest strategy",
			stack:       []stackItem{{Name: "n", Version: "22", IdEol: "nodejs", LtsStrategy: "any", LtsGraceDays: 30}},
			wantMissing: []string{"stack[0].lts_grace_days is only applicable when lts_strategy is 'latest'"},
		},
		{
			name:        "negative grace days",
			stack:       []stackItem{{Name: "n", Version: "22", IdEol: "nodejs", LtsStrategy: "latest", LtsGraceDays: -1}},
			wantMissing: []string{"stack[0].lts_grace_days must be >= 0, got -1"},
		},
		{
			name:           "always-latest with lts_strategy",
			stack:          []stackItem{{Name: "n", Version: "26", IdEol: "nodejs", LtsStrategy: "latest", ShouldAlwaysBeLatest: true}},
			wantConstraint: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := checkRequiredKeys(geolConfig{Stack: tt.stack})
			if strings.Join(got.missing, "|") != strings.Join(tt.wantMissing, "|") {
				t.Errorf("missing = %q, want %q", got.missing, tt.wantMissing)
			}
			if len(got.duplicates) != tt.wantDuplicates {
				t.Errorf("duplicates = %q, want %d", got.duplicates, tt.wantDuplicates)
			}
			if len(got.constraint) != tt.wantConstraint {
				t.Errorf("constraint = %q, want %d", got.constraint, tt.wantConstraint)
			}
		})
	}
}
