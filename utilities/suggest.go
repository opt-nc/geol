package utilities

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/table"
	"github.com/phuslu/log"
	"github.com/xrash/smetrics"
	"golang.org/x/term"
)

const (
	suggestThreshold = 0.85
	suggestMax       = 5
	suggestLead      = 0.05
	tagMatchScore    = 0.85
)

// Suggestion is a candidate product for an unknown input.
type Suggestion struct {
	Name  string
	Score float64
}

// normalizeName lowercases and drops separators so "Spring Boot" and "node.js" match "springboot" and "nodejs".
func normalizeName(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '-', '_', '.', ' ':
			return -1
		}
		return r
	}, strings.ToLower(s))
}

func scoreName(input, candidate string) float64 {
	if input == "" || candidate == "" {
		return 0
	}
	if input == candidate {
		return 1
	}
	score := smetrics.JaroWinkler(input, candidate, 0.7, 4)
	if len(input) >= 3 && strings.HasPrefix(candidate, input) {
		score = max(score, 0.99-0.01*float64(len(candidate)-len(input))/float64(len(candidate)))
	}
	if len(input) >= 4 && strings.Contains(candidate, input) {
		score = max(score, 0.9)
	}
	return score
}

// SuggestProducts ranks existing products (ids and aliases) against input.
// tagProducts, when not nil, returns the products of a tag and is used for generic names such as "java".
func SuggestProducts(input string, products map[string][]string, tagNames []string, tagProducts func(tag string) []string) []Suggestion {
	in := normalizeName(input)
	if in == "" {
		return nil
	}
	best := map[string]float64{}
	for name, aliases := range products {
		s := scoreName(in, normalizeName(name))
		for _, a := range aliases {
			s = max(s, scoreName(in, normalizeName(a)))
		}
		if s >= suggestThreshold {
			best[name] = s
		}
	}
	if tagProducts != nil && len(in) >= 3 {
		sort.Strings(tagNames)
		used := 0
		for _, tag := range tagNames {
			if used >= 3 || !strings.Contains(normalizeName(tag), in) {
				continue
			}
			used++
			for _, p := range tagProducts(tag) {
				if _, ok := products[p]; ok && best[p] < tagMatchScore {
					best[p] = tagMatchScore
				}
			}
		}
	}
	res := make([]Suggestion, 0, len(best))
	for n, s := range best {
		res = append(res, Suggestion{n, s})
	}
	sort.Slice(res, func(i, j int) bool {
		if res[i].Score != res[j].Score {
			return res[i].Score > res[j].Score
		}
		return res[i].Name < res[j].Name
	})
	if len(res) > suggestMax {
		res = res[:suggestMax]
	}
	return res
}

// SuggestionNames returns the names of the suggestions.
func SuggestionNames(s []Suggestion) []string {
	names := make([]string, len(s))
	for i, x := range s {
		names[i] = x.Name
	}
	return names
}

// FormatDidYouMean renders the hint appended to a "not found" message ("" when there is nothing to suggest).
func FormatDidYouMean(s []Suggestion) string {
	switch {
	case len(s) == 0:
		return ""
	case len(s) == 1 || s[0].Score-s[1].Score >= suggestLead:
		return fmt.Sprintf("Did you mean %q?", s[0].Name)
	}
	parts := make([]string, len(s))
	for i, x := range s {
		parts[i] = fmt.Sprintf("%s (%.2f)", x.Name, x.Score)
	}
	return "Did you mean one of: " + strings.Join(parts, ", ") + "?"
}

// SuggestProductsFromCache is SuggestProducts using the cached tags and the API for tag members.
func SuggestProductsFromCache(input string, products map[string][]string) []Suggestion {
	var tagNames []string
	if path, err := GetTagsPath(); err == nil {
		if data, err := os.ReadFile(path); err == nil {
			var tags TagsFile
			if json.Unmarshal(data, &tags) == nil {
				for t := range tags {
					tagNames = append(tagNames, t)
				}
			}
		}
	}
	return SuggestProducts(input, products, tagNames, fetchTagProducts)
}

func fetchTagProducts(tag string) []string {
	resp, err := GetAPIResponse(tagBaseURL + tag)
	if err != nil {
		return nil
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil
	}
	var r struct {
		Result []struct {
			Name string `json:"name"`
		} `json:"result"`
	}
	if json.Unmarshal(body, &r) != nil {
		return nil
	}
	names := make([]string, len(r.Result))
	for i, p := range r.Result {
		names[i] = p.Name
	}
	return names
}

// ProductNotFoundMessage builds the human message for an unknown product.
func ProductNotFoundMessage(input string, s []Suggestion) string {
	msg := fmt.Sprintf("Product %q not found.", input)
	if h := FormatDidYouMean(s); h != "" {
		msg += " " + h
	}
	return msg
}

// PrintSuggestionsTable writes the suggested products as a table on stdout, like the
// results, so that a redirection captures it. Nothing is printed when there is no suggestion.
func PrintSuggestionsTable(input string, products ProductsFile, s []Suggestion) {
	if len(s) == 0 {
		return
	}
	rows := make([][]string, 0, len(s))
	for _, x := range s {
		aliases := []string{}
		if a := products.Products[x.Name]; len(a) > 1 {
			aliases = append(aliases, a[1:]...)
			sort.Strings(aliases)
		}
		rows = append(rows, []string{input, x.Name, products.ProductLabel(x.Name), strings.Join(aliases, ", "), fmt.Sprintf("%.2f", x.Score)})
	}
	PrintTitle(os.Stdout, "Not found, did you mean?")
	PrintTable(os.Stdout, []string{"Search", "Software", "Label", "Aliases", "Score"}, rows)
}

// PrintTitle prints a "## title" heading, styled like the ones of 'geol product extended'.
func PrintTitle(out *os.File, title string) {
	_, _ = lipgloss.Fprintln(out, lipgloss.NewStyle().
		Bold(true).Foreground(lipgloss.Color("#00AFF8")).
		Render("\n## "+title+"\n"))
}

// PrintTable renders rows with the shared geol table style: rounded separators on a
// terminal, markdown borders otherwise.
func PrintTable(out *os.File, headers []string, rows [][]string) {
	t := table.New().Headers(headers...)
	for _, r := range rows {
		t.Row(r...)
	}
	if term.IsTerminal(int(out.Fd())) {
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
		return lipgloss.NewStyle().Foreground(lipgloss.Color("252")).Align(lipgloss.Left).Padding(0, 1)
	})
	_, _ = lipgloss.Fprintln(out, t.Render())
}

// ReportProductNotFound logs that a product is unknown and shows the closest products as a
// table, unless the output is JSON (stdout must stay valid).
func ReportProductNotFound(input string, products ProductsFile, jsonOutput bool) {
	log.Error().Msgf("Product %q not found.", input)
	if jsonOutput {
		return
	}
	PrintSuggestionsTable(input, products, SuggestProductsFromCache(input, products.Products))
}
