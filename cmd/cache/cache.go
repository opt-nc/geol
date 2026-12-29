package cache

import (
	"github.com/opt-nc/geol/v2/cmd/cache/local"
	"github.com/phuslu/log"
	"github.com/spf13/cobra"
)

// CacheCmd represents the cache command
var CacheCmd = &cobra.Command{
	Use:     "cache",
	Aliases: []string{"c"},
	Short:   "Manage the local products cache",
	Long:    `Manage the local products cache stored in the user's config directory ('geol/products.json'), which powers product search and suggestions. Subcommands let you refresh, clear, and check the status of the cache.`,
	Run: func(cmd *cobra.Command, args []string) {
		if err := cmd.Help(); err != nil {
			log.Error().Err(err).Msg("Error displaying help")
		}
	},
}

func init() {
	CacheCmd.AddCommand(local.StatusCmd)
	CacheCmd.AddCommand(local.RefreshCmd)
	CacheCmd.AddCommand(local.ClearCmd)
}
