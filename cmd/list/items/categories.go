package items

import (
	"os"
	"sort"
	"strconv"

	"charm.land/lipgloss/v2"
	"github.com/opt-nc/geol/v2/utilities"
	"github.com/phuslu/log"
	"github.com/spf13/cobra"
)

// CategoriesCmd represents the categories command
var CategoriesCmd = &cobra.Command{
	Use:     "categories",
	Aliases: []string{"c"},
	Short:   "List all cached category names.",
	Long:    `Displays the list of all category names currently available in the cache.`,
	Example: `geol list categories
geol list categories --json
geol l c`,
	Run: func(cmd *cobra.Command, args []string) {
		// List the cached categories
		utilities.AnalyzeCacheProductsValidity(cmd)
		categoriesPath, err := utilities.GetCategoriesPath()
		if err != nil {
			log.Error().Err(err).Msg("Error retrieving categories path")
			os.Exit(1)
		}

		categories, err := utilities.GetCategoriesWithCacheRefresh(cmd, categoriesPath)
		if err != nil {
			log.Error().Err(err).Msg("Error retrieving categories from cache")
			os.Exit(1)
		}

		var names []string
		for name := range categories {
			names = append(names, name)
		}
		sort.Strings(names)

		if jsonFlag, _ := cmd.Flags().GetBool("json"); jsonFlag {
			if names == nil {
				names = []string{}
			}
			if err := utilities.PrintJSON(names); err != nil {
				log.Error().Err(err).Msg("Error encoding JSON")
				os.Exit(1)
			}
			return
		}

		plusStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("2")).Render("+")
		for _, name := range names {
			if _, err := lipgloss.Printf("%s %s\n", plusStyle, boldStyle.Render(name)); err != nil {
				log.Error().Err(err).Msg("Error writing category name to stdout")
				os.Exit(1)
			}
		}

		nbCategories := strconv.Itoa(len(names))
		nbCategoriesStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("2"))
		if _, err := lipgloss.Printf("\n%s categories listed\n", nbCategoriesStyle.Render(nbCategories)); err != nil {
			log.Error().Err(err).Msg("Error writing category count to stdout")
			os.Exit(1)
		}
	},
}

func init() {
	CategoriesCmd.Flags().Bool("json", false, "Output the list as a JSON array")
}
