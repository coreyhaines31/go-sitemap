package sitemap

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const pageHome = `<html><body>
  <a href="/about">About</a>
  <a href="/blog/">Blog</a>
  <a href="https://elsewhere.test/">Off-site</a>
</body></html>
`

// healthySite has nothing wrong: robots.txt points at an index, the index at one urlset, and
// the crawl finds exactly the listed pages.
func healthySite() fixtureSite {
	s := fixtureSite{}
	s.add("/robots.txt", http.StatusOK, "text/plain", "User-agent: *\nDisallow: /admin/\nSitemap: {{base}}/sitemap_index.xml\n")
	s.xml("/sitemap_index.xml", `<?xml version="1.0" encoding="UTF-8"?>
<sitemapindex xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
  <sitemap><loc>{{base}}/sitemap-pages.xml</loc></sitemap>
</sitemapindex>
`)
	s.xml("/sitemap-pages.xml", `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
  <url><loc>{{base}}/</loc></url>
  <url><loc>{{base}}/about</loc></url>
  <url><loc>{{base}}/blog/</loc></url>
</urlset>
`)
	s.html("/", pageHome)
	s.html("/about", `<a href="/">Home</a> <a href="/admin/">Admin</a>`)
	s.html("/blog/", `<a href="../about#team">About</a>`)
	return s
}

// brokenSite has one of every problem.
func brokenSite() fixtureSite {
	s := fixtureSite{}
	s.add("/robots.txt", http.StatusOK, "text/plain", `User-agent: *
Disallow: /private/
Sitemap: {{base}}/sitemap_index.xml
Sitemap: {{base}}/missing-sitemap.xml
`)
	s.xml("/sitemap_index.xml", `<sitemapindex xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
  <sitemap><loc>{{base}}/sitemap-pages.xml</loc></sitemap>
  <sitemap><loc>{{base}}/nested-index.xml</loc></sitemap>
  <sitemap><loc>{{base}}/not-xml.xml</loc></sitemap>
</sitemapindex>
`)
	s.xml("/nested-index.xml", "<sitemapindex><sitemap><loc>{{base}}/deeper.xml</loc></sitemap></sitemapindex>")
	s.html("/not-xml.xml", "<html><body>Oops</body></html>")
	s.xml("/sitemap-pages.xml", `<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
  <url><loc>{{base}}/</loc></url>
  <url><loc>{{base}}/gone</loc></url>
  <url><loc>{{base}}/old</loc></url>
  <url><loc>{{base}}/private/report</loc></url>
  <url><loc>{{base}}/draft</loc></url>
  <url><loc>{{base}}/feed</loc></url>
  <url><loc>https://other.test/page</loc></url>
  <url><loc>/relative</loc></url>
  <url><loc>{{base}}/</loc></url>
</urlset>
`)
	s.html("/", `<a href="/unlisted">Unlisted</a> <a href="/draft">Draft</a> <a href="/private/report">Private</a>`)
	s.addWith("/old", http.StatusMovedPermanently, "text/html", "Location: {{base}}/new", "")
	s.html("/new", "new")
	s.html("/draft", `<meta name="robots" content="noindex"> draft`)
	s.addWith("/feed", http.StatusOK, "application/rss+xml", "X-Robots-Tag: noindex", "<rss/>")
	s.html("/unlisted", `<a href="/">Home</a>`)
	s.add("/private/report", http.StatusOK, "text/html", "secret")
	return s
}

// cliRun is what one run of the command line printed and returned.
type cliRun struct {
	code     int
	out, err string
	// base is http://127.0.0.1:PORT of the fixture server for this run.
	base string
}

// runCLIAgainst starts site on an ephemeral 127.0.0.1 port and runs the command line argv
// against it, with {{base}} replaced by the server's base URL.
func runCLIAgainst(t *testing.T, site fixtureSite, argv ...string) cliRun {
	t.Helper()
	return runCLIWithStdin(t, site, "", argv...)
}

func runCLIWithStdin(t *testing.T, site fixtureSite, stdin string, argv ...string) cliRun {
	t.Helper()
	base := startFixture(t, site)
	args := make([]string, len(argv))
	for i, a := range argv {
		args[i] = strings.ReplaceAll(a, "{{base}}", base)
	}
	var out, errOut bytes.Buffer
	c := &CLI{Stdin: strings.NewReader(stdin), Stdout: &out, Stderr: &errOut, Fetcher: NewFetcher()}
	code := c.Run(args)
	return cliRun{code: code, out: out.String(), err: errOut.String(), base: base}
}

func decodeJSON[T any](t *testing.T, text string) T {
	t.Helper()
	var v T
	if err := json.Unmarshal([]byte(text), &v); err != nil {
		t.Fatalf("decoding %q: %v", text, err)
	}
	return v
}

func kindsOf(r Report) []string {
	out := []string{}
	for _, p := range r.Problems {
		out = append(out, p.Kind+" "+p.URL)
	}
	return out
}

func mustContain(t *testing.T, haystack, needle string) {
	t.Helper()
	if !strings.Contains(haystack, needle) {
		t.Errorf("output does not contain %q:\n%s", needle, haystack)
	}
}

func expectCode(t *testing.T, r cliRun, want int) {
	t.Helper()
	if r.code != want {
		t.Fatalf("exit %d, want %d\nstdout:\n%s\nstderr:\n%s", r.code, want, r.out, r.err)
	}
}

func TestCheckPassesAHealthySiteWithAndWithoutCrawling(t *testing.T) {
	plain := runCLIAgainst(t, healthySite(), "check", "{{base}}")
	expectCode(t, plain, 0)
	mustContain(t, plain.out, "robots.txt  "+plain.base+"/robots.txt: found")
	mustContain(t, plain.out, "sitemap     "+plain.base+"/sitemap_index.xml: index of 1 sitemap")
	mustContain(t, plain.out, "sitemap     "+plain.base+"/sitemap-pages.xml: 3 URLs")
	mustContain(t, plain.out, "pages       3 listed, 3 OK")
	if !strings.HasSuffix(plain.out, "No problems found.\n") {
		t.Errorf("text report should end with no problems:\n%s", plain.out)
	}

	crawled := runCLIAgainst(t, healthySite(), "check", "{{base}}/", "--crawl", "--json")
	expectCode(t, crawled, 0)
	r := decodeJSON[Report](t, crawled.out)
	// "/", "/about" and "/blog/"; "/admin/" is blocked and the off-site link is ignored.
	if r.Listed != 3 || r.OK != 3 || r.Crawled != 3 || len(r.Problems) != 0 {
		t.Errorf("report = %+v", r)
	}
}

func TestCheckFlagsEveryKindOfSitemapAndURLProblemAndExits1(t *testing.T) {
	run1 := runCLIAgainst(t, brokenSite(), "check", "{{base}}", "--crawl", "--json")
	expectCode(t, run1, 1)
	b := run1.base
	r := decodeJSON[Report](t, run1.out)
	want := []string{
		"sitemap_nested_index " + b + "/nested-index.xml",
		"sitemap_invalid " + b + "/not-xml.xml",
		"url_invalid /relative",
		"sitemap_unreachable " + b + "/missing-sitemap.xml",
		"url_status " + b + "/gone",
		"url_status " + b + "/old",
		"url_blocked " + b + "/private/report",
		"url_noindex " + b + "/draft",
		"url_noindex " + b + "/feed",
		"url_other_host https://other.test/page",
		"missing_from_sitemap " + b + "/unlisted",
	}
	if got := kindsOf(r); !reflect.DeepEqual(got, want) {
		t.Fatalf("problems =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if r.Listed != 7 || r.OK != 1 {
		t.Errorf("listed %d, ok %d; want 7 and 1", r.Listed, r.OK)
	}
	mustContain(t, strings.Join(r.Notes, "\n"), "listed more than once: "+b+"/")
	details := map[int]string{
		1:  "root element is <html>, not <urlset> or <sitemapindex>",
		3:  "HTTP 404",
		4:  "HTTP 404",
		5:  "HTTP 301 redirect to " + b + "/new; list the final URL instead",
		6:  "blocked for * by robots.txt line 2: Disallow: /private/",
		9:  "not on " + b + "; sitemaps may only list URLs on their own site",
		10: "found by crawling (linked from " + b + "/) but not in any sitemap",
	}
	for i, want := range details {
		if got := r.Problems[i].Detail; got != want {
			t.Errorf("problem %d detail = %q, want %q", i, got, want)
		}
	}

	text := runCLIAgainst(t, brokenSite(), "check", "{{base}}")
	expectCode(t, text, 1)
	mustContain(t, text.out, "  BAD STATUS      "+text.base+"/gone\n                  HTTP 404\n")
	if !strings.HasSuffix(text.out, "10 problems found.\n") {
		t.Errorf("text report should end with 10 problems:\n%s", text.out)
	}
}

func TestCheckFlagsAnEmptySitemap(t *testing.T) {
	s := fixtureSite{}
	s.xml("/sitemap.xml", `<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9"></urlset>`)
	got := runCLIAgainst(t, s, "check", "{{base}}", "--json")
	expectCode(t, got, 1)
	r := decodeJSON[Report](t, got.out)
	if want := []string{"sitemap_empty " + got.base + "/sitemap.xml"}; !reflect.DeepEqual(kindsOf(r), want) {
		t.Errorf("problems = %v, want %v", kindsOf(r), want)
	}
}

func TestCheckObeysTheChosenUserAgentsRobotsGroup(t *testing.T) {
	s := fixtureSite{}
	s.add("/robots.txt", http.StatusOK, "text/plain", "User-agent: *\nAllow: /\n\nUser-agent: Googlebot\nDisallow: /beta\n")
	s.xml("/sitemap.xml", "<urlset><url><loc>{{base}}/beta</loc></url></urlset>")
	s.html("/beta", "beta")
	star := runCLIAgainst(t, s, "check", "{{base}}")
	expectCode(t, star, 0)
	mustContain(t, star.out, "robots.txt names no sitemap; trying "+star.base+"/sitemap.xml")
	google := runCLIAgainst(t, s, "check", "{{base}}", "--agent", "Googlebot")
	expectCode(t, google, 1)
	mustContain(t, google.out, "blocked for Googlebot by robots.txt line 5: Disallow: /beta")
}

func TestAMissingRobotsAllowsEverythingAndAnUnreachableOneBlocksEverything(t *testing.T) {
	missing := fixtureSite{}
	missing.xml("/sitemap.xml", "<urlset><url><loc>{{base}}/</loc></url></urlset>")
	missing.html("/", "home")
	m := runCLIAgainst(t, missing, "check", "{{base}}", "--json")
	expectCode(t, m, 0)
	mr := decodeJSON[Report](t, m.out)
	if mr.RobotsStatus != "missing" || mr.OK != 1 {
		t.Errorf("missing robots.txt: %+v", mr)
	}

	down := fixtureSite{}
	down.add("/robots.txt", http.StatusServiceUnavailable, "text/plain", "busy")
	down.xml("/sitemap.xml", "<urlset><url><loc>{{base}}/</loc></url></urlset>")
	down.html("/", "home")
	d := runCLIAgainst(t, down, "check", "{{base}}", "--json")
	expectCode(t, d, 1)
	dr := decodeJSON[Report](t, d.out)
	want := []string{"robots_unreachable " + d.base + "/robots.txt", "url_blocked " + d.base + "/"}
	if dr.RobotsStatus != "unreachable" || !reflect.DeepEqual(kindsOf(dr), want) {
		t.Fatalf("unreachable robots.txt: status %q, problems %v", dr.RobotsStatus, kindsOf(dr))
	}
	if got := dr.Problems[0].Detail; got != "HTTP 503; crawlers treat the whole site as blocked" {
		t.Errorf("detail = %q", got)
	}
	if got := dr.Problems[1].Detail; got != "robots.txt could not be fetched, so everything is blocked" {
		t.Errorf("detail = %q", got)
	}
}

func TestCheckFollowsRedirectsForRobotsAndSitemapFiles(t *testing.T) {
	s := fixtureSite{}
	s.addWith("/robots.txt", http.StatusMovedPermanently, "text/plain", "Location: {{base}}/live/robots.txt", "")
	s.add("/live/robots.txt", http.StatusOK, "text/plain", "User-agent: *\nDisallow: /tmp/\nSitemap: {{base}}/sitemap.xml\n")
	s.addWith("/sitemap.xml", http.StatusFound, "text/plain", "Location: {{base}}/live/sitemap.xml", "")
	s.xml("/live/sitemap.xml", "<urlset><url><loc>{{base}}/</loc></url><url><loc>{{base}}/tmp/x</loc></url></urlset>")
	s.html("/", "home")
	got := runCLIAgainst(t, s, "check", "{{base}}", "--json")
	expectCode(t, got, 1)
	r := decodeJSON[Report](t, got.out)
	if r.RobotsStatus != "found" {
		t.Errorf("robots status = %q", r.RobotsStatus)
	}
	if want := []SitemapSummary{{URL: got.base + "/sitemap.xml", Kind: "urlset", Entries: 2}}; !reflect.DeepEqual(r.Sitemaps, want) {
		t.Errorf("sitemaps = %+v", r.Sitemaps)
	}
	if want := []string{"url_blocked " + got.base + "/tmp/x"}; !reflect.DeepEqual(kindsOf(r), want) {
		t.Errorf("problems = %v", kindsOf(r))
	}
}

func TestCheckReadsOnlyTheSitemapsGivenAndCapsFetchesWithMaxURLs(t *testing.T) {
	s := fixtureSite{}
	s.add("/robots.txt", http.StatusOK, "text/plain", "Sitemap: {{base}}/broken.xml\n")
	s.xml("/good.xml", "<urlset><url><loc>{{base}}/a</loc></url><url><loc>{{base}}/b</loc></url><url><loc>{{base}}/c</loc></url></urlset>")
	s.html("/a", "a")
	s.html("/b", "b")
	got := runCLIAgainst(t, s, "check", "{{base}}", "--sitemap={{base}}/good.xml", "--max-urls", "2", "--json")
	expectCode(t, got, 0)
	r := decodeJSON[Report](t, got.out)
	if len(r.Sitemaps) != 1 || r.Listed != 3 || r.OK != 2 {
		t.Errorf("report = %+v", r)
	}
	if want := []string{"1 listed URLs were not fetched (--max-urls 2); raise it to check them"}; !reflect.DeepEqual(r.Notes, want) {
		t.Errorf("notes = %q", r.Notes)
	}
}

func TestCheckNotesWhenTheCrawlHitsItsLimit(t *testing.T) {
	got := runCLIAgainst(t, healthySite(), "check", "{{base}}", "--crawl", "--limit", "1")
	expectCode(t, got, 0)
	mustContain(t, got.out, "crawl       1 page fetched (stopped at the page limit)\n")
	mustContain(t, got.out, "  - the crawl stopped at --limit 1 pages; raise it to crawl further\n")
}

func TestRobotsReportsRulesAndPathVerdictsExiting1WhenAPathIsBlocked(t *testing.T) {
	blocked := runCLIAgainst(t, brokenSite(), "robots", "{{base}}", "--path", "/private/x", "--path", "{{base}}/blog?x=1")
	expectCode(t, blocked, 1)
	mustContain(t, blocked.out, "user agent *, group: *\n")
	mustContain(t, blocked.out, "  line 2: Disallow: /private/\n")
	mustContain(t, blocked.out, "  BLOCKED  /private/x  Disallow: /private/ (line 2)\n")
	mustContain(t, blocked.out, "  allowed  /blog?x=1\n")
	mustContain(t, blocked.out, "Sitemaps\n  "+blocked.base+"/sitemap_index.xml\n  "+blocked.base+"/missing-sitemap.xml\n")

	fine := runCLIAgainst(t, brokenSite(), "robots", "{{base}}", "--path", "about", "--json")
	expectCode(t, fine, 0)
	r := decodeJSON[RobotsReport](t, fine.out)
	if r.Status != "found" || r.Group != "*" {
		t.Errorf("status %q, group %q", r.Status, r.Group)
	}
	if want := []PathVerdict{{Path: "/about", Allowed: true}}; !reflect.DeepEqual(r.Paths, want) {
		t.Errorf("paths = %+v", r.Paths)
	}
	if want := []RuleOut{{Kind: "disallow", Pattern: "/private/", Line: 2}}; !reflect.DeepEqual(r.Rules, want) {
		t.Errorf("rules = %+v", r.Rules)
	}
}

func TestRobotsShowsIgnoredLinesAndAnUnreachableFile(t *testing.T) {
	s := fixtureSite{}
	s.add("/robots.txt", http.StatusOK, "text/plain", "User-agent: Googlebot\nDisallow: /g\nNoindex: /x\n")
	other := runCLIAgainst(t, s, "robots", "{{base}}", "--agent", "Bingbot")
	expectCode(t, other, 0)
	mustContain(t, other.out, "user agent Bingbot, group: none (everything allowed)\n")
	mustContain(t, other.out, "Ignored lines\n  line 3: unknown field `noindex`, ignored\n")

	down := fixtureSite{}
	down.add("/robots.txt", http.StatusInternalServerError, "text/plain", "oops")
	d := runCLIAgainst(t, down, "robots", "{{base}}", "--path", "/")
	expectCode(t, d, 1)
	mustContain(t, d.out, "robots.txt "+d.base+"/robots.txt: unreachable (HTTP 500; everything is blocked)\n")
	mustContain(t, d.out, "  BLOCKED  /  robots.txt unreachable\n")
}

func TestGenerateCrawlWritesTheIndexableSameHostPagesItFinds(t *testing.T) {
	all := runCLIAgainst(t, healthySite(), "generate", "--crawl", "{{base}}/")
	expectCode(t, all, 0)
	doc, err := ParseSitemap(all.out)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{all.base + "/", all.base + "/about", all.base + "/blog/"}; !reflect.DeepEqual(doc.Locs, want) {
		t.Errorf("locs = %q, want %q", doc.Locs, want)
	}
	if all.err != "skipped 1 URL blocked by robots.txt for *\n" {
		t.Errorf("stderr = %q", all.err)
	}

	// The noindex draft is crawled but left out, and the redirect is followed.
	s := brokenSite()
	s.html("/unlisted", `<a href="/old">Old</a> <a href="/gone">Gone</a>`)
	output := filepath.Join(t.TempDir(), "sitemap.xml")
	mixed := runCLIAgainst(t, s, "generate", "--crawl", "{{base}}", "--output", output)
	expectCode(t, mixed, 1)
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	written, err := ParseSitemap(string(data))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{mixed.base + "/", mixed.base + "/unlisted", mixed.base + "/new"}; !reflect.DeepEqual(written.Locs, want) {
		t.Errorf("written locs = %q, want %q", written.Locs, want)
	}
	mustContain(t, mixed.err, "broken link: "+mixed.base+"/gone answered HTTP 404 (linked from "+mixed.base+"/unlisted)\n")
	mustContain(t, mixed.err, "wrote 3 URLs to "+output+"\n")
	if mixed.out != "" {
		t.Errorf("stdout should be empty with --output, got %q", mixed.out)
	}

	capped := runCLIAgainst(t, healthySite(), "generate", "--crawl", "{{base}}", "--limit", "2")
	expectCode(t, capped, 0)
	cdoc, err := ParseSitemap(capped.out)
	if err != nil || len(cdoc.Locs) != 2 {
		t.Errorf("capped sitemap: %v %v", cdoc, err)
	}
	mustContain(t, capped.err, "stopped at --limit 2 pages; the sitemap may be incomplete\n")

	down := fixtureSite{}
	down.add("/robots.txt", http.StatusBadGateway, "text/plain", "")
	d := runCLIAgainst(t, down, "generate", "--crawl", "{{base}}")
	expectCode(t, d, 1)
	mustContain(t, d.err, "robots.txt "+d.base+"/robots.txt is unreachable (HTTP 502), so nothing may be crawled\n")
}

func TestGenerateURLsNormalizesDeduplicatesAndReportsBadLines(t *testing.T) {
	dir := t.TempDir()
	urls := filepath.Join(dir, "urls.txt")
	if err := os.WriteFile(urls, []byte("# pages\nHTTPS://Example.com\nhttps://example.com/\nhttps://example.com/a?x=1&y=2#frag\n\nnot-a-url\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := runCLIAgainst(t, fixtureSite{}, "generate", "--urls", urls)
	expectCode(t, got, 1)
	if got.err != "line 6: not an absolute http(s) URL, skipped: not-a-url\n" {
		t.Errorf("stderr = %q", got.err)
	}
	mustContain(t, got.out, "<loc>https://example.com/a?x=1&amp;y=2</loc>")
	doc, err := ParseSitemap(got.out)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"https://example.com/", "https://example.com/a?x=1&y=2"}; !reflect.DeepEqual(doc.Locs, want) {
		t.Errorf("locs = %q", doc.Locs)
	}

	clean := filepath.Join(dir, "clean.txt")
	if err := os.WriteFile(clean, []byte("https://example.com/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	expectCode(t, runCLIAgainst(t, fixtureSite{}, "generate", "--urls="+clean), 0)

	stdin := runCLIWithStdin(t, fixtureSite{}, "https://example.com/b\r\nhttps://example.com/b\r\n", "generate", "--urls", "-")
	expectCode(t, stdin, 0)
	sdoc, err := ParseSitemap(stdin.out)
	if err != nil || !reflect.DeepEqual(sdoc.Locs, []string{"https://example.com/b"}) {
		t.Errorf("stdin sitemap: %v %v", sdoc, err)
	}
}

func TestUsageErrorsExit2WithAMessage(t *testing.T) {
	none := runCLIAgainst(t, fixtureSite{})
	expectCode(t, none, 2)
	mustContain(t, none.out, "Usage:")
	help := runCLIAgainst(t, fixtureSite{}, "--help")
	expectCode(t, help, 0)
	mustContain(t, help.out, "Exit status: 0 no problems")
	version := runCLIAgainst(t, fixtureSite{}, "--version")
	expectCode(t, version, 0)
	if version.out != "go-sitemap "+Version+"\n" {
		t.Errorf("version = %q", version.out)
	}

	notUTF8 := filepath.Join(t.TempDir(), "latin1.txt")
	if err := os.WriteFile(notUTF8, []byte("https://example.com/caf\xe9\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cases := [][]string{
		{"check"},
		{"check", "example.com"},
		{"check", "{{base}}", "--limit", "0"},
		{"check", "{{base}}", "--limit", "ten"},
		{"check", "{{base}}", "--bogus"},
		{"check", "{{base}}", "--json=yes"},
		{"check", "{{base}}", "--agent", "/2.0"},
		{"check", "{{base}}", "extra"},
		{"check", "{{base}}", "--sitemap"},
		{"robots"},
		{"robots", "ftp://example.com"},
		{"generate"},
		{"generate", "{{base}}"},
		{"generate", "--urls", "/a", "--crawl", "{{base}}"},
		{"generate", "--urls", "/does-not-exist"},
		{"generate", "--urls", notUTF8},
		{"generate", "--crawl", "not a url"},
		{"deploy", "{{base}}"},
	}
	for _, c := range cases {
		r := runCLIAgainst(t, fixtureSite{}, c...)
		if r.code != 2 || !strings.HasPrefix(r.err, "go-sitemap: ") {
			t.Errorf("%q: exit %d, stderr %q; want exit 2 and a go-sitemap: message", c, r.code, r.err)
		}
	}
}
