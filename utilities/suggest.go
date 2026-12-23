package utilities

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"github.com/xrash/smetrics"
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

// SearchResult is a product found for a search term.
type SearchResult struct {
	Name  string
	Term  string
	Score float64
}

// SearchProducts ranks products (ids, aliases and labels) against each term and
// returns, per product, its best score and the term that gave it, highest first.
// It only lists candidates.
func SearchProducts(terms []string, products ProductsFile) []SearchResult {
	best := map[string]SearchResult{}
	for _, term := range terms {
		in := normalizeName(term)
		if in == "" {
			continue
		}
		raw := strings.ToLower(strings.TrimSpace(term))
		for name, names := range products.Products {
			label := products.ProductLabel(name)
			s := max(searchScore(raw, in, name), searchScore(raw, in, label))
			for _, a := range names {
				s = max(s, searchScore(raw, in, a))
			}
			if s >= suggestThreshold && s > best[name].Score {
				best[name] = SearchResult{name, term, s}
			}
		}
	}
	res := make([]SearchResult, 0, len(best))
	for _, r := range best {
		res = append(res, r)
	}
	sort.Slice(res, func(i, j int) bool {
		if res[i].Score != res[j].Score {
			return res[i].Score > res[j].Score
		}
		return res[i].Name < res[j].Name
	})
	return res
}

// searchScore scores a term against a candidate. A term equal to one word of the
// candidate, ignoring punctuation ("net" or ".net" in "Microsoft .NET"), is an exact
// match; other terms are fuzzy-matched, except terms under 3 characters which only match exactly.
func searchScore(raw, in, candidate string) float64 {
	for _, w := range strings.Fields(strings.ToLower(candidate)) {
		if w == raw || normalizeName(w) == in {
			return 1
		}
	}
	c := normalizeName(candidate)
	if len(in) < 3 {
		if in == c {
			return 1
		}
		return 0
	}
	return scoreName(in, c)
}
