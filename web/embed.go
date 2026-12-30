// Package web embeds the static UI into the binary.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:static
var content embed.FS

// Static returns the UI files rooted at the static directory.
func Static() fs.FS {
	sub, err := fs.Sub(content, "static")
	if err != nil {
		panic(err)
	}
	return sub
}
