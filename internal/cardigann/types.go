// Package cardigann interprets the Cardigann indexer definition format --
// the same per-site YAML schema Jackett and Prowlarr use -- so Castrarium
// can search a real torrent/usenet indexer by loading a definition file
// instead of hand-writing a scraper for each site.
//
// v1 scope is deliberately narrow: public trackers only (no login/session
// flow), HTML responses only (no JSON/XML), and a subset of Jackett's
// filter pipeline. See issue #193 for the phased plan.
package cardigann

import "fmt"

// Definition is one site's Cardigann definition.
type Definition struct {
	ID          string      `yaml:"id"`
	Name        string      `yaml:"name"`
	Description string      `yaml:"description"`
	Language    string      `yaml:"language"`
	Type        string      `yaml:"type"`
	Links       []string    `yaml:"links"`
	Caps        Caps        `yaml:"caps"`
	Search      SearchBlock `yaml:"search"`
}

// Caps describes what the indexer supports: its category mappings and
// which torznab-style search modes it offers.
type Caps struct {
	CategoryMappings []CategoryMapping   `yaml:"categorymappings"`
	Modes            map[string][]string `yaml:"modes"`
}

// CategoryMapping maps one of the site's own category ids to a standard
// Newznab/Torznab category name.
type CategoryMapping struct {
	ID      string `yaml:"id"`
	Cat     string `yaml:"cat"`
	Desc    string `yaml:"desc"`
	Default bool   `yaml:"default"`
}

// SearchBlock describes how to build a search request and parse its
// response into results.
type SearchBlock struct {
	Paths  []SearchPath     `yaml:"paths"`
	Rows   RowsBlock        `yaml:"rows"`
	Fields map[string]Field `yaml:"fields"`
}

// SearchPath is one candidate request path, as a Go template rendered
// against the search query (see templateContext). v1 always uses the
// first path; Cardigann's own per-path `categories` selection (choosing
// a path by requested category) is a later phase.
type SearchPath struct {
	Path       string   `yaml:"path"`
	Categories []string `yaml:"categories,omitempty"`
}

// RowsBlock selects the repeated element each result comes from (e.g. one
// <tr> per torrent row).
type RowsBlock struct {
	Selector string `yaml:"selector"`
}

// Field extracts one named value from a result row: either a CSS selector
// (optionally reading an attribute instead of text content) or a Go
// template (text) built from other already-extracted fields via
// .Result.<name> -- Cardigann's own two-pass pattern for composing one
// field out of others.
type Field struct {
	Selector  string   `yaml:"selector,omitempty"`
	Attribute string   `yaml:"attribute,omitempty"`
	Text      string   `yaml:"text,omitempty"`
	Optional  bool     `yaml:"optional,omitempty"`
	Filters   []Filter `yaml:"filters,omitempty"`
}

// Filter is one step in a field's post-processing pipeline, e.g.
// `{name: replace, args: [",", ""]}`. args may be a bare scalar or a list
// in the source YAML; UnmarshalYAML normalizes both to a string slice.
type Filter struct {
	Name string
	Args []string
}

func (f *Filter) UnmarshalYAML(unmarshal func(interface{}) error) error {
	var raw struct {
		Name string `yaml:"name"`
		Args any    `yaml:"args"`
	}
	if err := unmarshal(&raw); err != nil {
		return err
	}
	f.Name = raw.Name
	switch v := raw.Args.(type) {
	case nil:
		f.Args = nil
	case []any:
		f.Args = make([]string, 0, len(v))
		for _, item := range v {
			f.Args = append(f.Args, toString(item))
		}
	default:
		f.Args = []string{toString(v)}
	}
	return nil
}

func toString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}
