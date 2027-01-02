package cardigann

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// node is one element of a result page: an HTML element or a JSON value. Rows and fields are read from nodes, so one
// definition works on HTML and JSON alike. Reading a value from a selector follows the original Cardigann's
// selector.go (text, attribute, remove, case, filters), extended with `optional` and `default`.
type node interface {
	// find returns the nodes the selector reaches; an empty selector returns the node itself.
	find(sel string) []node
	// text is the node's text, or the value of the attribute.
	text(attr string) (string, bool)
	// remove drops the elements matching sel from the node (HTML only).
	remove(sel string)
	// matches reports whether the node is, or contains, something matching the pattern (for `case`).
	matches(pattern string) bool
}

type htmlNode struct{ s *goquery.Selection }

func (n htmlNode) find(sel string) []node {
	if sel == "" {
		return []node{n}
	}
	var out []node
	n.s.Find(sel).Each(func(_ int, s *goquery.Selection) { out = append(out, htmlNode{s}) })
	return out
}

func (n htmlNode) text(attr string) (string, bool) {
	if attr != "" {
		return n.s.AttrOr(attr, ""), n.s.Is("[" + attr + "]")
	}
	return strings.TrimSpace(n.s.Text()), true
}

func (n htmlNode) remove(sel string) { n.s.Find(sel).Remove() }

func (n htmlNode) matches(p string) bool { return n.s.Is(p) || n.s.Has(p).Length() > 0 }

// jsonNode is a value in a JSON answer; up is the node it was reached from, so a selector can step back to it ("..year").
type jsonNode struct {
	v  any
	up *jsonNode
}

// find walks a dotted path: "data.items", "0.name". A "*" or an empty last step lists an array's items.
func (n jsonNode) find(sel string) []node {
	if sel == "" {
		return []node{n}
	}
	// "..year" reads a value of the row this one was reached from (a movie's year, for a row that is one of its torrents).
	for strings.HasPrefix(sel, "..") {
		if n.up == nil {
			return nil
		}
		n = *n.up
		sel = sel[2:]
		if sel == "" {
			return []node{n}
		}
	}
	cur := []any{n.v}
	for _, step := range strings.Split(sel, ".") {
		var next []any
		for _, c := range cur {
			switch t := c.(type) {
			case map[string]any:
				if step == "*" {
					for _, v := range t {
						next = append(next, v)
					}
				} else if v, ok := t[step]; ok {
					next = append(next, v)
				}
			case []any:
				if i, err := strconv.Atoi(step); err == nil && i >= 0 && i < len(t) {
					next = append(next, t[i])
				} else if step == "*" {
					next = append(next, t...)
				}
			}
		}
		cur = next
	}
	var out []node
	for _, c := range cur {
		if arr, ok := c.([]any); ok && !strings.HasSuffix(sel, ".*") {
			// a path that ends at an array means its items when used as rows
			for _, it := range arr {
				out = append(out, jsonNode{it, &n})
			}
			continue
		}
		out = append(out, jsonNode{c, &n})
	}
	return out
}

func (n jsonNode) text(attr string) (string, bool) {
	switch t := n.v.(type) {
	case nil:
		return "", false
	case string:
		return t, true
	case bool:
		return strconv.FormatBool(t), true
	case float64:
		if t == math.Trunc(t) && math.Abs(t) < 1e15 {
			return strconv.FormatInt(int64(t), 10), true
		}
		return strconv.FormatFloat(t, 'f', -1, 64), true
	case json.Number:
		return t.String(), true
	}
	b, _ := json.Marshal(n.v)
	return string(b), true
}

func (jsonNode) remove(string) {}

func (n jsonNode) matches(p string) bool {
	s, ok := n.text("")
	return ok && s == p
}

// value reads one value from a node with a selector block.
func (s Selector) value(from node, vars map[string]any) (string, error) {
	if t, has := s.TextValue(); has {
		v, err := apply(t, vars)
		if err != nil {
			return "", err
		}
		return runFilters(s.Filters, v, vars)
	}
	target := from
	if s.Selector != "" {
		found := from.find(s.Selector)
		if len(found) == 0 {
			return s.missing(fmt.Errorf("selector %q matched nothing", s.Selector), vars)
		}
		target = found[0]
	}
	if s.Remove != "" {
		target.remove(s.Remove)
	}
	if len(s.Case) > 0 {
		for pattern, val := range s.Case {
			if pattern == "*" || target.matches(pattern) {
				v, err := apply(val, vars)
				if err != nil {
					return "", err
				}
				return runFilters(s.Filters, v, vars)
			}
		}
		return s.missing(errors.New("none of the cases match"), vars)
	}
	v, ok := target.text(s.Attribute)
	if !ok {
		return s.missing(fmt.Errorf("attribute %q is missing", s.Attribute), vars)
	}
	out, err := runFilters(s.Filters, v, vars)
	if err != nil {
		return s.missing(err, vars)
	}
	return out, nil
}

// missing handles a value that could not be read: a default, an empty value for optional fields, or the error.
func (s Selector) missing(err error, vars map[string]any) (string, error) {
	if s.Default.Kind != 0 {
		return apply(s.Default.Value, vars)
	}
	if s.Optional {
		return "", nil
	}
	return "", err
}
