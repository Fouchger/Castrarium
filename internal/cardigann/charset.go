package cardigann

import (
	"mime"
	"net/url"
	"sort"
	"strings"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/htmlindex"
)

// siteEncoding is the character set a site's pages are in: what its Content-Type says, else what the definition says
// (`encoding: windows-1251`). It is nil for UTF-8 and for a name that is not known, where the bytes are used as they are.
func siteEncoding(contentType, defined string) encoding.Encoding {
	name := ""
	if _, params, err := mime.ParseMediaType(contentType); err == nil {
		name = params["charset"]
	}
	if name == "" {
		name = defined
	}
	if name == "" {
		return nil
	}
	e, err := htmlindex.Get(name)
	if err != nil {
		return nil
	}
	if n, _ := htmlindex.Name(e); n == "utf-8" {
		return nil
	}
	return e
}

// toUTF8 turns a page in the site's character set into UTF-8, so selectors, filters and titles see real text.
func toUTF8(b []byte, e encoding.Encoding) []byte {
	if e == nil {
		return b
	}
	out, err := e.NewDecoder().Bytes(b)
	if err != nil {
		return b
	}
	return out
}

// escapeIn percent-encodes text for a URL in the site's character set ("%EF%EE" for Cyrillic in windows-1251), the way the
// site's own search form would send it. With no set, or text the set cannot hold, it is plain UTF-8.
func escapeIn(s string, e encoding.Encoding) string {
	if e != nil {
		if b, err := e.NewEncoder().Bytes([]byte(s)); err == nil {
			s = string(b)
		}
	}
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}

// formEncode is url.Values.Encode with the values in the site's character set.
func formEncode(v url.Values, e encoding.Encoding) string {
	if e == nil {
		return v.Encode()
	}
	var b strings.Builder
	keys := make([]string, 0, len(v))
	for k := range v {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		for _, x := range v[k] {
			if b.Len() > 0 {
				b.WriteByte('&')
			}
			b.WriteString(url.QueryEscape(encodeText(k, e)) + "=" + url.QueryEscape(encodeText(x, e)))
		}
	}
	return b.String()
}

func encodeText(s string, e encoding.Encoding) string {
	if out, err := e.NewEncoder().Bytes([]byte(s)); err == nil {
		return string(out)
	}
	return s
}
