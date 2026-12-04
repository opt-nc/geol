/*
Copyright © 2025 NAME HERE <EMAIL ADDRESS>
*/
package check

import (
	"github.com/opt-nc/geol/v2/cmd/templates"
	"github.com/phuslu/log"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

var output string
var force bool
var appName string
var appID string

// InitCmd represents the init command
var InitCmd = &cobra.Command{
	Use:     "init",
	Aliases: []string{"i"},
	Short:   "Generate a valid template configuration file for check command",
	Long: `The init command generates a default configuration file for the check command.
Use this command to create a starter YAML file that you can customize for your environment.
You can specify the output path with the --output flag.
Use --force to overwrite an existing file.
Pass <id_eol>@<version> arguments to generate the equivalent YAML for those components instead of the sample template.`,
	Example: `geol check init
geol check init postgresql@14 nodejs@22
geol check init --output stack.yaml
geol check init --output stack.yaml --force`,
	Run: func(cmd *cobra.Command, args []string) {
		if len(args) > 0 {
			items, err := parseStackArgs(args)
			if err != nil {
				log.Fatal().Msg(err.Error())
			}
			cfg := geolConfig{AppName: appName, Stack: items}
			if cfg.AppName == "" {
				cfg.AppName = defaultAppName
			}
			data, err := yaml.Marshal(cfg)
			if err != nil {
				log.Fatal().Msg("Error generating YAML: " + err.Error())
			}
			templates.WriteCheckFile(output, force, "geolVersion: \"2\"\n"+string(data))
			return
		}
		templates.GenerateCheckTemplate(output, force, appName, appID)
	},
}

func init() {
	InitCmd.Flags().StringVarP(&output, "output", "o", ".geol.yaml", "Path to the output file")
	InitCmd.Flags().BoolVarP(&force, "force", "f", false, "Overwrite the file if it already exists")
	InitCmd.Flags().StringVarP(&appName, "app-name", "a", "", "Application name to use in the generated template")
	InitCmd.Flags().StringVar(&appID, "app-id", "", "Application ID to use in the generated template")
}
