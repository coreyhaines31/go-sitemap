package sitemap

import (
	"reflect"
	"strings"
	"testing"
)

const sampleURLSet = `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9"
        xmlns:image="http://www.google.com/schemas/sitemap-image/1.1">
  <url>
    <loc>https://example.com/</loc>
    <lastmod>2026-12-01</lastmod>
  </url>
  <url>
    <loc>
      https://example.com/search?q=a&amp;page=2
    </loc>
    <image:image><image:loc>https://example.com/photo.jpg</image:loc></image:image>
    <image:loc>https://example.com/stray-extension.jpg</image:loc>
  </url>
  <!-- <url><loc>https://example.com/commented-out</loc></url> -->
  <url><loc><![CDATA[https://example.com/cdata?a=1&b=2]]></loc></url>
  <url><loc></loc></url>
</urlset>
`

const sampleIndex = `<?xml version="1.0" encoding="UTF-8"?>
<sitemapindex xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
  <sitemap><loc>https://example.com/sitemap-pages.xml</loc></sitemap>
  <sitemap><loc>https://example.com/sitemap-posts.xml</loc><lastmod>2026-12-01</lastmod></sitemap>
</sitemapindex>
`

func parseError(text string) string {
	if _, err := ParseSitemap(text); err != nil {
		return err.Error()
	}
	return "<parsed>"
}

func TestParseSitemapReadsPageLocsDecodesEntitiesAndCDATAAndSkipsExtensions(t *testing.T) {
	doc, err := ParseSitemap(sampleURLSet)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"https://example.com/", "https://example.com/search?q=a&page=2", "https://example.com/cdata?a=1&b=2"}
	if doc.Kind != URLSet || !reflect.DeepEqual(doc.Locs, want) {
		t.Fatalf("got %v %q, want urlset %q", doc.Kind, doc.Locs, want)
	}
}

func TestParseSitemapReadsASitemapIndex(t *testing.T) {
	doc, err := ParseSitemap(sampleIndex)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"https://example.com/sitemap-pages.xml", "https://example.com/sitemap-posts.xml"}
	if doc.Kind != Index || !reflect.DeepEqual(doc.Locs, want) {
		t.Fatalf("got %v %q, want index %q", doc.Kind, doc.Locs, want)
	}
}

func TestParseSitemapRefusesHTMLBrokenXMLAndOtherRoots(t *testing.T) {
	if got, want := parseError("<html><body>Not found</body></html>"), "root element is <html>, not <urlset> or <sitemapindex>"; got != want {
		t.Errorf("html: got %q, want %q", got, want)
	}
	if got := parseError(""); !strings.Contains(got, "no <urlset>") {
		t.Errorf("empty: got %q", got)
	}
	if got := parseError("<urlset><url><loc>a</loc></url"); !strings.HasPrefix(got, "not well-formed XML") {
		t.Errorf("broken: got %q", got)
	}
	if got := parseError("<urlset><url><loc>a</loc></url>"); !strings.HasPrefix(got, "not well-formed XML") {
		t.Errorf("unclosed root: got %q", got)
	}
}

func TestRenderSitemapEscapesAndRoundTripsThroughParseSitemap(t *testing.T) {
	urls := []string{"https://example.com/", "https://example.com/a?x=1&y=<2>", "https://example.com/café/'q'"}
	text := RenderSitemap(urls)
	if !strings.Contains(text, "<loc>https://example.com/a?x=1&amp;y=&lt;2&gt;</loc>") {
		t.Errorf("ampersand and angle brackets not escaped:\n%s", text)
	}
	if !strings.Contains(text, "café/&apos;q&apos;") {
		t.Errorf("apostrophes not escaped:\n%s", text)
	}
	if !strings.HasPrefix(text, "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<urlset xmlns=\"http://www.sitemaps.org/schemas/sitemap/0.9\">") {
		t.Errorf("unexpected header:\n%s", text)
	}
	back, err := ParseSitemap(text)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back.Locs, urls) {
		t.Fatalf("round trip: got %q, want %q", back.Locs, urls)
	}
	if empty, err := ParseSitemap(RenderSitemap(nil)); err != nil || len(empty.Locs) != 0 {
		t.Fatalf("empty sitemap: %v %v", empty, err)
	}
}
