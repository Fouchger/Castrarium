package cardigann

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// applyFilters runs a field's filter pipeline in order. An unknown filter
// name (dateparse, fuzzytime and others Jackett supports that aren't
// implemented yet) passes the value through unchanged rather than
// failing the whole row -- those filters matter for display formatting,
// not for whether a result is found at all.
func applyFilters(value string, filters []Filter) (string, error) {
	for _, f := range filters {
		var err error
		value, err = applyFilter(value, f)
		if err != nil {
			return "", fmt.Errorf("filter %s: %w", f.Name, err)
		}
	}
	return value, nil
}

func applyFilter(value string, f Filter) (string, error) {
	switch f.Name {
	case "trim":
		return strings.TrimSpace(value), nil
	case "replace":
		if len(f.Args) < 2 {
			return value, nil
		}
		return strings.ReplaceAll(value, f.Args[0], f.Args[1]), nil
	case "split":
		if len(f.Args) < 2 {
			return value, nil
		}
		parts := strings.Split(value, f.Args[0])
		idx, err := strconv.Atoi(f.Args[1])
		if err != nil {
			return value, nil
		}
		if idx < 0 {
			idx += len(parts)
		}
		if idx < 0 || idx >= len(parts) {
			return "", nil
		}
		return strings.TrimSpace(parts[idx]), nil
	case "regexp":
		if len(f.Args) < 1 {
			return value, nil
		}
		re, err := regexp.Compile(f.Args[0])
		if err != nil {
			return "", err
		}
		m := re.FindStringSubmatch(value)
		if m == nil {
			return "", nil
		}
		if len(m) > 1 {
			return m[1], nil
		}
		return m[0], nil
	case "re_replace":
		if len(f.Args) < 2 {
			return value, nil
		}
		re, err := regexp.Compile(f.Args[0])
		if err != nil {
			return "", err
		}
		return re.ReplaceAllString(value, f.Args[1]), nil
	case "append":
		if len(f.Args) < 1 {
			return value, nil
		}
		return value + f.Args[0], nil
	case "prepend":
		if len(f.Args) < 1 {
			return value, nil
		}
		return f.Args[0] + value, nil
	case "urldecode":
		decoded, err := url.QueryUnescape(value)
		if err != nil {
			return value, nil
		}
		return decoded, nil
	case "querystring":
		if len(f.Args) < 1 {
			return value, nil
		}
		u, err := url.Parse(value)
		if err != nil {
			return "", nil
		}
		return u.Query().Get(f.Args[0]), nil
	default:
		return value, nil
	}
}
