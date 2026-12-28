package list

import (
	"github.com/spf13/cobra"

	"github.com/phuslu/log"

	"github.com/opt-nc/geol/v2/cmd/list/items"
)

func init() {
	ListCmd.AddCommand(items.ProductsCmd)
	ListCmd.AddCommand(items.CategoriesCmd)
	ListCmd.AddCommand(items.TagsCmd)
}

// ListCmd represents the list command
var ListCmd = &cobra.Command{
	Use:     "list",
	Aliases: []string{"l"},
	Short:   "Browse available products, tags, and categories.",
	Long:    `Browse the names of the products, tags, and categories you can search for.`,
	Example: `geol list products`,
	Run: func(cmd *cobra.Command, args []string) {
		if err := cmd.Help(); err != nil {
			log.Error().Err(err).Msg("Error displaying help")
		}
	},
}
