package check

import (
	"net/http"
	"strings"
	"testing"

	"github.com/opt-nc/geol/v2/internal/testutil"
)

func TestLookupEolDate(t *testing.T) {
	testutil.UseFakeAPI(t)

	tests := []struct {
		name          string
		idEol         string
		version       string
		ref           string
		wantEol       string
		wantIsLatest  bool
		wantLatest    string
		wantErrSubstr string
	}{
		{name: "EOL cycle", idEol: "postgresql", version: "14", ref: "2026-11-26", wantEol: "2026-11-12", wantLatest: "19"},
		{name: "cycles released after the reference date are ignored", idEol: "postgresql", version: "18", ref: "2026-11-01", wantEol: "2030-11-14", wantIsLatest: true, wantLatest: "18"},
		{name: "alias", idEol: "pg", version: "17", ref: "2026-11-26", wantEol: "2029-11-08", wantLatest: "19"},
		{name: "alias is case insensitive", idEol: "K8S", version: "1.32", ref: "2026-11-26", wantEol: "2026-02-28", wantLatest: "1.37"},
		{name: "no EOL date", idEol: "go", version: "1.27", ref: "2026-11-26", wantEol: "", wantIsLatest: true, wantLatest: "1.27"},
		{name: "unknown product", idEol: "postgre", version: "14", ref: "2026-11-26", wantErrSubstr: "product with id_eol postgre not found in the API"},
		{name: "unknown version", idEol: "dotnet", version: "9.0", ref: "2026-11-26", wantErrSubstr: "product dotnet version 9.0 not found (status 404)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			eol, isLatest, latest, err := lookupEolDate(tt.idEol, tt.version, testutil.Date(t, tt.ref))
			if tt.wantErrSubstr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErrSubstr) {
					t.Fatalf("error = %v, want %q", err, tt.wantErrSubstr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if eol != tt.wantEol || isLatest != tt.wantIsLatest || latest != tt.wantLatest {
				t.Errorf("lookupEolDate() = (%q, %v, %q), want (%q, %v, %q)", eol, isLatest, latest, tt.wantEol, tt.wantIsLatest, tt.wantLatest)
			}
		})
	}
}

func TestLookupEolDateAPIError(t *testing.T) {
	api := testutil.UseFakeAPI(t)
	api.FailWith("products/postgresql", http.StatusInternalServerError)

	_, _, _, err := lookupEolDate("postgresql", "17", testutil.RefDate)
	if err == nil || !strings.Contains(err.Error(), "status 500") {
		t.Fatalf("error = %v, want a status 500 error", err)
	}
}

func TestLookupLtsInfo(t *testing.T) {
	api := testutil.UseFakeAPI(t)
	api.FailWith("products/ubuntu", http.StatusInternalServerError)

	tests := []struct {
		idEol         string
		wantActive    string
		wantLatest    string
		wantDate      string
		wantErrSubstr string
	}{
		{idEol: "nodejs", wantActive: "26,24,22", wantLatest: "26", wantDate: "2026-05-05"},
		{idEol: "node", wantActive: "26,24,22", wantLatest: "26", wantDate: "2026-05-05"},
		{idEol: "dotnet", wantActive: "10", wantLatest: "10", wantDate: "2025-11-11"},
		{idEol: "postgresql", wantActive: "", wantLatest: "", wantDate: ""},
		{idEol: "unknown", wantErrSubstr: "not found in the API"},
		{idEol: "ubuntu", wantErrSubstr: "status 500"},
	}
	for _, tt := range tests {
		t.Run(tt.idEol, func(t *testing.T) {
			active, latest, date, err := lookupLtsInfo(tt.idEol)
			if tt.wantErrSubstr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErrSubstr) {
					t.Fatalf("error = %v, want %q", err, tt.wantErrSubstr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got := strings.Join(active, ","); got != tt.wantActive || latest != tt.wantLatest || date != tt.wantDate {
				t.Errorf("lookupLtsInfo() = (%q, %q, %q), want (%q, %q, %q)", got, latest, date, tt.wantActive, tt.wantLatest, tt.wantDate)
			}
		})
	}
}

func TestFindVersionSuggestion(t *testing.T) {
	testutil.UseFakeAPI(t)

	tests := []struct {
		prod, version, want string
	}{
		{prod: "dotnet", version: "9.0", want: "9"},
		{prod: "postgresql", version: "14.5", want: "14"},
		{prod: "nodejs", version: "22.11.0", want: "22"},
		{prod: "go", version: "1.25.3", want: "1.25"},
		{prod: "postgresql", version: "99", want: ""},
		{prod: "postgresql", version: "latest", want: ""},
		{prod: "unknown", version: "1.0", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.prod+"@"+tt.version, func(t *testing.T) {
			if got := findVersionSuggestion(tt.prod, tt.version); got != tt.want {
				t.Errorf("findVersionSuggestion(%q, %q) = %q, want %q", tt.prod, tt.version, got, tt.want)
			}
		})
	}
}

// issue611Stack is the stack from https://github.com/opt-nc/geol/issues/611.
var issue611Stack = []stackItem{
	{Name: "PostgreSQL 14", Version: "14", IdEol: "postgresql"},
	{Name: "Node.js 26", Version: "26", IdEol: "nodejs"},
	{Name: "Debian 13", Version: "13", IdEol: "debian"},
	{Name: "Ruby 4.0", Version: "4.0", IdEol: "ruby"},
	{Name: "Go 1.27", Version: "1.27", IdEol: "go"},
}

func TestGetStackTableRowsIssue611(t *testing.T) {
	testutil.UseFakeAPI(t)

	rows, errorOut, violations := getStackTableRows(issue611Stack, testutil.Date(t, "2026-11-26"))

	if !errorOut {
		t.Error("errorOut = false, want true (PostgreSQL 14 is past EOL)")
	}
	if len(violations) != 0 {
		t.Errorf("violations = %q, want none", violations)
	}
	want := []struct{ software, status, days string }{
		{"PostgreSQL 14", "EOL", "-14"},
		{"Ruby 4.0", "OK", "856"},
		{"Node.js 26", "OK", "886"},
		{"Debian 13", "OK", "1312"},
		{"Go 1.27", "OK", "-"},
	}
	if len(rows) != len(want) {
		t.Fatalf("got %d rows, want %d: %+v", len(rows), len(want), rows)
	}
	for i, w := range want {
		if rows[i].Software != w.software || rows[i].Status != w.status || rows[i].Days != w.days {
			t.Errorf("row %d = %s/%s/%s, want %s/%s/%s", i, rows[i].Software, rows[i].Status, rows[i].Days, w.software, w.status, w.days)
		}
	}
	if rows[0].EolHealthScore != 0 {
		t.Errorf("PostgreSQL 14 score = %d, want 0", rows[0].EolHealthScore)
	}

	score := computeStackScore(rows)
	broken := score.Color == "green" && strings.Contains(score.Message, "All software components are up to date")
	testutil.KnownBug(t, 611, broken, score.Color+" \""+score.Message+"\"")
}

// The WARN window is "less than 30 days before EOL": 30 days is OK, the EOL day itself is
// WARN, the day after is EOL. Configurable thresholds are tracked in #601.
func TestGetStackTableRowsStatusBoundaries(t *testing.T) {
	testutil.UseFakeAPI(t)
	eol := testutil.Date(t, "2026-11-12") // PostgreSQL 14 EOL date in the fixtures

	tests := []struct {
		daysBeforeEol int
		wantStatus    string
		wantDays      string
	}{
		{daysBeforeEol: 31, wantStatus: "OK", wantDays: "31"},
		{daysBeforeEol: 30, wantStatus: "OK", wantDays: "30"},
		{daysBeforeEol: 29, wantStatus: "WARN", wantDays: "29"},
		{daysBeforeEol: 0, wantStatus: "WARN", wantDays: "0"},
		{daysBeforeEol: -1, wantStatus: "EOL", wantDays: "-1"},
	}
	for _, tt := range tests {
		today := eol.AddDate(0, 0, -tt.daysBeforeEol)
		sources := map[string]stackItem{
			"api":        {Name: "PostgreSQL", Version: "14", IdEol: "postgresql"},
			"manual_eol": {Name: "In-house", Version: "1", IdEol: "in-house", ManualEol: "2026-11-12"},
		}
		for source, item := range sources {
			t.Run(source+"/"+tt.wantDays, func(t *testing.T) {
				rows, errorOut, _ := getStackTableRows([]stackItem{item}, today)
				if len(rows) != 1 {
					t.Fatalf("got %d rows, want 1", len(rows))
				}
				if rows[0].Status != tt.wantStatus || rows[0].Days != tt.wantDays {
					t.Errorf("status/days = %s/%s, want %s/%s", rows[0].Status, rows[0].Days, tt.wantStatus, tt.wantDays)
				}
				if errorOut != (tt.wantStatus == "EOL") {
					t.Errorf("errorOut = %v for status %s", errorOut, tt.wantStatus)
				}
			})
		}
	}
}

func TestGetStackTableRows(t *testing.T) {
	testutil.UseFakeAPI(t)
	ref := testutil.Date(t, "2026-11-26")

	tests := []struct {
		name           string
		stack          []stackItem
		wantRows       string // software:status, in output order
		wantErrorOut   bool
		wantViolations []string
	}{
		{
			name: "skip",
			stack: []stackItem{
				{Name: "PostgreSQL 14", Version: "14", IdEol: "postgresql", Skip: true},
				{Name: "PostgreSQL 18", Version: "18", IdEol: "postgresql"},
			},
			wantRows: "PostgreSQL 18:OK",
		},
		{
			name: "sorted by status then days, no EOL date last",
			stack: []stackItem{
				{Name: "Go", Version: "1.27", IdEol: "go"},
				{Name: "PostgreSQL 18", Version: "18", IdEol: "postgresql"},
				{Name: "Node.js 22", Version: "22", IdEol: "nodejs"},
				{Name: "PostgreSQL 14", Version: "14", IdEol: "postgresql"},
			},
			wantRows:     "PostgreSQL 14:EOL,Node.js 22:OK,PostgreSQL 18:OK,Go:OK",
			wantErrorOut: true,
		},
		{
			name:         "always-latest on an old version",
			stack:        []stackItem{{Name: "PostgreSQL 18", Version: "18", IdEol: "postgresql", ShouldAlwaysBeLatest: true}},
			wantRows:     "PostgreSQL 18:OK",
			wantErrorOut: true,
			wantViolations: []string{
				"PostgreSQL 18 18 is not the latest version (latest: 19)",
				"PostgreSQL 18 should be in the latest version (current: 18, latest: 19)",
			},
		},
		{
			name:     "always-latest on the latest version",
			stack:    []stackItem{{Name: "Go", Version: "1.27", IdEol: "go", ShouldAlwaysBeLatest: true}},
			wantRows: "Go:OK",
		},
		{
			name:     "lts_strategy any on an active LTS",
			stack:    []stackItem{{Name: "Node.js 22", Version: "22", IdEol: "nodejs", LtsStrategy: "any"}},
			wantRows: "Node.js 22:OK",
		},
		{
			name:     "lts_strategy latest on the latest LTS",
			stack:    []stackItem{{Name: "Node.js 26", Version: "26", IdEol: "nodejs", LtsStrategy: "latest"}},
			wantRows: "Node.js 26:OK",
		},
		{
			name:           "lts_strategy latest on an older LTS",
			stack:          []stackItem{{Name: "Node.js 22", Version: "22", IdEol: "nodejs", LtsStrategy: "latest"}},
			wantRows:       "Node.js 22:OK",
			wantErrorOut:   true,
			wantViolations: []string{"Node.js 22 22 is not the latest LTS version (lts_strategy: latest, latest LTS: 26)"},
		},
		{
			// Node.js 26 was released on 2026-05-05, 205 days before the reference date.
			name:     "lts_strategy latest within the grace period",
			stack:    []stackItem{{Name: "Node.js 22", Version: "22", IdEol: "nodejs", LtsStrategy: "latest", LtsGraceDays: 206}},
			wantRows: "Node.js 22:OK",
		},
		{
			name:           "lts_strategy latest after the grace period",
			stack:          []stackItem{{Name: "Node.js 22", Version: "22", IdEol: "nodejs", LtsStrategy: "latest", LtsGraceDays: 205}},
			wantRows:       "Node.js 22:OK",
			wantErrorOut:   true,
			wantViolations: []string{"Node.js 22 22 is not the latest LTS version (lts_strategy: latest, latest LTS: 26)"},
		},
		{
			name:     "manual_eol on a product known by the API",
			stack:    []stackItem{{Name: "PostgreSQL 14", Version: "14", IdEol: "postgresql", ManualEol: "2030-01-01"}},
			wantRows: "PostgreSQL 14:OK",
		},
		{
			name:           "invalid manual_eol",
			stack:          []stackItem{{Name: "In-house", Version: "1", IdEol: "in-house", ManualEol: "01/01/2030"}},
			wantRows:       "",
			wantErrorOut:   true,
			wantViolations: []string{"In-house 1 has invalid manual_eol date format: 01/01/2030 (expected YYYY-MM-DD)"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows, errorOut, violations := getStackTableRows(tt.stack, ref)
			got := make([]string, len(rows))
			for i, r := range rows {
				got[i] = r.Software + ":" + r.Status
			}
			if strings.Join(got, ",") != tt.wantRows {
				t.Errorf("rows = %s, want %s", strings.Join(got, ","), tt.wantRows)
			}
			if errorOut != tt.wantErrorOut {
				t.Errorf("errorOut = %v, want %v", errorOut, tt.wantErrorOut)
			}
			if strings.Join(violations, "|") != strings.Join(tt.wantViolations, "|") {
				t.Errorf("violations = %q, want %q", violations, tt.wantViolations)
			}
		})
	}
}

func TestGetStackTableRowsScores(t *testing.T) {
	testutil.UseFakeAPI(t)
	rows, _, _ := getStackTableRows([]stackItem{
		{Name: "Node.js 26", Version: "26", IdEol: "nodejs"},
		{Name: "Node.js 24", Version: "24", IdEol: "nodejs"},
		{Name: "Node.js 22", Version: "22", IdEol: "nodejs"},
		{Name: "PostgreSQL 17", Version: "17", IdEol: "postgresql"},
		{Name: "PostgreSQL 14", Version: "14", IdEol: "postgresql"},
	}, testutil.RefDate)

	// latest / LTS behind the latest LTS / LTS nearing EOL (155 days) / major lag non LTS / past EOL
	want := map[string]int{"Node.js 26": 100, "Node.js 24": 75, "Node.js 22": 35, "PostgreSQL 17": 60, "PostgreSQL 14": 0}
	for _, r := range rows {
		if r.EolHealthScore != want[r.Software] {
			t.Errorf("%s score = %d, want %d", r.Software, r.EolHealthScore, want[r.Software])
		}
	}
}
