package cardigann

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"
)

// xmlDocument reads an XML answer (an RSS or Torznab feed) into a tree a selector can walk.
//
// The definitions were written for a reader of XML that ignores namespace prefixes and keeps the text of <link>, so
// "raw_title" finds <tv:raw_title>, "attr" finds <torznab:attr> and "link" finds the address between <link> tags. The HTML
// parser cannot give that: a colon in a name cannot be used in a selector, and <link> is a void element that loses its text.
// So the tree is built from the XML tokens directly: element and attribute names are the local names in lower case (as the
// HTML parser would give them, which is how the selectors are matched), attributes and text are kept.
func xmlDocument(body []byte) (*goquery.Document, error) {
	dec := xml.NewDecoder(bytes.NewReader(body))
	dec.Strict = false
	// The answer has been decoded to UTF-8 already, whatever its declaration says.
	dec.CharsetReader = func(_ string, in io.Reader) (io.Reader, error) { return in, nil }
	root := &html.Node{Type: html.DocumentNode}
	cur := root
	var depth int
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := &html.Node{Type: html.ElementNode, Data: strings.ToLower(t.Name.Local)}
			for _, a := range t.Attr {
				n.Attr = append(n.Attr, html.Attribute{Key: strings.ToLower(a.Name.Local), Val: a.Value})
			}
			cur.AppendChild(n)
			cur = n
			depth++
		case xml.EndElement:
			if cur.Parent != nil {
				cur = cur.Parent
			}
			depth--
		case xml.CharData:
			if depth > 0 {
				cur.AppendChild(&html.Node{Type: html.TextNode, Data: string(t)})
			}
		}
	}
	if root.FirstChild == nil {
		return nil, errors.New("the answer has no XML elements")
	}
	return goquery.NewDocumentFromNode(root), nil
}
