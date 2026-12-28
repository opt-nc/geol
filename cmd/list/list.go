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
	Short:   "List products, tags, and categories.",
	Long:    `Displays the list of items such as products, tags, and categories.`,
	Example: `geol list products`,
	Run: func(cmd *cobra.Command, args []string) {
		if err := cmd.Help(); err != nil {
			log.Error().Err(err).Msg("Error displaying help")
		}
	},
}
