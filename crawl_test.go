package sitemap

import (
	"fmt"
	"net"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestFetchReportsStatusHeadersAndNetworkErrors(t *testing.T) {
	site := fixtureSite{}
	site.addWith("/feed", http.StatusOK, "application/rss+xml", "X-Robots-Tag: noindex", "<rss/>")
	site.addWith("/old", http.StatusMovedPermanently, "text/html", "Location: {{base}}/new", "")
	site.html("/new", "new")
	base := startFixture(t, site)
	f := NewFetcher()

	feed := f.Fetch(base + "/feed")
	if !feed.OK() || feed.IsHTML() || feed.XRobotsTag != "noindex" || feed.Body != "<rss/>" {
		t.Errorf("feed = %+v", feed)
	}
	old := f.Fetch(base + "/old")
	if old.Status != 301 || old.Location != base+"/new" {
		t.Errorf("Fetch must not follow redirects: %+v", old)
	}
	followed := f.FetchFollowing(base + "/old")
	if followed.Status != 200 || followed.Body != "new" {
		t.Errorf("FetchFollowing must follow redirects: %+v", followed)
	}
	if got := f.Fetch(base + "/missing").Outcome(); got != "HTTP 404" {
		t.Errorf("missing outcome = %q", got)
	}

	// A port nothing listens on refuses the connection without leaving the machine.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closedURL := "http://" + ln.Addr().String() + "/x"
	ln.Close()
	gone := f.Fetch(closedURL)
	if gone.Status != 0 || gone.Error == "" || strings.HasPrefix(gone.Error, "Get ") {
		t.Errorf("network error page = %+v", gone)
	}
}

// redirectChain adds /<name>0 ... /<name>N-1, each redirecting to the next, and an HTML page
// at /<name>N.
func redirectChain(site fixtureSite, name string, n int) {
	for i := 0; i < n; i++ {
		site.addWith(fmt.Sprintf("/%s%d", name, i), http.StatusFound, "text/plain", fmt.Sprintf("Location: /%s%d", name, i+1), "")
	}
	site.html(fmt.Sprintf("/%s%d", name, n), "made it")
}

func TestFetchFollowingStopsAfterFiveRedirects(t *testing.T) {
	site := fixtureSite{}
	redirectChain(site, "five", 5)
	redirectChain(site, "six", 6)
	base := startFixture(t, site)
	f := NewFetcher()

	if p := f.FetchFollowing(base + "/five0"); p.Status != 200 || p.Body != "made it" {
		t.Errorf("five redirects should be followed: %+v", p)
	}
	if p := f.FetchFollowing(base + "/six0"); p.Status != 0 || p.Error != "more than 5 redirects" {
		t.Errorf("six redirects should fail: %+v", p)
	}
}

func TestCrawlStaysOnOriginObeysRobotsAndFollowsRedirects(t *testing.T) {
	site := fixtureSite{}
	site.html("/", `<a href="/a">A</a> <a href="/private/x">P</a> <a href="http://other.test/">Off</a> <a href="mailto:x@y">M</a>`)
	site.html("/a", `<base href="/docs/"><a href="page">Doc</a> <a href="/old">Old</a>`)
	site.html("/docs/page", `<meta name="robots" content="noindex"><a href="/">Home</a>`)
	site.addWith("/old", http.StatusMovedPermanently, "text/html", "Location: /new", "")
	site.html("/new", "new")
	base := startFixture(t, site)
	start, _ := ParseURL(base)
	robots := ParseRobots("User-agent: *\nDisallow: /private/\n")

	got := NewFetcher().Crawl(start, robots, "*", 100)
	want := []CrawledPage{
		{URL: base + "/", Status: 200, Indexable: true},
		{URL: base + "/a", Status: 200, Indexable: true, FoundOn: base + "/"},
		{URL: base + "/docs/page", Status: 200, Indexable: false, FoundOn: base + "/a"},
		{URL: base + "/old", Status: 301, Indexable: false, FoundOn: base + "/a"},
		{URL: base + "/new", Status: 200, Indexable: true, FoundOn: base + "/old"},
	}
	if !reflect.DeepEqual(got.Pages, want) {
		t.Errorf("pages =\n%+v\nwant\n%+v", got.Pages, want)
	}
	if !reflect.DeepEqual(got.Blocked, []string{base + "/private/x"}) || got.Truncated {
		t.Errorf("blocked = %v, truncated = %v", got.Blocked, got.Truncated)
	}

	capped := NewFetcher().Crawl(start, robots, "*", 2)
	if len(capped.Pages) != 2 || !capped.Truncated {
		t.Errorf("limit 2: %d pages, truncated = %v", len(capped.Pages), capped.Truncated)
	}
}
