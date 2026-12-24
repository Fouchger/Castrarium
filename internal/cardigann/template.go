package cardigann

import (
	"bytes"
	"fmt"
	"text/template"
)

// templateContext is what a Cardigann template string (a search path, or a
// field's `text`) is rendered against. Only the subset Cardigann authors
// actually use for public-tracker, non-login definitions is supported:
// .Keywords for the search term, and .Result.<field> for composing one
// field out of others already extracted from the same row.
//
// Real Cardigann definitions also reference .Config.<setting> and
// .Query.<torznab param> (season, ep, imdbid, ...) and call a handful of
// custom template funcs (re, join, ...) that Jackett/Prowlarr provide --
// none of that is implemented yet, so a definition that depends on it
// will fail to render and should be left out of the catalog for now
// rather than silently producing wrong results.
type templateContext struct {
	Keywords string
	Result   map[string]string
}

func renderTemplate(tmplStr string, ctx templateContext) (string, error) {
	tmpl, err := template.New("cardigann").Parse(tmplStr)
	if err != nil {
		return "", fmt.Errorf("parse template %q: %w", tmplStr, err)
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, ctx); err != nil {
		return "", fmt.Errorf("render template %q: %w", tmplStr, err)
	}
	return buf.String(), nil
}
