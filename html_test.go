package sitemap

import (
	"reflect"
	"testing"
)

const samplePage = `<!DOCTYPE html>
<html><head>
  <base href="https://example.com/docs/">
  <META NAME="Robots" CONTENT="index, follow">
  <script>var s = '<a href="/from-script">';</script>
  <style>a[href="/from-style"] { color: red }</style>
</head><body>
  <!-- <a href="/commented">old</a> -->
  <a href="/about">About</a>
  <A HREF='pricing?plan=pro&amp;seats=5'>Pricing</A>
  <a class=nav href=/blog>Blog</a>
  <a name="anchor-only">no href</a>
  <map><area shape="rect" href="/map-target"></map>
  <a href = "mailto:hi@example.com" >Mail</a>
  <base href="/second-base-is-ignored/">
</body></html>
`

func TestScanHTMLFindsLinksAndBaseSkippingCommentsScriptsAndStyles(t *testing.T) {
	info := ScanHTML(samplePage)
	want := []string{"/about", "pricing?plan=pro&seats=5", "/blog", "/map-target", "mailto:hi@example.com"}
	if !reflect.DeepEqual(info.Links, want) {
		t.Errorf("links = %q, want %q", info.Links, want)
	}
	if !info.HasBase || info.Base != "https://example.com/docs/" {
		t.Errorf("base = %q (%v)", info.Base, info.HasBase)
	}
	if info.NoIndex {
		t.Error("index, follow is not noindex")
	}
}

func TestScanHTMLSeesNoindexInRobotsMetaTags(t *testing.T) {
	cases := map[string]bool{
		`<meta name="robots" content="noindex, follow">`: true,
		`<meta content='none' name='googlebot'>`:         true,
		`<meta name="description" content="noindex">`:    false,
		`<meta name="robots" content="noarchive">`:       false,
		`<meta name="bingbot" content="noindex">`:        false,
		`<html><head></head><body>no meta at all</body>`: false,
	}
	for in, want := range cases {
		if got := ScanHTML(in).NoIndex; got != want {
			t.Errorf("%s: noindex = %v, want %v", in, got, want)
		}
	}
}

func TestRobotsDirectiveNoIndexReadsXRobotsTagValues(t *testing.T) {
	cases := map[string]bool{
		"noindex":             true,
		"googlebot: noindex":  true,
		"noarchive, NoIndex":  true,
		"nofollow, noarchive": false,
		"":                    false,
	}
	for in, want := range cases {
		if got := RobotsDirectiveNoIndex(in); got != want {
			t.Errorf("%q: got %v, want %v", in, got, want)
		}
	}
}

func TestScanHTMLSurvivesTruncatedMarkup(t *testing.T) {
	cases := map[string][]string{
		`<a href="/x`:                      {"/x"},
		"<":                                {},
		"<!-- never closed <a href=/y>":    {},
		"<script>never closed <a href=/z>": {},
		"<SCRIPT>x</Script><a href=/w>":    {"/w"},
	}
	for in, want := range cases {
		if got := ScanHTML(in).Links; !reflect.DeepEqual(got, want) {
			t.Errorf("%q: links = %q, want %q", in, got, want)
		}
	}
}
