package sitemap

import (
	"encoding/xml"
	"errors"
	"io"
	"strings"
)

// SitemapKind is the root element of a sitemap file.
type SitemapKind int

const (
	URLSet SitemapKind = iota
	Index
)

// SitemapDoc is the <loc> values of one sitemap file, in document order.
type SitemapDoc struct {
	Kind SitemapKind
	Locs []string
}

// SitemapError says why a sitemap could not be read.
type SitemapError struct {
	Detail string
}

func (e *SitemapError) Error() string { return e.Detail }

// ParseSitemap reads the <loc> of every <url> in a <urlset>, or of every <sitemap> in a
// <sitemapindex>. Extension elements such as <image:loc> are skipped.
func ParseSitemap(text string) (*SitemapDoc, error) {
	dec := xml.NewDecoder(strings.NewReader(text))
	// Bodies are read as UTF-8 whatever the declaration says, as the protocol requires UTF-8.
	dec.CharsetReader = func(_ string, in io.Reader) (io.Reader, error) { return in, nil }
	var doc *SitemapDoc
	var root xml.Name
	// Local names of the open elements, outermost first, with their namespaces.
	var open []xml.Name
	inLoc := false
	var loc strings.Builder
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, &SitemapError{Detail: "not well-formed XML (" + err.Error() + ")"}
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if doc == nil {
				root = t.Name
				switch t.Name.Local {
				case "urlset":
					doc = &SitemapDoc{Kind: URLSet, Locs: []string{}}
				case "sitemapindex":
					doc = &SitemapDoc{Kind: Index, Locs: []string{}}
				default:
					return nil, &SitemapError{Detail: "root element is <" + t.Name.Local + ">, not <urlset> or <sitemapindex>"}
				}
			}
			entry := "url"
			if doc.Kind == Index {
				entry = "sitemap"
			}
			if len(open) == 2 && t.Name.Local == "loc" && t.Name.Space == root.Space &&
				open[1].Local == entry && open[1].Space == root.Space {
				inLoc = true
				loc.Reset()
			}
			open = append(open, t.Name)
		case xml.EndElement:
			if inLoc {
				if value := strings.TrimSpace(loc.String()); value != "" {
					doc.Locs = append(doc.Locs, value)
				}
				inLoc = false
			}
			if len(open) > 0 {
				open = open[:len(open)-1]
			}
		case xml.CharData:
			if inLoc {
				loc.Write(t)
			}
		}
	}
	if doc == nil {
		return nil, &SitemapError{Detail: "no <urlset> or <sitemapindex> element"}
	}
	return doc, nil
}

var xmlEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&apos;")

// XMLEscape escapes the five XML special characters, as the sitemap protocol asks for in <loc>.
func XMLEscape(s string) string {
	return xmlEscaper.Replace(s)
}

// RenderSitemap is a <urlset> sitemap listing urls in order.
func RenderSitemap(urls []string) string {
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<urlset xmlns=\"http://www.sitemaps.org/schemas/sitemap/0.9\">\n")
	for _, u := range urls {
		b.WriteString("  <url><loc>" + XMLEscape(u) + "</loc></url>\n")
	}
	b.WriteString("</urlset>\n")
	return b.String()
}
