package cardigann

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Catalog is the set of definitions Castrarium knows. It holds the definitions that ship with the app and the ones the user
// added to the definitions folder; a file in the folder replaces a shipped definition with the same id.
type Catalog struct {
	defs map[string]*Definition
	// Problems lists the files that could not be read, so the page can say why a definition is missing.
	Problems []string
}

// NewCatalog makes an empty catalog.
func NewCatalog() *Catalog { return &Catalog{defs: map[string]*Definition{}} }

// Add parses one definition and adds it. The name is used in the error only.
func (c *Catalog) Add(name string, src []byte) error {
	d, err := Parse(src)
	if err != nil {
		c.Problems = append(c.Problems, name+": "+err.Error())
		return fmt.Errorf("%s: %w", name, err)
	}
	c.defs[d.ID] = d
	return nil
}

// LoadDir adds every .yml and .yaml file of a folder. A missing folder is not an error.
func (c *Catalog) LoadDir(dir string) {
	if dir == "" {
		return
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, f := range files {
		ext := strings.ToLower(filepath.Ext(f.Name()))
		if f.IsDir() || (ext != ".yml" && ext != ".yaml") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, f.Name()))
		if err != nil {
			c.Problems = append(c.Problems, f.Name()+": "+err.Error())
			continue
		}
		_ = c.Add(f.Name(), b)
	}
}

// Get returns a definition by id.
func (c *Catalog) Get(id string) (*Definition, bool) {
	if c == nil {
		return nil, false
	}
	d, ok := c.defs[id]
	return d, ok
}

// List returns the definitions ordered by name.
func (c *Catalog) List() []*Definition {
	if c == nil {
		return nil
	}
	out := make([]*Definition, 0, len(c.defs))
	for _, d := range c.defs {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

// Caps describes what a definition offers in the same shape a Torznab indexer reports.
func (d *Definition) TorznabCaps() (title string, cats []Category, hasTV, hasMovie, hasMusic, hasBook bool) {
	cats, _ = d.Categories()
	for _, c := range cats {
		top := c.Standard.Parent
		if top == 0 {
			top = c.Standard.ID
		}
		switch top {
		case 5000:
			hasTV = true
		case 2000:
			hasMovie = true
		case 3000:
			hasMusic = true
		case 7000:
			hasBook = true
		}
	}
	return d.Name, cats, hasTV, hasMovie, hasMusic, hasBook
}
