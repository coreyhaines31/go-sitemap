package sitemap

import "testing"

func urlText(text string) string {
	u, ok := ParseURL(text)
	if !ok {
		return "<none>"
	}
	return u.String()
}

func resolved(t *testing.T, base, href string) string {
	t.Helper()
	b, ok := ParseURL(base)
	if !ok {
		t.Fatalf("bad base %q", base)
	}
	u, ok := Resolve(b, href)
	if !ok {
		return "<none>"
	}
	return u.String()
}

func checkPairs(t *testing.T, f func(string) string, cases [][2]string) {
	t.Helper()
	for _, c := range cases {
		if got := f(c[0]); got != c[1] {
			t.Errorf("%q: got %q, want %q", c[0], got, c[1])
		}
	}
}

func TestParseURLNormalizesCaseDefaultPortsEmptyPathsAndFragments(t *testing.T) {
	checkPairs(t, urlText, [][2]string{
		{"HTTPS://Example.COM", "https://example.com/"},
		{"http://example.com:80/a", "http://example.com/a"},
		{"https://example.com:443/a", "https://example.com/a"},
		{"http://127.0.0.1:8080/a?b=1#top", "http://127.0.0.1:8080/a?b=1"},
		{"https://example.com?q=1", "https://example.com/?q=1"},
		// Path case is significant and stays as written.
		{"https://example.com/Blog/", "https://example.com/Blog/"},
		{"  http://[::1]:8080/x  ", "http://[::1]:8080/x"},
	})
}

func TestParseURLRefusesNonHTTPSchemesUserinfoAndBadPorts(t *testing.T) {
	for _, in := range []string{
		"ftp://example.com/",
		"/relative",
		"https://user@example.com/",
		"http://example.com:0/",
		"http://example.com:70000/",
		"http://example.com:+80/",
		"http://:80/",
		"http:///path",
		"http://[::1/",
	} {
		if got := urlText(in); got != "<none>" {
			t.Errorf("%q: got %q, want <none>", in, got)
		}
	}
}

func TestParseURLRemovesDotSegmentsButKeepsTheQuery(t *testing.T) {
	checkPairs(t, urlText, [][2]string{
		{"https://example.com/a/./b/../c", "https://example.com/a/c"},
		{"https://example.com/a/b/..", "https://example.com/a/"},
		{"https://example.com/../x?y=../z", "https://example.com/x?y=../z"},
	})
}

func TestResolveHandlesAbsoluteRootRelativeQueryAndSchemeRelativeLinks(t *testing.T) {
	page := "https://example.com/blog/post.html?x=1"
	checkPairs(t, func(href string) string { return resolved(t, page, href) }, [][2]string{
		{"/about", "https://example.com/about"},
		{"other.html", "https://example.com/blog/other.html"},
		{"../pricing", "https://example.com/pricing"},
		{"?page=2", "https://example.com/blog/post.html?page=2"},
		{"#comments", "https://example.com/blog/post.html?x=1"},
		{"", "https://example.com/blog/post.html?x=1"},
		{"//cdn.example.com/a.js", "https://cdn.example.com/a.js"},
		{"https://other.test/x#y", "https://other.test/x"},
		{"mailto:hi@example.com", "<none>"},
		{"javascript:void(0)", "<none>"},
		{"tel:+15555550100", "<none>"},
	})
}

func TestSameOriginComparesSchemeHostAndPort(t *testing.T) {
	a, _ := ParseURL("http://127.0.0.1:8080/a")
	b, _ := ParseURL("http://127.0.0.1:8080/b")
	c, _ := ParseURL("http://127.0.0.1:8081/a")
	d, _ := ParseURL("https://127.0.0.1:8080/a")
	if !SameOrigin(a, b) || SameOrigin(a, c) || SameOrigin(a, d) {
		t.Fatal("SameOrigin must compare scheme, host and port")
	}
}
