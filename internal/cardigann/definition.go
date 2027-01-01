// Package cardigann runs indexer definitions: YAML files that describe how to log in to a tracker's website, how to
// search it, and how to turn the result page into releases. It is the engine behind indexers that have no Torznab API.
//
// The definition format follows the original Cardigann project (github.com/cardigann/cardigann, MIT licence): its
// top-level blocks (site, settings, caps, login, search with rows and fields) and its filter names. The parser types,
// the category matching and several filters below are ported from that project's indexer package (parser.go,
// selector.go, catmap.go, filters.go); each file says which. Everything else (the runner on net/http, JSON and XML
// responses, several search paths, cookies and the extra fields) is new. Castrarium's notice for that project is in
// THIRD_PARTY_LICENSES/cardigann/NOTICE.md.
//
// Nothing here is taken from Jackett or from Prowlarr's definitions repository.
package cardigann

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"castrarium/internal/indexers"

	"gopkg.in/yaml.v3"
)

// Definition describes one tracker.
type Definition struct {
	ID          string `yaml:"id"`
	Site        string `yaml:"site"` // the original Cardigann's name for id
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
	Language    string `yaml:"language"`
	Type        string `yaml:"type"` // public, semi-private or private
	// Unverified marks a definition that has not been checked against the live site or a saved sample (private and
	// Cloudflare-blocked sites, or ones ported without a check). The app labels it so; shipped, checked ones leave it out.
	Unverified   bool          `yaml:"unverified"`
	Encoding     string        `yaml:"encoding"`
	Links        StringOrList  `yaml:"links"`
	LegacyLinks  StringOrList  `yaml:"legacylinks"`
	RequestDelay float64       `yaml:"requestdelay"` // seconds between two requests
	Settings     []Setting     `yaml:"settings"`
	Caps         Caps          `yaml:"caps"`
	Login        Login         `yaml:"login"`
	Ratio        RatioBlock    `yaml:"ratio"`
	Search       Search        `yaml:"search"`
	Download     DownloadBlock `yaml:"download"`
}

// Setting is a value the user provides for this tracker (username, password, cookie, a choice).
type Setting struct {
	Name    string            `yaml:"name"`
	Type    string            `yaml:"type"` // text, password, checkbox, select, info
	Label   string            `yaml:"label"`
	Default yaml.Node         `yaml:"default"`
	Options map[string]string `yaml:"options"`
}

// DefaultValue returns the default as text.
func (s Setting) DefaultValue() string {
	if s.Default.Kind == 0 {
		return ""
	}
	return s.Default.Value
}

// StringOrList accepts `links: http://x` as well as a list.
type StringOrList []string

func (s *StringOrList) UnmarshalYAML(n *yaml.Node) error {
	switch n.Kind {
	case yaml.ScalarNode:
		*s = StringOrList{n.Value}
	case yaml.SequenceNode:
		var l []string
		if err := n.Decode(&l); err != nil {
			return err
		}
		*s = l
	default:
		return errors.New("expected a string or a list of strings")
	}
	return nil
}

// Caps says what the tracker offers: its own categories mapped to the standard ones, and the search modes.
type Caps struct {
	// Categories is the original format: tracker category id -> standard category name.
	Categories map[string]string `yaml:"categories"`
	// CategoryMappings is the longer form, one entry per tracker category.
	CategoryMappings []CategoryMapping   `yaml:"categorymappings"`
	Modes            map[string][]string `yaml:"modes"`
	AllowRawSearch   bool                `yaml:"allowrawsearch"`
}

// CategoryMapping maps one tracker category to a standard category.
type CategoryMapping struct {
	ID      string `yaml:"id"`
	Cat     string `yaml:"cat"`
	Desc    string `yaml:"desc"`
	Default bool   `yaml:"default"`
}

// Login is how to sign in. An empty Path and Method means no login.
type Login struct {
	Path      string            `yaml:"path"`
	Method    string            `yaml:"method"` // form (default), post, get, cookie
	Form      string            `yaml:"form"`
	Inputs    map[string]string `yaml:"inputs"`
	Selectors bool              `yaml:"selectors"`
	Cookies   []string          `yaml:"cookies"`
	Error     ErrorBlocks       `yaml:"error"`
	Test      PageTest          `yaml:"test"`
	Headers   headerMap         `yaml:"headers"`
}

// Enabled reports whether the definition has a login step.
func (l Login) Enabled() bool { return l.Path != "" || l.Method != "" }

// PageTest is how to tell that a page belongs to a signed-in user.
type PageTest struct {
	Path     string `yaml:"path"`
	Selector string `yaml:"selector"`
}

func (t PageTest) empty() bool { return t.Path == "" && t.Selector == "" }

// ErrorBlock recognises an error page and says where its message is.
type ErrorBlock struct {
	Path     string   `yaml:"path"`
	Selector string   `yaml:"selector"`
	Message  Selector `yaml:"message"`
}

// ErrorBlocks accepts one block or a list.
type ErrorBlocks []ErrorBlock

func (e *ErrorBlocks) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.SequenceNode {
		var l []ErrorBlock
		if err := n.Decode(&l); err != nil {
			return err
		}
		*e = l
		return nil
	}
	var one ErrorBlock
	if err := n.Decode(&one); err != nil {
		return err
	}
	*e = ErrorBlocks{one}
	return nil
}

// RatioBlock is where the user's upload/download ratio is shown.
type RatioBlock struct {
	Selector `yaml:",inline"`
	Path     string `yaml:"path"`
}

// Search is how to search and read the results.
type Search struct {
	Path            string            `yaml:"path"`   // the original single-path form
	Method          string            `yaml:"method"` // get (default) or post
	Inputs          map[string]string `yaml:"inputs"`
	Paths           []SearchPath      `yaml:"paths"`
	KeywordsFilters []Filter          `yaml:"keywordsfilters"`
	Headers         headerMap         `yaml:"headers"`
	Rows            Rows              `yaml:"rows"`
	Fields          FieldList         `yaml:"fields"`
	Response        ResponseBlock     `yaml:"response"`
}

// SearchPath is one address to request for a search; the results of all paths are added together.
type SearchPath struct {
	Path           string            `yaml:"path"`
	Method         string            `yaml:"method"`
	Inputs         map[string]string `yaml:"inputs"`
	InheritInputs  *bool             `yaml:"inheritinputs"`
	Categories     []string          `yaml:"categories"`
	Response       ResponseBlock     `yaml:"response"`
	FollowRedirect bool              `yaml:"followredirect"`
}

// ResponseBlock says what the server sends back: html (default), json or xml.
type ResponseBlock struct {
	Type             string `yaml:"type"`
	NoResultsMessage string `yaml:"noresultsmessage"`
}

// DownloadBlock says how to get from a detail page to the torrent or magnet link.
type DownloadBlock struct {
	Selectors []DownloadSelector `yaml:"selectors"`
	Method    string             `yaml:"method"`
}

// DownloadSelector finds a link on a page.
type DownloadSelector struct {
	Selector  string   `yaml:"selector"`
	Attribute string   `yaml:"attribute"`
	Filters   []Filter `yaml:"filters"`
}

// Rows selects the rows of the results.
type Rows struct {
	Selector    `yaml:",inline"`
	After       int      `yaml:"after"`
	DateHeaders Selector `yaml:"dateheaders"`
	Multiple    bool     `yaml:"multiple"`
	Count       Selector `yaml:"count"`
}

// Field is one named value of a result, such as title, seeders or size.
type Field struct {
	Name string
	Sel  Selector
}

// FieldList keeps the order the fields are written in: later fields may use earlier ones as .Result.<name>.
type FieldList []Field

func (f *FieldList) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.MappingNode {
		return errors.New("fields must be a mapping")
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		var sel Selector
		if err := n.Content[i+1].Decode(&sel); err != nil {
			return fmt.Errorf("field %q: %w", n.Content[i].Value, err)
		}
		*f = append(*f, Field{Name: n.Content[i].Value, Sel: sel})
	}
	return nil
}

// Selector reads one value from an HTML element or a JSON/XML node.
type Selector struct {
	Selector  string            `yaml:"selector"`
	Text      yaml.Node         `yaml:"text"`
	Attribute string            `yaml:"attribute"`
	Remove    string            `yaml:"remove"`
	Filters   []Filter          `yaml:"filters"`
	Case      map[string]string `yaml:"case"`
	Optional  bool              `yaml:"optional"`
	Default   yaml.Node         `yaml:"default"`
}

// TextValue is the fixed text of the selector, if it has one (text: may be a number in the file).
func (s Selector) TextValue() (string, bool) {
	if s.Text.Kind == 0 {
		return "", false
	}
	return s.Text.Value, true
}

// Empty reports whether the selector says nothing.
func (s Selector) Empty() bool { _, has := s.TextValue(); return s.Selector == "" && !has }

// Filter is one step that changes a value. In the file it is `- name: regexp` with `args:`.
type Filter struct {
	Name string    `yaml:"name"`
	Args yaml.Node `yaml:"args"`
}

// args returns the arguments as a list of strings: one for a scalar, several for a list.
func (f Filter) args() []string {
	switch f.Args.Kind {
	case yaml.ScalarNode:
		return []string{f.Args.Value}
	case yaml.SequenceNode:
		out := make([]string, 0, len(f.Args.Content))
		for _, c := range f.Args.Content {
			out = append(out, c.Value)
		}
		return out
	}
	return nil
}

// Parse reads a definition and checks that it is usable.
func Parse(src []byte) (*Definition, error) {
	d := Definition{Language: "en-US", Login: Login{Form: "form"}}
	if err := yaml.Unmarshal(src, &d); err != nil {
		// Some files escape a slash inside double quotes (\/), which is valid YAML 1.2 but not for this parser.
		d = Definition{Language: "en-US", Login: Login{Form: "form"}}
		if err2 := yaml.Unmarshal(bytes.ReplaceAll(src, []byte(`\/`), []byte("/")), &d); err2 != nil {
			return nil, fmt.Errorf("the definition is not valid YAML: %w", err2)
		}
	}
	if d.ID == "" {
		d.ID = d.Site
	}
	d.ID = strings.ToLower(d.ID)
	if !idPattern.MatchString(d.ID) {
		return nil, errors.New("the definition needs an id of lower-case letters, digits and dashes")
	}
	if strings.TrimSpace(d.Name) == "" {
		d.Name = d.ID
	}
	if len(d.Links) == 0 {
		return nil, errors.New("the definition has no links")
	}
	for _, l := range d.Links {
		if indexers.ValidateURL(l) != nil {
			return nil, fmt.Errorf("the link %q is not an http or https address", l)
		}
	}
	if len(d.Settings) == 0 && d.Login.Enabled() && d.Type != "public" {
		d.Settings = []Setting{{Name: "username", Type: "text", Label: "Username"}, {Name: "password", Type: "password", Label: "Password"}}
	}
	if len(d.Search.Paths) == 0 {
		if d.Search.Path == "" {
			return nil, errors.New("the definition has no search path")
		}
		d.Search.Paths = []SearchPath{{Path: d.Search.Path, Method: d.Search.Method}}
	}
	if d.Search.Rows.Empty() {
		return nil, errors.New("the definition has no rows selector")
	}
	have := map[string]bool{}
	for _, f := range d.Search.Fields {
		have[f.Name] = true
	}
	if !have["title"] {
		return nil, errors.New("the definition has no title field")
	}
	if !have["download"] && !have["magnet"] && !have["infohash"] && !have["details"] {
		return nil, errors.New("the definition has no download, magnet, infohash or details field")
	}
	if _, err := d.Categories(); err != nil {
		return nil, err
	}
	return &d, nil
}

var idPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// Category is a tracker category with the standard one it stands for.
type Category struct {
	TrackerID string
	Standard  indexers.StandardCategory
	Desc      string
	Default   bool
}

// Categories lists the mapped categories from both forms of the caps block, in a stable order.
func (d *Definition) Categories() ([]Category, error) {
	var out []Category
	for _, m := range d.Caps.CategoryMappings {
		std, ok := indexers.StandardByName(m.Cat)
		if !ok {
			return nil, fmt.Errorf("unknown category %q", m.Cat)
		}
		out = append(out, Category{TrackerID: m.ID, Standard: std, Desc: m.Desc, Default: m.Default})
	}
	ids := make([]string, 0, len(d.Caps.Categories))
	for id := range d.Caps.Categories {
		ids = append(ids, id)
	}
	sortStrings(ids)
	for _, id := range ids {
		std, ok := indexers.StandardByName(d.Caps.Categories[id])
		if !ok {
			return nil, fmt.Errorf("unknown category %q", d.Caps.Categories[id])
		}
		out = append(out, Category{TrackerID: id, Standard: std})
	}
	return out, nil
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// headerMap is a set of request headers. A value is a string or a list of strings (the list form is joined with ", "),
// because both shapes occur in definition files.
type headerMap map[string]string

func (h *headerMap) UnmarshalYAML(n *yaml.Node) error {
	raw := map[string]yaml.Node{}
	if err := n.Decode(&raw); err != nil {
		return err
	}
	out := make(headerMap, len(raw))
	for k, v := range raw {
		switch v.Kind {
		case yaml.SequenceNode:
			var parts []string
			if err := v.Decode(&parts); err != nil {
				return err
			}
			out[k] = strings.Join(parts, ", ")
		default:
			var s string
			if err := v.Decode(&s); err != nil {
				return err
			}
			out[k] = s
		}
	}
	*h = out
	return nil
}
