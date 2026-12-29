package product

import (
	"math"

	"github.com/opt-nc/geol/v2/utilities"
)

type ReleaseInfo struct {
	Name        string `json:"cycle"`
	ReleaseDate string `json:"releaseDate"`
	LatestName  string `json:"latest"`
	LatestDate  string `json:"latestReleaseDate"`
	EoasFrom    string `json:"-"`
	EolFrom     string `json:"eolFrom"`
	LTS         bool   `json:"isLts"`
}

type ProductReleases struct {
	Name     string        `json:"name"`
	Shown    int           `json:"shown"`
	Total    int           `json:"total"`
	Releases []ReleaseInfo `json:"releases"`
}

// productsOutput is the JSON output of 'geol product': products found and products in error.
type productsOutput struct {
	Found []ProductReleases `json:"found"`
	Error []productError    `json:"error"`
}

type productSuggestion struct {
	Name  string  `json:"name"`
	Score float64 `json:"score"`
}

// productError describes a searched product that was not found, with the closest products.
type productError struct {
	Search     string              `json:"search"`
	Error      string              `json:"error"`
	DidYouMean []productSuggestion `json:"did_you_mean"`
}

func newProductError(search string, suggestions []utilities.Suggestion) productError {
	e := productError{Search: search, Error: "product_not_found", DidYouMean: []productSuggestion{}}
	for _, s := range suggestions {
		e.DidYouMean = append(e.DidYouMean, productSuggestion{s.Name, math.Round(s.Score*100) / 100})
	}
	return e
}

type productResult struct {
	Name        string
	EolLabel    string
	ReleaseName string
	ReleaseDate string
	EolFrom     string
}

type ApiRespExtended struct {
	Result struct {
		Name     string `json:"name"`
		Releases []struct {
			Name        string `json:"name"`
			ReleaseDate string `json:"releaseDate"`
			Latest      struct {
				Name string `json:"name"`
				Date string `json:"date"`
			} `json:"latest"`
			EoasFrom string `json:"eoasFrom"`
			EolFrom  string `json:"eolFrom"`
			IsLTS    bool   `json:"isLTS"`
		} `json:"releases"`
	}
}

type ApiRestDescribe struct {
	Result struct {
		Name           string               `json:"name"`
		Aliases        []string             `json:"aliases"`
		VersionCommand string               `json:"versionCommand"`
		Identifiers    []DescribeIdentifier `json:"identifiers"`
	}
}

// DescribeIdentifier is a product identifier as returned by the API
type DescribeIdentifier struct {
	Type string `json:"type"`
	Id   string `json:"id"`
}
