// Package jsonfile reads a JSON file into a value: one copy for the roles
// that read their run's files.
package jsonfile

import (
	"encoding/json"
	"os"
)

// Read decodes the JSON file at path into v.
func Read(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}
