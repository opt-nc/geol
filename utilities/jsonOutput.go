package utilities

import (
	"encoding/json"
	"fmt"
)

// PrintJSON writes v as indented JSON on stdout.
func PrintJSON(v any) error {
	out, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Println(string(out))
	return err
}
