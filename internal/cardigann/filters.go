package cardigann

import (
	"errors"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// Filters change a value one step at a time. The names and the meaning of the arguments follow the original Cardigann
// project (its filters.go: querystring, timeparse/dateparse, regexp, split, replace, trim, append, prepend, and the
// time-ago parsing); the rest are added for the trackers that need them. The date layouts are Go layouts.

// outputTime is the one format a date ends up in.
const outputTime = time.RFC1123Z

// runFilters applies the filters in order.
func runFilters(filters []Filter, value string, vars map[string]any) (string, error) {
	var err error
	for _, f := range filters {
		if value, err = runFilter(f, value, vars); err != nil {
			return "", fmt.Errorf("filter %s: %w", f.Name, err)
		}
	}
	return value, nil
}

func runFilter(f Filter, v string, vars map[string]any) (string, error) {
	args := f.args()
	// arguments may contain templates ({{ .Config.x }})
	for i, a := range args {
		out, err := apply(a, vars)
		if err != nil {
			return "", err
		}
		args[i] = out
	}
	need := func(n int) error {
		if len(args) < n {
			return fmt.Errorf("needs %d argument(s)", n)
		}
		return nil
	}
	switch strings.ToLower(f.Name) {
	case "querystring":
		if err := need(1); err != nil {
			return "", err
		}
		u, err := url.Parse(v)
		if err != nil {
			return "", err
		}
		return u.Query().Get(args[0]), nil
	case "timeparse", "dateparse":
		return filterDate(args, v, time.Now())
	case "timeago", "fuzzytime", "reltime":
		return filterFuzzy(v, time.Now())
	case "regexp":
		if err := need(1); err != nil {
			return "", err
		}
		re, err := compileRegexp(args[0])
		if err != nil {
			return "", err
		}
		m := re.FindStringSubmatch(v)
		switch {
		case m == nil:
			return "", nil // no match gives empty text, as definitions expect
		case len(m) > 1:
			return m[1], nil
		}
		return m[0], nil
	case "re_replace":
		if err := need(2); err != nil {
			return "", err
		}
		re, err := compileRegexp(args[0])
		if err != nil {
			return "", err
		}
		return re.ReplaceAllString(v, args[1]), nil
	case "split":
		if err := need(2); err != nil {
			return "", err
		}
		pos, err := strconv.Atoi(strings.TrimSpace(args[1]))
		if err != nil {
			return "", errors.New("the position must be a number")
		}
		parts := strings.Split(v, args[0])
		if pos < 0 {
			pos += len(parts)
		}
		if pos < 0 || pos >= len(parts) {
			return "", errors.New("the position is outside the text")
		}
		return parts[pos], nil
	case "replace":
		if err := need(2); err != nil {
			return "", err
		}
		return strings.ReplaceAll(v, args[0], args[1]), nil
	case "trim":
		if len(args) == 0 {
			return strings.TrimSpace(v), nil
		}
		return strings.Trim(v, args[0]), nil
	case "trimprefix":
		if err := need(1); err != nil {
			return "", err
		}
		return strings.TrimPrefix(v, args[0]), nil
	case "trimsuffix":
		if err := need(1); err != nil {
			return "", err
		}
		return strings.TrimSuffix(v, args[0]), nil
	case "append":
		if err := need(1); err != nil {
			return "", err
		}
		return v + args[0], nil
	case "prepend":
		if err := need(1); err != nil {
			return "", err
		}
		return args[0] + v, nil
	case "tolower":
		return strings.ToLower(v), nil
	case "toupper":
		return strings.ToUpper(v), nil
	case "urldecode":
		return url.QueryUnescape(v)
	case "urlencode":
		return url.QueryEscape(v), nil
	case "htmldecode":
		return html.UnescapeString(v), nil
	case "htmlencode":
		return html.EscapeString(v), nil
	case "diacritics":
		t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
		out, _, err := transform.String(t, v)
		return out, err
	case "validfilename":
		return strings.Map(func(r rune) rune {
			if strings.ContainsRune(`\/:*?"<>|`, r) {
				return '_'
			}
			return r
		}, v), nil
	case "validate":
		if err := need(1); err != nil {
			return "", err
		}
		allowed := map[rune]bool{}
		for _, r := range args[0] {
			allowed[r] = true
		}
		return strings.Map(func(r rune) rune {
			if allowed[r] {
				return r
			}
			return -1
		}, v), nil
	case "hexdump", "strdump":
		return v, nil // debugging filters in other tools; they leave the value alone
	}
	return "", errors.New("unknown filter")
}

var dateLayouts = []string{
	time.RFC1123Z, time.RFC1123, time.RFC3339, "2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02", "02-01-2006 15:04:05",
	"01/02/2006 15:04:05", "01/02/2006", "Jan 2 2006", "Jan 2, 2006", "2 Jan 2006", "January 2, 2006", "2006/01/02 15:04:05", "2006/01/02",
}

// filterDate parses a date with the given Go layouts (or, with none, the common ones) and returns it in one format.
func filterDate(layouts []string, v string, now time.Time) (string, error) {
	v = strings.TrimSpace(v)
	if len(layouts) == 0 {
		layouts = dateLayouts
	}
	for _, l := range layouts {
		t, err := time.Parse(goLayout(l), v)
		if err != nil && strings.Contains(goLayout(l), "-07:00") { // "zzz" also takes a zone written without the colon (+0800)
			t, err = time.Parse(strings.Replace(goLayout(l), "-07:00", "-0700", 1), v)
		}
		if err != nil && strings.Contains(goLayout(l), "Jan") && !strings.Contains(goLayout(l), "January") { // MMM also takes a full month name
			t, err = time.Parse(strings.Replace(goLayout(l), "Jan", "January", 1), v)
		}
		if err == nil {
			if t.Year() == 0 { // a layout without a year
				t = t.AddDate(now.Year(), 0, 0)
			}
			return t.UTC().Format(outputTime), nil
		}
	}
	if _, err := strconv.ParseInt(v, 10, 64); err == nil && len(v) >= 9 { // a unix time
		n, _ := strconv.ParseInt(v, 10, 64)
		if len(v) >= 12 {
			n /= 1000
		}
		return time.Unix(n, 0).UTC().Format(outputTime), nil
	}
	return "", fmt.Errorf("no date layout matches %q", v)
}

var (
	agoRe      = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(years?|yrs?|y|months?|mos?|weeks?|wks?|w|days?|d|hours?|hrs?|h|minutes?|mins?|m|seconds?|secs?|s)\b`)
	todayRe    = regexp.MustCompile(`(?i)\b(today|yesterday|tomorrow)\b`)
	clockRe    = regexp.MustCompile(`(\d{1,2}):(\d{2})(?::(\d{2}))?\s*([AaPp][Mm])?`)
	monthDayRe = regexp.MustCompile(`^(\d{1,2})-(\d{1,2})\b`)
	spacesRe   = regexp.MustCompile(`\s+`)
)

// filterFuzzy reads "5 hours ago", "2 days 3 hours ago", "Today 14:30", "Yesterday 09:00 PM" and a few plain dates.
func filterFuzzy(v string, now time.Time) (string, error) {
	s := strings.TrimSpace(spacesRe.ReplaceAllString(v, " "))
	if s == "" {
		return "", errors.New("empty date")
	}
	if strings.Contains(strings.ToLower(s), "ago") || (agoRe.MatchString(s) && !todayRe.MatchString(s) && !strings.ContainsAny(s, "-/:,")) {
		t := now
		found := false
		for _, m := range agoRe.FindAllStringSubmatch(s, -1) {
			n, _ := strconv.ParseFloat(m[1], 64)
			unit := strings.ToLower(m[2])
			found = true
			switch {
			case strings.HasPrefix(unit, "y"):
				t = t.AddDate(-int(n), 0, 0)
			case strings.HasPrefix(unit, "mo"):
				t = t.AddDate(0, -int(n), 0)
			case strings.HasPrefix(unit, "w"):
				t = t.AddDate(0, 0, -7*int(n))
			case strings.HasPrefix(unit, "d"):
				t = t.Add(-time.Duration(n * 24 * float64(time.Hour)))
			case strings.HasPrefix(unit, "h"):
				t = t.Add(-time.Duration(n * float64(time.Hour)))
			case strings.HasPrefix(unit, "mi") || unit == "m":
				t = t.Add(-time.Duration(n * float64(time.Minute)))
			default:
				t = t.Add(-time.Duration(n * float64(time.Second)))
			}
		}
		if !found {
			return "", fmt.Errorf("cannot read %q as a time ago", v)
		}
		return t.UTC().Format(outputTime), nil
	}
	if m := todayRe.FindString(s); m != "" {
		day := now
		switch strings.ToLower(m) {
		case "yesterday":
			day = now.AddDate(0, 0, -1)
		case "tomorrow":
			day = now.AddDate(0, 0, 1)
		}
		h, mi, sec := 0, 0, 0
		if c := clockRe.FindStringSubmatch(s); c != nil {
			h, _ = strconv.Atoi(c[1])
			mi, _ = strconv.Atoi(c[2])
			sec, _ = strconv.Atoi(c[3])
			switch strings.ToLower(c[4]) {
			case "pm":
				if h < 12 {
					h += 12
				}
			case "am":
				if h == 12 {
					h = 0
				}
			}
		}
		return time.Date(day.Year(), day.Month(), day.Day(), h, mi, sec, 0, time.UTC).Format(outputTime), nil
	}
	if m := monthDayRe.FindStringSubmatch(s); m != nil { // "05-14 10:30": no year
		s = m[0] + "-" + strconv.Itoa(now.Year()) + s[len(m[0]):]
	}
	for _, l := range []string{"01-02-2006 15:04", "01-02-2006 15:04:05", "01-02-2006"} {
		if t, err := time.Parse(l, s); err == nil {
			return t.UTC().Format(outputTime), nil
		}
	}
	return filterDate(nil, s, now)
}

// goLayout turns a .NET date format ("yyyy-MM-dd HH:mm:ss zzz", as many definition files write it) into a Go layout.
// A layout that is already a Go one (it has no doubled y, M, d, H, m or s) is returned as it is.
func goLayout(l string) string {
	if !(strings.Contains(l, "yy") || strings.Contains(l, "MM") || strings.Contains(l, "dd") || strings.Contains(l, "HH") ||
		strings.Contains(l, "mm") || strings.Contains(l, "ss") || strings.Contains(l, "tt") || strings.Contains(l, "zzz")) {
		return l
	}
	tokens := []struct{ from, to string }{
		{"yyyy", "2006"}, {"yy", "06"}, {"MMMM", "January"}, {"MMM", "Jan"}, {"MM", "01"}, {"M", "1"},
		{"dddd", "Monday"}, {"ddd", "Mon"}, {"dd", "02"}, {"d", "2"}, {"HH", "15"}, {"H", "15"},
		{"hh", "03"}, {"h", "3"}, {"mm", "04"}, {"m", "4"}, {"ss", "05"}, {"s", "5"}, {"tt", "PM"}, {"t", "P"},
		{"zzz", "-07:00"}, {"zz", "-07"}, {"z", "-7"}, {"fff", "000"}, {"ff", "00"}, {"f", "0"},
	}
	var b strings.Builder
	for i := 0; i < len(l); {
		if l[i] == '\'' { // a quoted literal
			j := strings.IndexByte(l[i+1:], '\'')
			if j < 0 {
				b.WriteString(l[i+1:])
				break
			}
			b.WriteString(l[i+1 : i+1+j])
			i += j + 2
			continue
		}
		matched := false
		for _, tk := range tokens {
			if strings.HasPrefix(l[i:], tk.from) {
				b.WriteString(tk.to)
				i += len(tk.from)
				matched = true
				break
			}
		}
		if !matched {
			b.WriteByte(l[i])
			i++
		}
	}
	return b.String()
}
