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

// TagsCmd represents the tags command
var TagsCmd = &cobra.Command{
	Use:     "tags",
	Aliases: []string{"t"},
	Short:   "List all cached tag names.",
	Long:    `Displays the list of all tag names currently available in the cache.`,
	Example: `geol list tags
geol list tags --json
geol l t`,
	Run: func(cmd *cobra.Command, args []string) {
		// List the cached tags
		utilities.AnalyzeCacheProductsValidity(cmd)
		tagsPath, err := utilities.GetTagsPath()
		if err != nil {
			log.Error().Err(err).Msg("Error retrieving tags path")
			os.Exit(1)
		}

		tags, err := utilities.GetTagsWithCacheRefresh(cmd, tagsPath)
		if err != nil {
			log.Error().Err(err).Msg("Error retrieving tags from cache")
			os.Exit(1)
		}

		var names []string
		for name := range tags {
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
				log.Error().Err(err).Msg("Error writing tag name to stdout")
				os.Exit(1)
			}
		}

		nbTags := strconv.Itoa(len(names))
		nbTagsStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("2"))
		if _, err := lipgloss.Printf("\n%s tags listed\n", nbTagsStyle.Render(nbTags)); err != nil {
			log.Error().Err(err).Msg("Error writing tag count to stdout")
			os.Exit(1)
		}
	},
}

func init() {
	TagsCmd.Flags().Bool("json", false, "Output the list as a JSON array")
}
