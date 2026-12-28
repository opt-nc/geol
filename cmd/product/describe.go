package product

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"charm.land/glamour/v2"
	"charm.land/lipgloss/v2"
	"github.com/opt-nc/geol/v2/utilities"
	"github.com/phuslu/log"
	"github.com/spf13/cobra"
)

func init() {
	describeCmd.Flags().Bool("json", false, "Output results in JSON format")
}

// describeCmd represents the describe command
var describeCmd = &cobra.Command{
	Use:     "describe [product]",
	Aliases: []string{"d"},
	Example: `geol product describe nodejs
geol product describe nodejs --json`,
	Short: "Search a product and display its summary",
	Long:  `Search for a single product and display its description. Useful for quickly viewing product summary.`,
	Args:  cobra.MaximumNArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		if len(args) != 1 {
			log.Error().Msg("Please specify exactly one product.")
			os.Exit(1)
		}
		prodArg := args[0]

		// Check the cache
		utilities.AnalyzeCacheProductsValidity(cmd)

		productsPath, err := utilities.GetProductsPath()
		if err != nil {
			log.Error().Err(err).Msg("Error retrieving products path")
			os.Exit(1)
		}

		products, err := utilities.GetProductsWithCacheRefresh(cmd, productsPath)
		if err != nil {
			log.Error().Err(err).Msg("Error retrieving products from cache")
			os.Exit(1)
		}

		// Find the main product name (key)
		var mainName string
		found := false
		for name, aliases := range products.Products {
			if strings.EqualFold(prodArg, name) {
				mainName = name
				found = true
				break
			}
			for _, alias := range aliases {
				if strings.EqualFold(prodArg, alias) {
					mainName = name
					found = true
					break
				}
			}
			if found {
				break
			}
		}
		if !found {
			log.Error().Msg(utilities.ProductNotFoundMessage(prodArg, utilities.SuggestProductsFromCache(prodArg, products.Products)))
			os.Exit(1)
		}

		url := utilities.APIUrl + "products/" + mainName
		resp, err := http.Get(url)
		if err != nil {
			log.Error().Err(err).Msgf("Error requesting %s", mainName)
			os.Exit(1)
		}
		body, err := io.ReadAll(resp.Body)
		if cerr := resp.Body.Close(); cerr != nil {
			log.Error().Err(cerr).Msgf("Error closing HTTP body for %s", mainName)
			os.Exit(1)
		}
		if err != nil {
			log.Error().Err(err).Msgf("Error reading response for %s", mainName)
			os.Exit(1)
		}
		if resp.StatusCode != 200 {
			log.Error().Msgf("Product %s not found on the API.", mainName)
			os.Exit(1)
		}

		var apiResp ApiRestDescribe
		if err := json.Unmarshal(body, &apiResp); err != nil {
			log.Error().Err(err).Msgf("Error decoding JSON for %s", mainName)
			os.Exit(1)
		}

		desc, err := BuildDescriptionMarkdown(mainName, apiResp.Result.Aliases, apiResp.Result.VersionCommand, apiResp.Result.Identifiers)
		if err != nil {
			log.Error().Err(err).Msg("Error building product description")
			os.Exit(1)
		}

		if jsonFlag, _ := cmd.Flags().GetBool("json"); jsonFlag {
			aliases := apiResp.Result.Aliases
			if aliases == nil {
				aliases = []string{}
			}
			identifiers := apiResp.Result.Identifiers
			if identifiers == nil {
				identifiers = []DescribeIdentifier{}
			}
			if err := utilities.PrintJSON(struct {
				Name           string               `json:"name"`
				Aliases        []string             `json:"aliases"`
				VersionCommand string               `json:"versionCommand"`
				Identifiers    []DescribeIdentifier `json:"identifiers"`
				Description    string               `json:"description"`
			}{mainName, aliases, apiResp.Result.VersionCommand, identifiers, desc}); err != nil {
				log.Error().Err(err).Msg("Error encoding JSON")
				os.Exit(1)
			}
			return
		}

		// Print a product title as in extended: # ProductName, with color and background
		styledTitle := lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#FFFF88")).
			Background(lipgloss.Color("#5F5FFF")).
			Render("# " + mainName)
		if _, err := lipgloss.Print(styledTitle); err != nil {
			log.Error().Err(err).Msg("Error writing styled title")
			os.Exit(1)
		}

		// Glamour rendering only on the description
		out, err := glamour.RenderWithEnvironmentConfig(desc)
		if err != nil {
			log.Error().Err(err).Msg("Error rendering markdown")
			os.Exit(1)
		}
		if _, err := lipgloss.Print(out); err != nil {
			log.Error().Err(err).Msg("Error writing rendered markdown")
			os.Exit(1)
		}
	},
}

// fetchProductMarkdown downloads the product source file. The file is named after the
// product name or, when the product was renamed, after one of its aliases (e.g. the
// product "claude" lives in anthropic-claude.md), so aliases are tried on 404.
func fetchProductMarkdown(mainName string, aliases []string) ([]byte, error) {
	const baseURL = "https://raw.githubusercontent.com/endoflife-date/endoflife.date/refs/heads/master/products/"
	var lastErr error
	for _, name := range append([]string{mainName}, aliases...) {
		resp, err := http.Get(baseURL + name + ".md")
		if err != nil {
			return nil, fmt.Errorf("error fetching markdown of the product %s: %w", mainName, err)
		}
		body, readErr := io.ReadAll(resp.Body)
		if cerr := resp.Body.Close(); cerr != nil {
			log.Error().Err(cerr).Msg("Error closing response body")
		}
		switch {
		case resp.StatusCode == http.StatusNotFound:
			lastErr = fmt.Errorf("failed to fetch markdown of %s (tried %s.md), status: %s", mainName, name, resp.Status)
		case resp.StatusCode != http.StatusOK:
			return nil, fmt.Errorf("failed to fetch markdown of %s, status: %s", mainName, resp.Status)
		case readErr != nil:
			return nil, fmt.Errorf("error reading markdown of %s: %w", mainName, readErr)
		default:
			return body, nil
		}
	}
	return nil, lastErr
}

// BuildDescriptionMarkdown returns the markdown description of a product, as displayed
// by 'geol product describe', enriched with version command, identifiers and links.
func BuildDescriptionMarkdown(mainName string, aliases []string, versionCommand string, identifiers []DescribeIdentifier) (string, error) {
	mdBytes, err := fetchProductMarkdown(mainName, aliases)
	if err != nil {
		return "", err
	}

	// Extract the description between the second '---' and the first empty line after
	mdLines := strings.Split(string(mdBytes), "\n")
	sepCount := 0
	descLines := []string{}
	collecting := false
	for _, line := range mdLines {
		if strings.TrimSpace(line) == "---" {
			sepCount++
			if sepCount == 2 {
				collecting = true
				continue
			}
		}
		if collecting {
			// Stop if a new markdown section (title) is encountered
			if strings.HasPrefix(strings.TrimSpace(line), "#") && len(descLines) > 0 {
				break
			}
			descLines = append(descLines, line)
		}
	}
	desc := strings.TrimRight(strings.Join(descLines, "\n"), "\n")
	if desc == "" {
		return "", fmt.Errorf("no description found in markdown of %s", mainName)
	}

	// Get version
	desc += "\n\n### Version command\n\nYou can get the version information by running the following command:\n\n```bash\n" + versionCommand + "\n```"

	if len(identifiers) > 0 {
		desc += "\n\n### Identifiers\n\nThe identifiers are used to uniquely identify the product in various systems. They include:"
		for _, id := range identifiers {
			if id.Type == "repology" {
				desc += "\n- repology: `https://repology.org/project/" + id.Id + "`"
			} else {
				desc += "\n- " + id.Type + ": `" + id.Id + "`"
			}
		}
	} else {
		desc += "\n\n**Identifiers:** None"
	}

	// Add iCalendar feed information
	desc += "\n\n### iCalendar Feed\n\nThe iCalendar feed allows you to stay updated with the latest end-of-life dates for this product."
	desc += "\n\nYou can subscribe to the iCalendar feed at `webcal://endoflife.date/calendar/" + mainName + ".ics`"

	// Add A JSON version of this page is available at /api/v1/products/neo4j/
	desc += "\n\n### JSON Version\n\nA JSON version of this page is available at `https://endoflife.date/api/v1/products/" + mainName + "`"
	return desc, nil
}
