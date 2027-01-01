package cardigann

import (
	"bytes"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"text/template"
	"time"
)

// Templates: values in a definition may contain Go template actions, such as {{ .Config.username }}, {{ .Keywords }} or
// {{ if .Query.Season }}S{{ .Query.Season }}{{ end }}. The same template language the original Cardigann used.

var templateFuncs = template.FuncMap{
	"replace":    func(s, old, new string) string { return strings.ReplaceAll(s, old, new) },
	"re_replace": func(s, pattern, repl string) string { return reReplace(s, pattern, repl) },
	"join":       joinItems,
	"lower":      strings.ToLower,
	"upper":      strings.ToUpper,
	"urlencode":  url.QueryEscape,
	"trim":       strings.TrimSpace,
	"contains":   strings.Contains,
}

func reReplace(s, pattern, repl string) string {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return s
	}
	return re.ReplaceAllString(s, repl)
}

// apply fills in a template. Unknown variables become empty text, as definitions expect.
func apply(tpl string, vars map[string]any) (string, error) {
	if !strings.Contains(tpl, "{{") {
		return tpl, nil
	}
	tpl2 := hyphenConfig.ReplaceAllString(tpl, `(index .Config "$1")`)
	t, err := template.New("").Funcs(templateFuncs).Option("missingkey=zero").Parse(tpl2)
	if err != nil {
		return "", fmt.Errorf("template %q: %w", tpl, err)
	}
	var b bytes.Buffer
	if err := t.Execute(&b, vars); err != nil {
		return "", fmt.Errorf("template %q: %w", tpl, err)
	}
	// a map's missing key is printed as "<no value>" by text/template
	return strings.ReplaceAll(b.String(), "<no value>", ""), nil
}

// baseVars are the variables every template can use.
func baseVars(config map[string]string, now time.Time) map[string]any {
	cfg := make(map[string]any, len(config))
	for k, v := range config {
		cfg[k] = v
	}
	return map[string]any{
		"Config": cfg,
		"Today":  map[string]any{"Year": now.Year()},
		"True":   "True",
		"False":  "",
	}
}

// joinItems joins a list with a separator. Definitions write it both ways round (`join .Categories ","` and
// `join "," .Categories`), so the list and the separator are told apart by type; an empty list gives "".
func joinItems(a, b any) string {
	toList := func(v any) ([]string, bool) {
		switch x := v.(type) {
		case []string:
			return x, true
		case nil:
			return nil, true
		}
		return nil, false
	}
	if sep, ok := a.(string); ok {
		if items, ok := toList(b); ok {
			return strings.Join(items, sep)
		}
	}
	if items, ok := toList(a); ok {
		if sep, ok := b.(string); ok {
			return strings.Join(items, sep)
		}
	}
	return ""
}

// hyphenConfig finds `.Config.some-name`, which the template language cannot read as a field.
var hyphenConfig = regexp.MustCompile(`\.Config\.([A-Za-z0-9_]+(?:-[A-Za-z0-9_]+)+)`)
