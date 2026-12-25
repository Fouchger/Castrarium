package cardigann

import (
	"embed"
	"fmt"
	"sort"
	"strings"
)

// catalogFS embeds the bundled definitions directly into the binary, so
// LoadByID works from a compiled server with no source tree on disk — the
// package's own tests instead use Load against a real filesystem path,
// since `go test`'s working directory is this package's own source dir.
//
//go:embed catalog/*.yml
var catalogFS embed.FS

// CatalogEntry is a lightweight summary of one bundled definition, for
// populating a "choose a site" picker without needing each definition's
// full search/field rules.
type CatalogEntry struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// ListCatalog returns every bundled definition's summary, sorted by name.
func ListCatalog() ([]CatalogEntry, error) {
	defs, err := loadAllEmbedded()
	if err != nil {
		return nil, err
	}
	out := make([]CatalogEntry, 0, len(defs))
	for _, def := range defs {
		out = append(out, CatalogEntry{ID: def.ID, Name: def.Name, Description: def.Description})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// LoadByID returns the bundled definition whose own `id:` field matches id
// (not necessarily its filename).
func LoadByID(id string) (*Definition, error) {
	defs, err := loadAllEmbedded()
	if err != nil {
		return nil, err
	}
	for _, def := range defs {
		if def.ID == id {
			return def, nil
		}
	}
	return nil, fmt.Errorf("cardigann: unknown catalog id %q", id)
}

func loadAllEmbedded() ([]*Definition, error) {
	files, err := catalogFS.ReadDir("catalog")
	if err != nil {
		return nil, fmt.Errorf("cardigann: read catalog: %w", err)
	}
	out := make([]*Definition, 0, len(files))
	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".yml") {
			continue
		}
		data, err := catalogFS.ReadFile("catalog/" + f.Name())
		if err != nil {
			return nil, fmt.Errorf("cardigann: read %s: %w", f.Name(), err)
		}
		def, err := parseDefinition(data, f.Name())
		if err != nil {
			return nil, err
		}
		out = append(out, def)
	}
	return out, nil
}
