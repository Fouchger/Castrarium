package cardigann

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// Load reads and parses one Cardigann definition file from disk. The
// bundled catalog (internal/cardigann/catalog/*.yml) is loaded via
// ListCatalog/LoadByID instead, from the binary's embedded copy rather
// than a filesystem path — see catalog.go.
func Load(path string) (*Definition, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cardigann: read %s: %w", path, err)
	}
	return parseDefinition(data, path)
}

// parseDefinition unmarshals and sanity-checks one definition file's raw
// bytes, shared by Load (disk) and loadEmbedded (catalog.go's embed.FS).
func parseDefinition(data []byte, source string) (*Definition, error) {
	var def Definition
	if err := yaml.Unmarshal(data, &def); err != nil {
		return nil, fmt.Errorf("cardigann: parse %s: %w", source, err)
	}
	if len(def.Links) == 0 {
		return nil, fmt.Errorf("cardigann: %s has no links", source)
	}
	if def.Search.Rows.Selector == "" || len(def.Search.Paths) == 0 {
		return nil, fmt.Errorf("cardigann: %s has no usable search block", source)
	}
	return &def, nil
}
