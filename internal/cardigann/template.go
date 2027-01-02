package cardigann

import (
	"bytes"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"text/template"
	"time"
	"unicode"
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
	re, err := compileRegexp(pattern)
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
	prepared, err := prepareTemplate(tpl, vars)
	if err != nil {
		return "", err
	}
	tpl2 := hyphenConfig.ReplaceAllString(prepared, `(index .Config "$1")`)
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

// prepareTemplate makes two things work that definition files rely on inside the quoted strings of an action:
//   - a template nested in the string, as in `{{ if eq "x{{ join .Categories "," }}" "x" }}`, is filled in first and its
//     result put into the string;
//   - a backslash that is not `\"` or `\\` stays a backslash (`"\s+"`, `"\b0(\d)\b"`), because these strings are regular
//     expressions, not Go escapes.
func prepareTemplate(tpl string, vars map[string]any) (string, error) {
	var out strings.Builder
	inAction, inStr := false, false
	for i := 0; i < len(tpl); {
		c := tpl[i]
		switch {
		case !inAction:
			if strings.HasPrefix(tpl[i:], "{{") {
				inAction = true
				out.WriteString("{{")
				i += 2
				continue
			}
			out.WriteByte(c)
			i++
		case inStr:
			switch {
			case c == '\\' && i+1 < len(tpl) && (tpl[i+1] == '"' || tpl[i+1] == '\\'):
				out.WriteString(tpl[i : i+2])
				i += 2
			case c == '\\':
				out.WriteString(`\\`)
				i++
			case c == '"':
				inStr = false
				out.WriteByte(c)
				i++
			case strings.HasPrefix(tpl[i:], "{{"):
				end := strings.Index(tpl[i:], "}}")
				if end < 0 {
					out.WriteString(tpl[i:])
					return out.String(), nil
				}
				inner, err := apply(tpl[i:i+end+2], vars)
				if err != nil {
					return "", err
				}
				out.WriteString(strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(inner))
				i += end + 2
			default:
				out.WriteByte(c)
				i++
			}
		default:
			switch {
			case c == '"':
				inStr = true
				out.WriteByte(c)
				i++
			case strings.HasPrefix(tpl[i:], "}}"):
				inAction = false
				out.WriteString("}}")
				i += 2
			default:
				out.WriteByte(c)
				i++
			}
		}
	}
	return out.String(), nil
}

// blockRe finds a .NET Unicode block in a class: \p{IsCyrillic}, \P{IsGreek}.
var blockRe = regexp.MustCompile(`\\([pP])\{Is([A-Za-z]+)\}`)

// compileRegexp compiles a pattern written for .NET. The one difference the definitions rely on is the block class
// \p{IsCyrillic}, which Go spells \p{Cyrillic}; a block that Go has as a script (Cyrillic, Greek, Arabic, Hebrew, Thai,
// Hiragana, Katakana...) is translated, any other is left as it is and fails as before.
func compileRegexp(pattern string) (*regexp.Regexp, error) {
	if strings.Contains(pattern, `\p{Is`) || strings.Contains(pattern, `\P{Is`) {
		pattern = blockRe.ReplaceAllStringFunc(pattern, func(m string) string {
			sub := blockRe.FindStringSubmatch(m)
			if _, ok := unicode.Scripts[sub[2]]; ok {
				return `\` + sub[1] + `{` + sub[2] + `}`
			}
			return m
		})
	}
	return regexp.Compile(pattern)
}
