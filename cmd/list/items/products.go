package items

import (
	"fmt"
	"os"
	"sort"
	"strconv"

	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/tree"
	"github.com/opt-nc/geol/v2/utilities"
	"github.com/phuslu/log"
	"github.com/spf13/cobra"
)

var boldStyle = lipgloss.NewStyle().Bold(true)

func init() {
	ProductsCmd.Flags().Bool("json", false, "Output products and their aliases as JSON")
	ProductsCmd.Flags().BoolP("tree", "t", false, "List all products including aliases in a tree structure.")
}

// ProductsCmd represents the products command
var ProductsCmd = &cobra.Command{
	Use:     "products",
	Aliases: []string{"p"},
	Short:   "List the names of all known products.",
	Long:    `Show every product name available on https://endoflife.date, handy to find the exact name to search for.`,
	Example: `geol list products
geol list products --json
geol list products --tree
geol l p -t`,
	Run: func(cmd *cobra.Command, args []string) {
		// List the cached products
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

		treeFlag, _ := cmd.Flags().GetBool("tree")

		var names []string
		for name := range products.Products {
			names = append(names, name)
		}
		sort.Strings(names)

		if jsonFlag, _ := cmd.Flags().GetBool("json"); jsonFlag {
			type productEntry struct {
				Name    string   `json:"name"`
				Label   string   `json:"label"`
				Aliases []string `json:"aliases"`
			}
			entries := make([]productEntry, 0, len(names))
			for _, name := range names {
				aliases := []string{}
				if a := products.Products[name]; len(a) > 1 {
					aliases = append(aliases, a[1:]...) // same alias selection as --tree
					sort.Strings(aliases)
				}
				entries = append(entries, productEntry{name, products.ProductLabel(name), aliases})
			}
			if err := utilities.PrintJSON(entries); err != nil {
				log.Error().Err(err).Msg("Error encoding JSON")
				os.Exit(1)
			}
			return
		}

		if treeFlag {
			// Print the list of products with aliases in a tree structure using lipgloss
			productTree := tree.Root(".")

			for _, name := range names {
				aliases := products.Products[name]
				if len(aliases) > 0 {
					aliases = aliases[1:]
				}
				sort.Strings(aliases)
				t := tree.New().Root(boldStyle.Render(name))
				for _, item := range aliases {
					t.Child(item)
				}
				productTree.Child(t)
			}
			if _, err := fmt.Fprintln(os.Stdout, productTree.String()); err != nil {
				log.Error().Err(err).Msg("Error writing product tree to stdout")
				os.Exit(1)
			}
		} else {
			// Print the list of products with a green '+ product' prefix using lipgloss
			plusStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("2")).Render("+")
			for _, name := range names {
				if _, err := lipgloss.Printf("%s %s\n", plusStyle, boldStyle.Render(name)); err != nil {
					log.Error().Err(err).Msg("Error writing product name to stdout")
					os.Exit(1)
				}
			}
		}

		nbProducts := strconv.Itoa(len(names))
		nbProductsStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("2"))
		if _, err := lipgloss.Printf("\n%s products listed\n", nbProductsStyle.Render(nbProducts)); err != nil {
			log.Error().Err(err).Msg("Error writing product count to stdout")
			os.Exit(1)
		}
	},
}
