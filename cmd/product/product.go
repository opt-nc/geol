package product

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/opt-nc/geol/v2/utilities"
	"github.com/phuslu/log"
	"github.com/spf13/cobra"
)

func init() {
	ProductCmd.AddCommand(extendedCmd)
	ProductCmd.AddCommand(describeCmd)
	ProductCmd.Flags().Bool("json", false, "Output results in JSON format")
}

// ProductCmd represents the product command
var ProductCmd = &cobra.Command{
	Use:     "product",
	Aliases: []string{"p"},
	Short:   "Search a product and display its latest version and end of life date.",
	Long:    "Search for one or more products and show their latest version, release date, and end-of-life information. Use the `extended` subcommand for more detailed output.",
	Example: `geol product linux ubuntu
geol product extended golang k8s
geol product describe nodejs
geol product mysql --json
geol product java # Not found? Suggests "oracle-jdk"`,
	Run: func(cmd *cobra.Command, args []string) {
		if len(args) == 0 {
			log.Fatal().Msg("Please specify at least one product")
		}

		utilities.AnalyzeCacheProductsValidity(cmd)

		productsPath, err := utilities.GetProductsPath()
		if err != nil {
			log.Fatal().Err(err).Msg("Error retrieving products path")
		}

		products, err := utilities.GetProductsWithCacheRefresh(cmd, productsPath)
		if err != nil {
			log.Fatal().Err(err).Msg("Error retrieving products from cache")
		}

		jsonFlag, _ := cmd.Flags().GetBool("json")
		var results []productResult
		jsonResults := []ProductReleases{}
		jsonErrors := []productError{}

		for _, prod := range args {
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
				utilities.ReportProductNotFound(prod, products, jsonFlag)
				if jsonFlag {
					jsonErrors = append(jsonErrors, newProductError(prod, utilities.SuggestProductsFromCache(prod, products.Products)))
				}
				continue // product not found in cache
			}

			if jsonFlag {
				prodData, err := FetchProductData(prod)
				if err != nil {
					log.Fatal().Err(err).Msg("Error fetching product data")
				}
				if len(prodData.Releases) > 1 {
					prodData.Releases = prodData.Releases[:1] // latest cycle only, as in the table
					prodData.Shown = 1
				}
				jsonResults = append(jsonResults, prodData)
				continue
			}

			// API request for this product
			url := utilities.APIUrl + "products/" + prod
			resp, err := http.Get(url)
			if err != nil {
				log.Fatal().Err(err).Msgf("Error requesting %s", prod)
			}
			body, err := io.ReadAll(resp.Body)
			if cerr := resp.Body.Close(); cerr != nil {
				log.Fatal().Err(cerr).Msgf("Error closing HTTP body for %s", prod)
			}
			if err != nil {
				log.Fatal().Err(err).Msgf("Error reading response for %s", prod)
			}
			if resp.StatusCode != 200 {
				log.Fatal().Msgf("Product %s not found on the API", prod)
			}

			// JSON decoding
			var apiResp struct {
				Result struct {
					Name   string `json:"name"`
					Labels struct {
						Eol string `json:"eol"`
					} `json:"labels"`
					Releases []struct {
						Name        string `json:"name"`
						ReleaseDate string `json:"releaseDate"`
						EolFrom     string `json:"eolFrom"`
					} `json:"releases"`
				} `json:"result"`
			}
			if err := json.Unmarshal(body, &apiResp); err != nil {
				log.Fatal().Err(err).Msgf("Error decoding JSON for %s", prod)
			}
			var relName, relDate, relEol string
			if len(apiResp.Result.Releases) > 0 {
				relName = apiResp.Result.Releases[0].Name
				relDate = apiResp.Result.Releases[0].ReleaseDate
				relEol = apiResp.Result.Releases[0].EolFrom
			}
			results = append(results, productResult{
				Name: apiResp.Result.Name,
				// EolLabel:    apiResp.Result.Labels.Eol,
				ReleaseName: relName,
				ReleaseDate: relDate,
				EolFrom:     relEol,
			})
		}

		if jsonFlag {
			if err := utilities.PrintJSON(productsOutput{Found: jsonResults, Error: jsonErrors}); err != nil {
				log.Fatal().Err(err).Msg("Error encoding JSON")
			}
			if len(jsonResults) == 0 {
				log.Fatal().Msg("None of the products were found in the API")
			}
			return
		}

		if len(results) == 0 {
			log.Fatal().Msg("None of the products were found in the API")
		}
		rows := make([][]string, 0, len(results))
		for _, r := range results {
			rows = append(rows, []string{r.Name, r.ReleaseName, r.ReleaseDate, r.EolFrom})
		}
		utilities.PrintTitle(os.Stdout, "Found")
		utilities.PrintTable(os.Stdout, []string{"Name", "Latest Cycle", "Release Date", "EOL From"}, rows)
	},
}
