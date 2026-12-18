package check

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/Masterminds/semver/v3"
	"golang.org/x/term"
	"gopkg.in/yaml.v3"

	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/table"
	"github.com/opt-nc/geol/v2/utilities"
	"github.com/phuslu/log"
	"github.com/spf13/cobra"
)

func init() {
	CheckCmd.AddCommand(InitCmd)
	CheckCmd.Flags().StringP("file", "f", ".geol.yaml", "File to check (default .geol.yaml)")
	CheckCmd.Flags().String("app-name", defaultAppName, "Report title when components are given as arguments")
	CheckCmd.Flags().BoolP("strict", "s", false, "Exit with error if any product is EOL")
	CheckCmd.Flags().Bool("markdown", false, "Output in Markdown format (default)")
	CheckCmd.Flags().Bool("json", false, "Output in JSON format")
	CheckCmd.Flags().Bool("parquet", false, "Output in Parquet format (binary, redirect to a file)")
	CheckCmd.Flags().Bool("csv", false, "Output in CSV format")
	CheckCmd.MarkFlagsMutuallyExclusive("markdown", "json", "parquet", "csv")
	CheckCmd.Flags().StringP("date", "d", "", "Reference date for EOL calculations (format YYYY-MM-DD, default: today)")
	CheckCmd.Flags().Int("warn-days", defaultWarnDays, "Number of days before EOL at which a component is reported as WARN (overrides warn_days from the YAML file)")
}

// defaultWarnDays is the built-in number of days before EOL at which a component gets the WARN status.
const defaultWarnDays = 30

type stackItem struct {
	Name                 string `yaml:"name"`
	Version              string `yaml:"version"`
	IdEol                string `yaml:"id_eol"`
	Skip                 bool   `yaml:"skip,omitempty"`
	ShouldAlwaysBeLatest bool   `yaml:"always-latest,omitempty"`
	ManualEol            string `yaml:"manual_eol,omitempty"`
	LtsStrategy          string `yaml:"lts_strategy,omitempty"`   // "any" or "latest"
	LtsGraceDays         int    `yaml:"lts_grace_days,omitempty"` // grace period (days) before failing when a newer LTS exists; only applies to lts_strategy: "latest"
	WarnDays             *int   `yaml:"warn_days,omitempty"`      // per-component override of the "nearing EOL" threshold (days)
}

type geolDefaults struct {
	WarnDays *int `yaml:"warn_days,omitempty"` // default "nearing EOL" threshold (days) for all components
}

type geolConfig struct {
	AppName  string       `yaml:"app_name"`
	Defaults geolDefaults `yaml:"defaults,omitempty"`
	Stack    []stackItem  `yaml:"stack"`
}

// parseStackArgs converts <id_eol>@<version> arguments into stack items.
func parseStackArgs(args []string) ([]stackItem, error) {
	items := make([]stackItem, 0, len(args))
	for _, arg := range args {
		idx := strings.LastIndex(arg, "@")
		id, version := "", ""
		if idx >= 0 {
			id, version = strings.TrimSpace(arg[:idx]), strings.TrimSpace(arg[idx+1:])
		}
		if id == "" || version == "" {
			return nil, fmt.Errorf("invalid component %q: expected <id_eol>@<version>, e.g. geol check postgresql@14 nodejs@22", arg)
		}
		items = append(items, stackItem{Name: id + " " + version, IdEol: id, Version: version})
	}
	return items, nil
}

// resolveWarnDays applies the precedence: --warn-days flag > component warn_days >
// defaults.warn_days > built-in default (30).
func resolveWarnDays(flagValue, componentValue, defaultsValue *int) int {
	for _, v := range []*int{flagValue, componentValue, defaultsValue} {
		if v != nil {
			return *v
		}
	}
	return defaultWarnDays
}

type stackTableRow struct {
	Software string `json:"software"`
	// Label is the endoflife.date human-readable product name (e.g. "Apache Maven"); empty when unknown.
	Label         string `json:"label"`
	Version       string `json:"version"`
	EolDate       string `json:"eol_date"`
	Status        string `json:"status"`
	Days          string `json:"days"`
	IsLatest      bool   `json:"is_latest"`
	LatestVersion string `json:"latest_version"`
	LtsStrategy   string `json:"lts_strategy,omitempty"`
	WarnDays      int    `json:"warn_days"`
	// EolHealthScore is a 0-100 "technical debt" score computed by an EOL scoring function
	// (see standardEolScore). Named eol_health_score (rather than score) so it isn't confused
	// with the overall stack score exposed at the top level of the JSON output.
	// It is null for UNKNOWN components, which are excluded from scoring.
	EolHealthScore *int `json:"eol_health_score"`
	// Error and DidYouMean are only set for UNKNOWN components (they could not be checked).
	Error      *rowError `json:"error,omitempty"`
	DidYouMean string    `json:"did_you_mean,omitempty"`

	idEol string
}

const statusUnknown = "UNKNOWN"

// Error types reported in the "error" field of an UNKNOWN component.
const (
	errTypeProductNotFound = "product_not_found"
	errTypeVersionNotFound = "version_not_found"
	errTypeAPI             = "api_error" // network error or unexpected API response (retryable)
)

// exitCodeIncomplete is the exit code returned when at least one component could not be checked.
const exitCodeIncomplete = 2

type rowError struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

// lookupError is a per-component lookup failure carrying a machine-readable type.
type lookupError struct {
	Type       string
	Message    string
	DidYouMean string
}

func (e *lookupError) Error() string { return e.Message }

// productNotFound builds the lookup error for an unknown id_eol, with the best suggestion if any.
func productNotFound(idEol string, products map[string][]string) *lookupError {
	suggestions := utilities.SuggestProductsFromCache(idEol, products)
	le := &lookupError{Type: errTypeProductNotFound, Message: utilities.ProductNotFoundMessage(idEol, suggestions)}
	if len(suggestions) > 0 {
		le.DidYouMean = suggestions[0].Name
	}
	return le
}

// unknownRow builds the row reported for a component that could not be checked.
func unknownRow(item stackItem, warnDays int, err error) stackTableRow {
	var le *lookupError
	if !errors.As(err, &le) {
		le = &lookupError{Type: errTypeAPI, Message: err.Error()}
	}
	return stackTableRow{
		idEol:         item.IdEol,
		Software:      item.Name,
		Version:       item.Version,
		Status:        statusUnknown,
		Days:          "-",
		LatestVersion: "-",
		LtsStrategy:   item.LtsStrategy,
		WarnDays:      warnDays,
		Error:         &rowError{Type: le.Type, Message: le.Message},
		DidYouMean:    le.DidYouMean,
	}
}

// unknownSummary lists the components that could not be checked, one per line.
func unknownSummary(rows []stackTableRow) string {
	var lines []string
	for _, r := range rows {
		if r.Status != statusUnknown || r.Error == nil {
			continue
		}
		line := fmt.Sprintf("%s (%s): %s", r.Software, r.Version, strings.ReplaceAll(r.Error.Type, "_", " "))
		if r.DidYouMean != "" {
			line += fmt.Sprintf(", did you mean %q?", r.DidYouMean)
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return ""
	}
	return fmt.Sprintf("%d %s could not be checked:\n- %s", len(lines), plural(len(lines), "component", "components"), strings.Join(lines, "\n- "))
}

// statusSummary groups component names ("software version") by status.
type statusSummary struct {
	Eol     []string `json:"eol"`
	Warn    []string `json:"warn"`
	Ok      []string `json:"ok"`
	Unknown []string `json:"unknown"`
}

func computeStatusSummary(rows []stackTableRow) statusSummary {
	s := statusSummary{Eol: []string{}, Warn: []string{}, Ok: []string{}, Unknown: []string{}}
	for _, r := range rows {
		name := r.Software
		if r.Label != "" {
			name = r.Label + " " + r.Version
		} else if !strings.HasSuffix(name, " "+r.Version) {
			name = strings.TrimSpace(name + " " + r.Version)
		}
		switch r.Status {
		case "EOL":
			s.Eol = append(s.Eol, name)
		case "WARN":
			s.Warn = append(s.Warn, name)
		case statusUnknown:
			s.Unknown = append(s.Unknown, name)
		default:
			s.Ok = append(s.Ok, name)
		}
	}
	return s
}

func renderStatusSummary(s statusSummary, warnDays int) string {
	line := func(label string, names []string) string {
		list := "-"
		if len(names) > 0 {
			list = strings.Join(names, ", ")
		}
		return fmt.Sprintf("%s (%d): %s", label, len(names), list)
	}
	return strings.Join([]string{
		line("EOL", s.Eol),
		line(fmt.Sprintf("WARN within %d days", warnDays), s.Warn),
		line("OK", s.Ok),
		line("UNKNOWN", s.Unknown),
	}, "\n\n")
}

func countUnknown(rows []stackTableRow) int {
	n := 0
	for _, r := range rows {
		if r.Status == statusUnknown {
			n++
		}
	}
	return n
}

func intPtr(v int) *int { return &v }

// riskThresholdDays is the number of days before EOL at which a component is considered an
// "upcoming risk". This mirrors RISK_THRESHOLD_DAYS in the geol-check-report.qmd notebook.
const riskThresholdDays = 180

// standardEolScore is geol's default, built-in EOL scoring formula, mirroring the
// compute_health_score() logic from assets/_templates/notebooks/check/geol-check-report.qmd.
// It returns a score between 0 (fully past EOL) and 100 (up to date), based on:
//   - 0 when the component is already past its EOL date
//   - 30/35/45 when the component is nearing EOL (less than riskThresholdDays remaining),
//     with higher scores awarded to LTS versions (and the highest to the latest LTS version)
//   - 100 when the component is on the latest available version (no lag)
//   - 60/75/95 when a newer major version is available ("Major Lag"), with higher scores
//     awarded to LTS versions (and the highest to the latest LTS version)
//   - 80 when only a newer minor/patch version is available ("Minor Lag")
func standardEolScore(eolDate string, referenceDate time.Time, isLatest bool, version, latestVersion string, isLts, isLatestLts bool) int {
	if eolDate != "" {
		if eolT, err := time.Parse("2006-01-02", eolDate); err == nil {
			daysUntilEol := int(eolT.Sub(referenceDate).Hours() / 24)
			switch {
			case daysUntilEol < 0:
				return 0
			case daysUntilEol < riskThresholdDays:
				switch {
				case isLts && isLatestLts:
					return 45
				case isLts:
					return 35
				default:
					return 30
				}
			}
		}
	}

	if isLatest || latestVersion == "" || version == latestVersion {
		return 100
	}

	// Component is behind the latest known version: determine whether the lag is a major
	// version bump ("Major Lag") or just a minor/patch bump ("Minor Lag").
	isMajorLag := false
	v, errV := semver.NewVersion(version)
	lv, errL := semver.NewVersion(latestVersion)
	if errV == nil && errL == nil {
		isMajorLag = v.Major() != lv.Major()
	} else {
		// Fall back to a naive string comparison, matching the qmd notebook's fallback.
		isMajorLag = strings.SplitN(version, ".", 2)[0] != strings.SplitN(latestVersion, ".", 2)[0]
	}
	if isMajorLag {
		switch {
		case isLts && isLatestLts:
			return 95
		case isLts:
			return 75
		default:
			return 60
		}
	}
	return 80
}

// isVersionLts reports whether version matches (or is a sub-version of, e.g. "24.04.1" for
// cycle "24.04") one of the given active LTS cycles, and whether it matches the latest LTS cycle.
func isVersionLts(version string, activeLts []string, latestLts string) (isLts, isLatestLts bool) {
	for _, cycle := range activeLts {
		if version == cycle || strings.HasPrefix(version, cycle+".") {
			isLts = true
			break
		}
	}
	if isLts && latestLts != "" && (version == latestLts || strings.HasPrefix(version, latestLts+".")) {
		isLatestLts = true
	}
	return isLts, isLatestLts
}

// stackScore holds the overall stack debt score, along with a color and a human-readable
// message meant for display purposes (e.g. JSON "score" field, dashboards, badges).
type stackScore struct {
	Value   int    `json:"value"`
	Color   string `json:"color"`
	Message string `json:"message"`
	Eol     int    `json:"eol"`
	Warn    int    `json:"warn"`
	Total   int    `json:"total"`
	// Unchecked is the number of UNKNOWN components, excluded from the average.
	Unchecked int `json:"unchecked,omitempty"`
}

func plural(n int, singular, pluralForm string) string {
	if n == 1 {
		return singular
	}
	return pluralForm
}

// computeStackScore returns the average debt score across all scored components, along
// with a color/message pair summarizing the overall stack health.
func computeStackScore(rows []stackTableRow) stackScore {
	if len(rows) == 0 {
		return stackScore{Value: 100, Color: "green", Message: "Healthy — No software components to evaluate"}
	}

	total, eol, warn, unchecked := 0, 0, 0, 0
	for _, r := range rows {
		if r.Status == statusUnknown || r.EolHealthScore == nil {
			unchecked++
			continue
		}
		total += *r.EolHealthScore
		switch r.Status {
		case "EOL":
			eol++
		case "WARN":
			warn++
		}
	}
	n := len(rows) - unchecked
	if n == 0 {
		return stackScore{Color: "red", Message: fmt.Sprintf("Unknown — None of the %d software components could be checked", unchecked), Unchecked: unchecked}
	}
	avg := int(math.Round(float64(total) / float64(n)))
	s := stackScore{Value: avg, Eol: eol, Warn: warn, Total: n, Unchecked: unchecked}

	switch {
	case eol > 0:
		rating := "Needs Attention"
		s.Color = "orange"
		if avg < 50 {
			rating = "Critical"
			s.Color = "red"
		}
		s.Message = fmt.Sprintf("%s — %d of %d %s past end-of-life", rating, eol, n, plural(eol, "component is", "components are"))
	case warn > 0:
		s.Color = "orange"
		s.Message = fmt.Sprintf("Needs Attention — %d of %d %s end-of-life soon", warn, n, plural(warn, "component reaches", "components reach"))
	case total == 100*n:
		s.Color = "green"
		s.Message = "Healthy — All software components are up to date"
	case avg >= 80:
		s.Color = "green"
		s.Message = "Healthy — Some software components are behind the latest version"
	case avg >= 50:
		s.Color = "orange"
		s.Message = "Needs Attention — Some software components are not up to date"
	default:
		s.Color = "red"
		s.Message = "Critical — Several software components are severely outdated"
	}
	if unchecked > 0 {
		s.Message += fmt.Sprintf("; %d %s could not be checked", unchecked, plural(unchecked, "component", "components"))
	}
	return s
}

// renderScoreValue colorizes a per-component debt score for terminal/markdown table display.
func renderScoreValue(value int) string {
	switch {
	case value >= 80:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("46")).Render(fmt.Sprintf("%d", value))
	case value >= 50:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("208")).Render(fmt.Sprintf("%d", value))
	default:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("196")).Render(fmt.Sprintf("%d", value))
	}
}

// renderStackScore renders a two-paragraph summary of the overall stack debt score: a bold
// "score + rating" headline, followed by the descriptive message as its own paragraph. Splitting
// them avoids stacking two em-dashes on a single line (e.g. "21/100 — Critical — Several..."),
// which is hard to parse both in a terminal and once rendered as plain markdown text. A blank
// line separates them so markdown renderers treat them as two distinct paragraphs instead of
// joining them into a single reflowed line.
func renderStackScore(score stackScore) string {
	colorCode := map[string]string{"green": "46", "orange": "208", "red": "196"}[score.Color]
	if colorCode == "" {
		colorCode = "252"
	}
	rating := score.Message
	description := ""
	if idx := strings.Index(score.Message, " — "); idx != -1 {
		rating = score.Message[:idx]
		description = score.Message[idx+len(" — "):]
	}
	headline := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(colorCode)).
		Render(fmt.Sprintf("%d/100 (%s)", score.Value, rating))
	if description == "" {
		return headline
	}
	return headline + "\n\n" + description
}

// renderSectionHeader renders a markdown-style "### " subsection header. Using real markdown
// heading syntax means it stays meaningful once redirected to a .md file (rendered as an actual
// heading, e.g. in a ToC), while still standing out visually in a terminal thanks to the styling.
func renderSectionHeader(title string) string {
	return lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("63")).Render("### " + title)
}

// getStackTableRows returns a slice of StackTableRow for a given stack and today date
// flagWarnDays (--warn-days) and defaultsWarnDays (defaults.warn_days) are nil when unset.
func getStackTableRows(stack []stackItem, today time.Time, flagWarnDays, defaultsWarnDays *int) ([]stackTableRow, bool, []string) {
	rows := []stackTableRow{}
	errorOut := false
	violations := []string{}

	var labels utilities.ProductsFile
	if productsPath, err := utilities.GetProductsPath(); err == nil {
		labels, _ = utilities.GetProductsWithCacheRefresh(nil, productsPath)
	}
	// displayName is the label (falling back to the id) shown in log messages.
	displayName := func(item stackItem) string {
		if l := labels.ProductLabel(item.IdEol); l != "" {
			return l
		}
		return item.IdEol
	}

	for _, item := range stack {
		// Skip items marked with skip: true
		if item.Skip {
			log.Info().Msgf("Found skip:true for %s %s, product will be skipped", item.Name, item.Version)
			continue
		}
		warnDays := resolveWarnDays(flagWarnDays, item.WarnDays, defaultsWarnDays)

		// Handle items with manual_eol set (product not in eol.date API)
		if item.ManualEol != "" {
			// Check if product exists in the API cache
			productsPath, err := utilities.GetProductsPath()
			if err == nil {
				products, err := utilities.GetProductsWithCacheRefresh(nil, productsPath)
				if err == nil {
					prod := item.IdEol
					found := false
					for name, aliases := range products.Products {
						if strings.EqualFold(prod, name) {
							found = true
							break
						}
						for _, alias := range aliases {
							if strings.EqualFold(prod, alias) {
								found = true
								break
							}
						}
						if found {
							break
						}
					}
					if found {
						log.Warn().Msgf("Product %s is available in eol.date API but has manual_eol set. Consider removing manual_eol to use official EOL data", item.Name)
					}
				}
			}

			log.Info().Msgf("Using manual EOL date for %s %s: %s (product not available in eol.date API)", item.Name, item.Version, item.ManualEol)
			eolDate := item.ManualEol
			manualIsLts, manualIsLatestLts := false, false
			if activeLts, latestLts, _, ltsErr := lookupLtsInfo(item.IdEol); ltsErr == nil {
				manualIsLts, manualIsLatestLts = isVersionLts(item.Version, activeLts, latestLts)
			}
			var status string
			var daysStr string
			var daysInt int
			eolT, parseErr := time.Parse("2006-01-02", eolDate)
			if parseErr != nil {
				log.Error().Msgf("Invalid manual_eol date format for %s %s: %s (expected YYYY-MM-DD)", item.Name, item.Version, item.ManualEol)
				violations = append(violations, fmt.Sprintf("%s %s has invalid manual_eol date format: %s (expected YYYY-MM-DD)", item.Name, item.Version, item.ManualEol))
				errorOut = true
				continue
			}
			daysInt = int(eolT.Sub(today).Hours() / 24)
			daysStr = fmt.Sprintf("%d", daysInt)
			if daysInt < 0 {
				status = "EOL"
				errorOut = true
				years := -daysInt / 365
				months := (-daysInt % 365) / 30
				days := (-daysInt % 365) % 30
				log.Error().Msgf(
					"%s %s (%s) is %dy %dm %dd past EOL (manual EOL: %s)",
					displayName(item), item.Version, item.IdEol, years, months, days, eolDate,
				)
			} else if daysInt < warnDays {
				status = "WARN"
				log.Warn().Msgf(
					"%s %s (%s) is nearing EOL in %dd (manual EOL: %s, warn_days: %d)",
					displayName(item), item.Version, item.IdEol, daysInt, eolDate, warnDays,
				)
			} else {
				status = "OK"
			}
			rows = append(rows, stackTableRow{
				idEol:          item.IdEol,
				Software:       item.Name,
				Version:        item.Version,
				EolDate:        eolDate,
				Status:         status,
				Days:           daysStr,
				IsLatest:       false,
				LatestVersion:  "-",
				WarnDays:       warnDays,
				EolHealthScore: intPtr(standardEolScore(eolDate, today, false, item.Version, "", manualIsLts, manualIsLatestLts)),
			})
			continue
		}

		// Handle lts_strategy enforcement
		var lookedUpActiveLts []string
		var lookedUpLatestLts string
		if item.LtsStrategy != "" {
			activeLts, latestLts, latestLtsDate, ltsErr := lookupLtsInfo(item.IdEol)
			if ltsErr != nil {
				log.Error().Msgf("%s: LTS strategy check failed: %v", item.Name, ltsErr)
				rows = append(rows, unknownRow(item, warnDays, ltsErr))
				continue
			}
			lookedUpActiveLts, lookedUpLatestLts = activeLts, latestLts
			if len(activeLts) == 0 {
				msg := fmt.Sprintf("%s (%s): lts_strategy is set to '%s' but no active LTS versions are available for this product", item.Name, item.IdEol, item.LtsStrategy)
				log.Error().Msg(msg)
				violations = append(violations, msg)
				errorOut = true
			}

			switch item.LtsStrategy {
			case "any":
				isLts := false
				for _, lts := range activeLts {
					if lts == item.Version {
						isLts = true
						break
					}
				}
				if !isLts && len(activeLts) > 0 {
					msg := fmt.Sprintf("%s %s: lts_strategy 'any' requires an active LTS version, but %s is not LTS (active LTS: %s)", item.Name, item.Version, item.Version, strings.Join(activeLts, ", "))
					log.Error().Msg(msg)
					violations = append(violations, msg)
					errorOut = true
				}
			case "latest":
				if len(activeLts) > 0 && item.Version != latestLts {
					// Apply grace period: if lts_grace_days > 0 and the latest LTS was released
					// less than lts_grace_days days ago, warn instead of failing.
					withinGrace := false
					if item.LtsGraceDays > 0 && latestLtsDate != "" {
						if ltsRelDate, parseErr := time.Parse("2006-01-02", latestLtsDate); parseErr == nil {
							daysSinceLatestLts := int(today.Sub(ltsRelDate).Hours() / 24)
							if daysSinceLatestLts < item.LtsGraceDays {
								withinGrace = true
								log.Warn().Msgf(
									"%s %s: lts_strategy 'latest' — newer LTS %s was released %dd ago (grace period: %dd). Update before grace period expires.",
									item.Name, item.Version, latestLts, daysSinceLatestLts, item.LtsGraceDays,
								)
							}
						}
					}
					if !withinGrace {
						log.Error().Msgf("%s %s: lts_strategy 'latest' requires the latest LTS version (%s), but got %s", item.Name, item.Version, latestLts, item.Version)
						violations = append(violations, fmt.Sprintf("%s %s is not the latest LTS version (lts_strategy: latest, latest LTS: %s)", item.Name, item.Version, latestLts))
						errorOut = true
					}
				}
			}
		}

		eolDate, isLatest, latestVersion, eolLookupErr := lookupEolDate(item.IdEol, item.Version, today)
		if eolLookupErr != nil {
			log.Error().Msgf("%s: %v", item.Name, eolLookupErr)
			rows = append(rows, unknownRow(item, warnDays, eolLookupErr))
			continue
		}

		// Determine LTS status for score computation, reusing the lookup already performed
		// above for lts_strategy enforcement when available, to avoid a duplicate API call.
		activeLtsForScore, latestLtsForScore := lookedUpActiveLts, lookedUpLatestLts
		if item.LtsStrategy == "" {
			if fetchedActiveLts, fetchedLatestLts, _, ltsErr := lookupLtsInfo(item.IdEol); ltsErr == nil {
				activeLtsForScore, latestLtsForScore = fetchedActiveLts, fetchedLatestLts
			}
		}
		isLts, isLatestLts := isVersionLts(item.Version, activeLtsForScore, latestLtsForScore)
		var status string
		var daysStr string
		var daysInt int
		var eolT time.Time
		if eolDate != "" {
			eolT, _ = time.Parse("2006-01-02", eolDate)
			daysInt = int(eolT.Sub(today).Hours() / 24)
			daysStr = fmt.Sprintf("%d", daysInt)
			if daysInt < 0 {
				status = "EOL"
				errorOut = true
				// Calculate the time elapsed since EOL
				years := -daysInt / 365
				months := (-daysInt % 365) / 30
				days := (-daysInt % 365) % 30
				log.Error().Msgf(
					"%s %s (%s) is %dy %dm %dd past EOL (EOL: %s)",
					displayName(item), item.Version, item.IdEol, years, months, days, eolDate,
				)
			} else if daysInt < warnDays {
				status = "WARN"
				log.Warn().Msgf(
					"%s %s (%s) is nearing EOL in %dd (EOL: %s, warn_days: %d)",
					displayName(item), item.Version, item.IdEol, daysInt, eolDate, warnDays,
				)
			} else {
				status = "OK"
			}
		} else {
			daysStr = "-"
			status = "OK"
		}
		rows = append(rows, stackTableRow{
			idEol:          item.IdEol,
			Software:       item.Name,
			Version:        item.Version,
			EolDate:        eolDate,
			Status:         status,
			Days:           daysStr,
			IsLatest:       isLatest,
			LatestVersion:  latestVersion,
			LtsStrategy:    item.LtsStrategy,
			WarnDays:       warnDays,
			EolHealthScore: intPtr(standardEolScore(eolDate, today, isLatest, item.Version, latestVersion, isLts, isLatestLts)),
		})

		// Check always-latest flag
		if item.ShouldAlwaysBeLatest && !isLatest {
			violations = append(violations, fmt.Sprintf("%s %s is not the latest version (latest: %s)", item.Name, item.Version, latestVersion))
			violations = append(violations, fmt.Sprintf("%s should be in the latest version (current: %s, latest: %s)", item.Name, item.Version, latestVersion))
			errorOut = true
		}
	}
	// Sort rows by Status: EOL, WARN, OK, INFO, then by Days (from smallest to largest)
	statusOrder := map[string]int{"EOL": 0, "WARN": 1, "OK": 2}
	sort.SliceStable(rows, func(i, j int) bool {
		orderI, okI := statusOrder[rows[i].Status]
		orderJ, okJ := statusOrder[rows[j].Status]
		if !okI {
			orderI = 99
		}
		if !okJ {
			orderJ = 99
		}
		if orderI != orderJ {
			return orderI < orderJ
		}
		// If status is identical, sort by Days ascending ("-" at the end), comparing as int
		if rows[i].Days == "-" && rows[j].Days != "-" {
			return false
		}
		if rows[i].Days != "-" && rows[j].Days == "-" {
			return true
		}
		if rows[i].Days == "-" && rows[j].Days == "-" {
			return false // equal, do not change order
		}
		// Both are int, compare as int
		var di, dj int
		_, erri := fmt.Sscanf(rows[i].Days, "%d", &di)
		_, errj := fmt.Sscanf(rows[j].Days, "%d", &dj)
		if erri == nil && errj == nil {
			return di < dj
		}
		// fallback to lexicographical if problem
		return rows[i].Days < rows[j].Days
	})
	for i := range rows {
		rows[i].Label = labels.ProductLabel(rows[i].idEol)
	}
	return rows, errorOut, violations
}

// findVersionSuggestion fetches all releases for a product and uses semver to suggest
// a valid release name that best matches the given version (by major.minor, then major).
// Returns an empty string if no suggestion is found or the version is already valid.
func findVersionSuggestion(prod, version string) string {
	v, err := semver.NewVersion(version)
	if err != nil {
		return ""
	}

	url := utilities.APIUrl + "products/" + prod
	resp, err := http.Get(url)
	if err != nil {
		return ""
	}
	body, err := io.ReadAll(resp.Body)
	if cerr := resp.Body.Close(); cerr != nil || err != nil || resp.StatusCode != 200 {
		return ""
	}

	var apiRespProd struct {
		Result struct {
			Releases []struct {
				Name string `json:"name"`
			} `json:"releases"`
		} `json:"result"`
	}
	if err := json.Unmarshal(body, &apiRespProd); err != nil {
		return ""
	}

	releases := apiRespProd.Result.Releases

	// First pass: match on major.minor
	for _, rel := range releases {
		rv, err := semver.NewVersion(rel.Name)
		if err != nil {
			continue
		}
		if rv.Major() == v.Major() && rv.Minor() == v.Minor() {
			return rel.Name
		}
	}
	// Second pass: match on major only
	for _, rel := range releases {
		rv, err := semver.NewVersion(rel.Name)
		if err != nil {
			continue
		}
		if rv.Major() == v.Major() {
			return rel.Name
		}
	}
	return ""
}

// lookupEolDate returns the EOL date for a given id_eol and version, along with whether the
// version is the latest cycle available as of referenceDate, and the name of that latest cycle.
// Cycles released after referenceDate are excluded so that Latest/Is Latest reflect what was
// available at the reference point in time rather than the current API snapshot.
func lookupEolDate(idEol, version string, referenceDate time.Time) (string, bool, string, error) {
	// Try to get products cache path
	productsPath, err := utilities.GetProductsPath()
	if err != nil {
		return "", false, "", fmt.Errorf("error retrieving products path: %w", err)
	}

	// Get products from cache (refresh if needed)
	products, err := utilities.GetProductsWithCacheRefresh(nil, productsPath)
	if err != nil {
		return "", false, "", fmt.Errorf("error retrieving products from cache: %w", err)
	}

	prod := idEol

	found := false
	for name, aliases := range products.Products {
		if strings.EqualFold(prod, name) {
			found = true
			prod = name
			break
		}
		for _, alias := range aliases {
			if strings.EqualFold(prod, alias) {
				found = true
				prod = name
				break
			}
		}
		if found {
			break
		}
	}

	if !found {
		return "", false, "", productNotFound(idEol, products.Products)
	}

	if len(prod) > 0 {
		url := utilities.APIUrl + "products/" + prod + "/releases/" + version
		resp, err := http.Get(url)
		if err != nil {
			return "", false, "", fmt.Errorf("error requesting %s: %w", prod, err)
		}
		body, err := io.ReadAll(resp.Body)
		if cerr := resp.Body.Close(); cerr != nil {
			return "", false, "", fmt.Errorf("error closing HTTP body for %s: %w", prod, cerr)
		}
		if err != nil {
			return "", false, "", fmt.Errorf("error reading response for %s: %w", prod, err)
		}
		if resp.StatusCode != 200 {
			if resp.StatusCode != http.StatusNotFound {
				return "", false, "", fmt.Errorf("error requesting %s version %s (status %d)", prod, version, resp.StatusCode)
			}
			suggestion := findVersionSuggestion(prod, version)
			if suggestion != "" {
				log.Warn().Msgf("Version %q not found for product %q in endoflife.date. Did you mean %q? Consider updating your .geol.yaml to: version: \"%s\"", version, prod, suggestion, suggestion)
			}
			return "", false, "", &lookupError{Type: errTypeVersionNotFound, Message: fmt.Sprintf("version %s not found for %s", version, prod), DidYouMean: suggestion}
		}
		var apiResp struct {
			Result struct {
				Name    string `json:"name"`
				EolFrom string `json:"eolFrom"`
				IsEol   bool   `json:"isEol"`
			} `json:"result"`
		}

		if err := json.Unmarshal(body, &apiResp); err != nil {
			return "", false, "", fmt.Errorf("error decoding JSON for %s: %w", prod, err)
		}

		url = utilities.APIUrl + "products/" + prod
		resp, err = http.Get(url)
		if err != nil {
			return "", false, "", fmt.Errorf("error requesting %s: %w", prod, err)
		}
		body, err = io.ReadAll(resp.Body)
		if cerr := resp.Body.Close(); cerr != nil {
			return "", false, "", fmt.Errorf("error closing HTTP body for %s: %w", prod, cerr)
		}
		if err != nil {
			return "", false, "", fmt.Errorf("error reading response for %s: %w", prod, err)
		}
		if resp.StatusCode != 200 {
			return "", false, "", fmt.Errorf("product %s not found (status %d)", prod, resp.StatusCode)
		}
		var apiRespProd struct {
			Result struct {
				Releases []struct {
					Name        string `json:"name"`
					ReleaseDate string `json:"releaseDate"`
				} `json:"releases"`
			} `json:"result"`
		}

		if err := json.Unmarshal(body, &apiRespProd); err != nil {
			return "", false, "", fmt.Errorf("error decoding JSON for %s: %w", prod, err)
		}

		// Determine latest cycle available as of referenceDate by excluding cycles
		// whose releaseDate is after the reference date.
		isLatest := false
		latestVersion := ""
		for _, rel := range apiRespProd.Result.Releases {
			if rel.ReleaseDate != "" {
				relDate, parseErr := time.Parse("2006-01-02", rel.ReleaseDate)
				if parseErr == nil && relDate.After(referenceDate) {
					continue
				}
			}
			// API returns releases newest-first; the first one that passes the
			// date filter is the latest cycle available at referenceDate.
			latestVersion = rel.Name
			break
		}
		if latestVersion != "" && latestVersion == version {
			isLatest = true
		}

		return apiResp.Result.EolFrom, isLatest, latestVersion, nil
	}
	return "", false, "", nil
}

// lookupLtsInfo returns the currently active LTS release names (isLts=true, isEol=false) for a product,
// ordered from latest to oldest, the name of the latest active LTS release, and its release date.
// Returns an error if the product is not found or the API call fails.
// lookupLtsInfo returns:
//   - activeLts: slice of active LTS release names (isLts=true, isEol=false), newest first
//   - latestLts: name of the latest active LTS release
//   - latestLtsReleaseDate: release date of the latest active LTS (YYYY-MM-DD), empty if unknown
//   - error
func lookupLtsInfo(idEol string) ([]string, string, string, error) {
	productsPath, err := utilities.GetProductsPath()
	if err != nil {
		return nil, "", "", fmt.Errorf("error retrieving products path: %w", err)
	}
	products, err := utilities.GetProductsWithCacheRefresh(nil, productsPath)
	if err != nil {
		return nil, "", "", fmt.Errorf("error retrieving products from cache: %w", err)
	}

	prod := idEol
	found := false
	for name, aliases := range products.Products {
		if strings.EqualFold(prod, name) {
			found = true
			prod = name
			break
		}
		for _, alias := range aliases {
			if strings.EqualFold(prod, alias) {
				found = true
				prod = name
				break
			}
		}
		if found {
			break
		}
	}
	if !found {
		return nil, "", "", productNotFound(idEol, products.Products)
	}

	url := utilities.APIUrl + "products/" + prod
	resp, err := http.Get(url)
	if err != nil {
		return nil, "", "", fmt.Errorf("error requesting %s: %w", prod, err)
	}
	body, err := io.ReadAll(resp.Body)
	if cerr := resp.Body.Close(); cerr != nil {
		return nil, "", "", fmt.Errorf("error closing HTTP body for %s: %w", prod, cerr)
	}
	if err != nil {
		return nil, "", "", fmt.Errorf("error reading response for %s: %w", prod, err)
	}
	if resp.StatusCode != 200 {
		return nil, "", "", fmt.Errorf("product %s not found (status %d)", prod, resp.StatusCode)
	}

	var apiRespProd struct {
		Result struct {
			Releases []struct {
				Name        string `json:"name"`
				ReleaseDate string `json:"releaseDate"`
				IsLts       bool   `json:"isLts"`
				IsEol       bool   `json:"isEol"`
			} `json:"releases"`
		} `json:"result"`
	}
	if err := json.Unmarshal(body, &apiRespProd); err != nil {
		return nil, "", "", fmt.Errorf("error decoding JSON for %s: %w", prod, err)
	}

	var activeLts []string
	latestLtsDate := ""
	for _, r := range apiRespProd.Result.Releases {
		if r.IsLts && !r.IsEol {
			activeLts = append(activeLts, r.Name)
			if latestLtsDate == "" {
				latestLtsDate = r.ReleaseDate
			}
		}
	}

	latestLts := ""
	if len(activeLts) > 0 {
		latestLts = activeLts[0]
	}
	return activeLts, latestLts, latestLtsDate, nil
}

// renderStackTable renders the stack table using lipgloss/table
func renderStackTable(rows []stackTableRow) string {
	green := lipgloss.NewStyle().Foreground(lipgloss.Color("46"))
	orange := lipgloss.NewStyle().Foreground(lipgloss.Color("208"))
	red := lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	purple := lipgloss.NewStyle().Foreground(lipgloss.Color("141"))

	t := table.New()
	t.Headers(
		"Software", "Label", "Version", "EOL Date", "Status", "Days", "Is Latest", "Latest", "EOL Health Score",
	)
	for _, r := range rows {
		var daysStr string
		var statusStr string
		var latestStr string
		var scoreStr string
		switch r.Status {
		case "EOL":
			statusStr = red.Render(r.Status)
			daysStr = red.Render(r.Days)
		case "OK":
			statusStr = green.Render(r.Status)
			daysStr = green.Render(r.Days)
		case "WARN":
			statusStr = orange.Render(r.Status)
			daysStr = orange.Render(r.Days)
		case statusUnknown:
			statusStr = purple.Render(r.Status)
			daysStr = r.Days
		default:
			statusStr = r.Status
			daysStr = r.Days
		}
		if r.Status == statusUnknown {
			latestStr = "-"
			scoreStr = "-"
		} else {
			scoreStr = renderScoreValue(*r.EolHealthScore)
			if r.IsLatest {
				latestStr = green.Render("true")
			} else {
				latestStr = red.Render("false")
			}
		}
		t.Row(
			r.Software,
			r.Label,
			r.Version,
			r.EolDate,
			statusStr,
			daysStr,
			latestStr,
			r.LatestVersion,
			scoreStr,
		)
	}
	if term.IsTerminal(int(os.Stdout.Fd())) {
		t.Border(lipgloss.RoundedBorder())
	} else {
		t.Border(lipgloss.MarkdownBorder())
	}
	t.BorderBottom(false)
	t.BorderTop(false)
	t.BorderLeft(false)
	t.BorderRight(false)
	t.BorderStyle(lipgloss.NewStyle().BorderForeground(lipgloss.Color("63")))
	t.StyleFunc(func(row, col int) lipgloss.Style {
		padding := 1
		return lipgloss.NewStyle().Foreground(lipgloss.Color("252")).Align(lipgloss.Left).Padding(0, padding)
	})
	return t.Render()
}

// exportRow is the flat row written to CSV/Parquet. Error columns are always present (empty
// when the component was checked) so the DuckDB schema stays stable.
type exportRow struct {
	stackTableRow
	ErrorType  string `json:"error_type"`
	DidYouMean string `json:"did_you_mean"`
}

func toExportRows(rows []stackTableRow) []exportRow {
	out := make([]exportRow, 0, len(rows))
	for _, r := range rows {
		e := exportRow{stackTableRow: r, DidYouMean: r.DidYouMean}
		if r.Error != nil {
			e.ErrorType = r.Error.Type
		}
		out = append(out, e)
	}
	return out
}

const defaultAppName = "Application"

// validationResult holds validation errors categorized by type
type validationResult struct {
	missing    []string
	duplicates []string
	constraint []string
}

// checkRequiredKeys validates required keys in geolConfig and returns categorized errors
func checkRequiredKeys(config geolConfig) validationResult {
	result := validationResult{
		missing:    []string{},
		duplicates: []string{},
		constraint: []string{},
	}

	if len(config.Stack) == 0 {
		result.missing = append(result.missing, "stack")
	}

	if config.Defaults.WarnDays != nil && *config.Defaults.WarnDays < 0 {
		result.missing = append(result.missing, fmt.Sprintf("defaults.warn_days must be >= 0, got %d", *config.Defaults.WarnDays))
	}

	// Check for duplicate names
	namesSeen := make(map[string]int)
	for i, item := range config.Stack {
		if item.Name == "" {
			result.missing = append(result.missing, fmt.Sprintf("stack[%d].name", i))
		} else {
			// Check for duplicate name
			if prevIdx, exists := namesSeen[item.Name]; exists {
				result.duplicates = append(result.duplicates, fmt.Sprintf("duplicate name '%s' at positions %d and %d", item.Name, prevIdx, i))
			}
			namesSeen[item.Name] = i
		}
		// version is always required
		if item.Version == "" {
			result.missing = append(result.missing, fmt.Sprintf("stack[%d].version", i))
		}
		if item.IdEol == "" {
			result.missing = append(result.missing, fmt.Sprintf("stack[%d].id_eol", i))
		}
		if item.LtsStrategy != "" && item.LtsStrategy != "any" && item.LtsStrategy != "latest" {
			result.missing = append(result.missing, fmt.Sprintf("stack[%d].lts_strategy must be 'any' or 'latest', got '%s'", i, item.LtsStrategy))
		}
		if item.LtsGraceDays != 0 && item.LtsStrategy != "latest" {
			result.missing = append(result.missing, fmt.Sprintf("stack[%d].lts_grace_days is only applicable when lts_strategy is 'latest'", i))
		}
		if item.LtsGraceDays < 0 {
			result.missing = append(result.missing, fmt.Sprintf("stack[%d].lts_grace_days must be >= 0, got %d", i, item.LtsGraceDays))
		}
		if item.WarnDays != nil && *item.WarnDays < 0 {
			result.missing = append(result.missing, fmt.Sprintf("stack[%d].warn_days must be >= 0, got %d", i, *item.WarnDays))
		}
		if item.ShouldAlwaysBeLatest && item.LtsStrategy != "" {
			result.constraint = append(result.constraint, fmt.Sprintf("stack[%d] cannot define both always-latest and lts_strategy for the same product", i))
		}
	}
	return result
}

// checkCmd represents the check command
var CheckCmd = &cobra.Command{
	Use:     "check",
	Aliases: []string{"chk"},
	Short:   "Analyzes a stack from a YAML file or <id_eol>@<version> arguments, checks each component’s EOL status.",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return nil
		}
		if cmd.Flags().Changed("file") {
			return fmt.Errorf("components arguments and --file are mutually exclusive")
		}
		_, err := parseStackArgs(args)
		return err
	},
	Long: `The 'check' command analyzes each software component listed in your stack YAML file (default: .geol.yaml), retrieves End-of-Life (EOL) information, and displays the EOL status report. Great to identify outdated software in a given stack.
Components can also be passed directly as <id_eol>@<version> arguments, without any YAML file (per-component options such as lts_strategy stay in the YAML file).
Try using 'geol check init' to generate a sample stack YAML file. See https://opt-nc.github.io/geol/docs/tutorial-basics/check-command for more

A component that cannot be checked (unknown id_eol, version not found, API error) never aborts the audit: it is reported with the UNKNOWN status, an error (product_not_found, version_not_found, api_error) and, when available, a did_you_mean suggestion.

Exit codes:
  0  all components checked, no violation (or EOL found without --strict)
  1  violations found with --strict, or file-level error (file, YAML, flags)
  2  at least one component is UNKNOWN (incomplete audit), reported after the full report; takes precedence over --strict`,
	Example: `geol check
geol check postgresql@14 nodejs@22 debian@13 --date 2026-11-26 --json
geol check postgres@14 node@22 --app-name shop
geol check --file stack.yaml
geol check --warn-days 90
geol check --json
geol check --csv > check.csv
geol check --parquet > check.parquet`,
	Run: func(cmd *cobra.Command, args []string) {
		file, _ := cmd.Flags().GetString("file")
		strict, _ := cmd.Flags().GetBool("strict")
		jsonOutput, _ := cmd.Flags().GetBool("json")
		parquetOutput, _ := cmd.Flags().GetBool("parquet")
		csvOutput, _ := cmd.Flags().GetBool("csv")
		var config geolConfig
		if len(args) > 0 {
			items, err := parseStackArgs(args)
			if err != nil {
				log.Fatal().Msg(err.Error())
			}
			config.Stack = items
			config.AppName, _ = cmd.Flags().GetString("app-name")
			if strings.TrimSpace(config.AppName) == "" {
				config.AppName = defaultAppName
			}
		} else {
			_, err := os.Stat(file)
			if err != nil {
				log.Fatal().Msg("Error: the file does not exist: " + file)
			}

			data, err := os.ReadFile(file)
			if err != nil {
				log.Fatal().Msg("Error reading file: " + err.Error())
			}

			if err := yaml.Unmarshal(data, &config); err != nil {
				log.Fatal().Msg("YAML format error: " + err.Error())
			}

			if strings.TrimSpace(config.AppName) == "" {
				config.AppName = defaultAppName
				log.Warn().Msgf("app_name is not set in %s, using default name %q. Set the app_name key in your YAML file to define it", file, defaultAppName)
			}
		}

		validation := checkRequiredKeys(config)
		hasErrors := false

		// Log missing fields
		if len(validation.missing) > 0 {
			for _, missing := range validation.missing {
				log.Error().Msgf("Missing or empty key: %s", missing)
			}
			hasErrors = true
		}

		// Log duplicate names
		if len(validation.duplicates) > 0 {
			for _, duplicate := range validation.duplicates {
				log.Error().Msg(duplicate)
			}
			hasErrors = true
		}

		// Log constraint errors
		if len(validation.constraint) > 0 {
			for _, constraint := range validation.constraint {
				log.Error().Msgf("Constraint error: %s", constraint)
			}
			hasErrors = true
		}

		if hasErrors {
			log.Fatal().Msg("Validation failed: please fix the errors above")
		}

		utilities.AnalyzeCacheProductsValidity(cmd)
		today := time.Now()
		if dateStr, _ := cmd.Flags().GetString("date"); dateStr != "" {
			parsed, err := time.Parse("2006-01-02", dateStr)
			if err != nil {
				log.Fatal().Msgf("Invalid --date format: %q (expected YYYY-MM-DD)", dateStr)
			}
			today = parsed
			log.Info().Msgf("Using reference date: %s", dateStr)
		}
		var flagWarnDays *int
		if cmd.Flags().Changed("warn-days") {
			v, _ := cmd.Flags().GetInt("warn-days")
			if v < 0 {
				log.Fatal().Msgf("Invalid --warn-days value: %d (must be >= 0)", v)
			}
			flagWarnDays = &v
		}
		rows, errorOut, violations := getStackTableRows(config.Stack, today, flagWarnDays, config.Defaults.WarnDays)
		score := computeStackScore(rows)

		if jsonOutput || parquetOutput || csvOutput {
			var components any = rows
			if parquetOutput || csvOutput {
				components = toExportRows(rows)
			}
			output := struct {
				Title              string        `json:"title"`
				WarnDays           int           `json:"warn_days"`
				Score              []stackScore  `json:"score"`
				Summary            statusSummary `json:"summary"`
				SoftwareComponents any           `json:"software_components"`
			}{
				Title:              config.AppName,
				WarnDays:           resolveWarnDays(flagWarnDays, nil, config.Defaults.WarnDays),
				Score:              []stackScore{score},
				Summary:            computeStatusSummary(rows),
				SoftwareComponents: components,
			}
			jsonData, err := json.MarshalIndent(output, "", "  ")
			if err != nil {
				log.Fatal().Msg("Error generating JSON output: " + err.Error())
			}
			switch {
			case parquetOutput:
				if err := exportCheck(jsonData, "parquet", "(FORMAT parquet)"); err != nil {
					log.Fatal().Msg("Error generating Parquet output: " + err.Error())
				}
			case csvOutput:
				if err := exportCheck(jsonData, "csv", "(FORMAT csv, DELIMITER ',', HEADER)"); err != nil {
					log.Fatal().Msg("Error generating CSV output: " + err.Error())
				}
			default:
				fmt.Println(string(jsonData))
			}
		} else {
			tableStr := renderStackTable(rows)
			styledTitle := lipgloss.NewStyle().
				Bold(true).Foreground(lipgloss.Color("#FFFF88")).
				Background(lipgloss.Color("#5F5FFF")).
				Render("## " + config.AppName)
			_, _ = lipgloss.Println(styledTitle)
			_, _ = lipgloss.Println()
			_, _ = lipgloss.Println(renderSectionHeader("Stack Debt Score"))
			_, _ = lipgloss.Println()
			_, _ = lipgloss.Println(renderStackScore(score))
			_, _ = lipgloss.Println()
			_, _ = lipgloss.Println(renderSectionHeader("Summary by Status"))
			_, _ = lipgloss.Println()
			_, _ = lipgloss.Println(renderStatusSummary(computeStatusSummary(rows), resolveWarnDays(flagWarnDays, nil, config.Defaults.WarnDays)))
			_, _ = lipgloss.Println()
			_, _ = lipgloss.Println(renderSectionHeader("Software Components"))
			_, _ = lipgloss.Println()
			_, _ = lipgloss.Println(tableStr)
			if summary := unknownSummary(rows); summary != "" {
				_, _ = lipgloss.Println()
				_, _ = lipgloss.Println(summary)
			}
		}

		if len(violations) > 0 {
			for _, violation := range violations {
				log.Error().Msg(violation)
			}
		}

		// An incomplete audit always fails (exit code 2), even without --strict.
		if unknown := countUnknown(rows); unknown > 0 {
			log.Error().Msgf("%d %s could not be checked: the audit is incomplete.", unknown, plural(unknown, "component", "components"))
			os.Exit(exitCodeIncomplete)
		}

		if errorOut && strict {
			log.Fatal().Msg("One or more products are past EOL or not in latest version. Exiting with error due to strict mode.")
		}
	},
}
