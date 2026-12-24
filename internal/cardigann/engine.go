package cardigann

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// Load reads and parses one Cardigann definition file.
func Load(path string) (*Definition, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cardigann: read %s: %w", path, err)
	}
	var def Definition
	if err := yaml.Unmarshal(data, &def); err != nil {
		return nil, fmt.Errorf("cardigann: parse %s: %w", path, err)
	}
	if len(def.Links) == 0 {
		return nil, fmt.Errorf("cardigann: %s has no links", path)
	}
	if def.Search.Rows.Selector == "" || len(def.Search.Paths) == 0 {
		return nil, fmt.Errorf("cardigann: %s has no usable search block", path)
	}
	return &def, nil
}
