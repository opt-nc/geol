package templates

import (
	_ "embed"
	"os"
	"strings"

	"github.com/phuslu/log"
)

//go:embed checkTemplate.yaml
var GeolTemplate string

func GenerateCheckTemplate(outputPath string, force bool, appName string, appID string) {
	content := GeolTemplate
	if appName != "" {
		content = strings.ReplaceAll(content, "MySuperApp", appName)
	}
	if appID != "" {
		content = strings.ReplaceAll(content, "mysuperapp", appID)
	}
	WriteCheckFile(outputPath, force, content)
}

// WriteCheckFile writes content to outputPath, refusing to overwrite unless force is set.
func WriteCheckFile(outputPath string, force bool, content string) {
	if outputPath == "" {
		outputPath = "stack.yaml"
	}

	if _, err := os.Stat(outputPath); err == nil {
		if !force {
			log.Error().Msgf("the file %s already exists", outputPath)
			os.Exit(1)
		}
		log.Warn().Msgf("Overwriting existing file %s", outputPath)
	}

	log.Info().Msgf("Generating template file at %s", outputPath)
	if err := os.WriteFile(outputPath, []byte(content), 0o644); err != nil {
		log.Error().Msgf("failed to write template file: %v", err)
		os.Exit(1)
	}
	log.Info().Msgf("Template file %s generated successfully", outputPath)
	log.Info().Msg("You can now analyze your stack by running 'geol check --file " + outputPath + "'")
}
