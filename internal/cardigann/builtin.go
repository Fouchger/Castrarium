package cardigann

import (
	"embed"
	"log/slog"
)

//go:embed definitions/*.yml
var builtinFS embed.FS

// Builtin returns a catalog holding the definitions that ship with Castrarium. Each was written for Castrarium from the
// tracker's own pages and checked against the live site; the header of each file says when.
func Builtin() *Catalog {
	c := NewCatalog()
	files, _ := builtinFS.ReadDir("definitions")
	for _, f := range files {
		b, err := builtinFS.ReadFile("definitions/" + f.Name())
		if err == nil {
			err = c.Add(f.Name(), b)
		}
		if err != nil {
			slog.Error("a built-in definition is not valid", "file", f.Name(), "err", err)
		}
	}
	return c
}
