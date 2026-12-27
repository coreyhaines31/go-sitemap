package sitemap

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRenderTextShowsSummaryNotesAndAlignedProblems(t *testing.T) {
	r := &Report{
		Site: "https://example.com/", Agent: "*", RobotsURL: "https://example.com/robots.txt", RobotsStatus: "found",
		Sitemaps: []SitemapSummary{
			{URL: "https://example.com/index.xml", Kind: "index", Entries: 1},
			{URL: "https://example.com/pages.xml", Kind: "urlset", Entries: 2},
			{URL: "https://example.com/broken.xml", Kind: "error"},
		},
		Listed: 2, OK: 1, Crawled: 1, CrawlTruncated: true,
		Problems: []Problem{{Kind: "url_status", URL: "https://example.com/gone", Detail: "HTTP 404"}},
		Notes:    []string{"listed more than once: https://example.com/"},
	}
	want := `go-sitemap check https://example.com/ (user agent: *)

robots.txt  https://example.com/robots.txt: found
sitemap     https://example.com/index.xml: index of 1 sitemap
sitemap     https://example.com/pages.xml: 2 URLs
sitemap     https://example.com/broken.xml: could not be read
pages       2 listed, 1 OK
crawl       1 page fetched (stopped at the page limit)

Notes
  - listed more than once: https://example.com/

Problems (1)
  BAD STATUS      https://example.com/gone
                  HTTP 404

1 problem found.
`
	if got := RenderText(r); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestProblemLabelCoversEveryCode(t *testing.T) {
	cases := map[string]string{
		"robots_unreachable": "ROBOTS.TXT", "sitemap_unreachable": "SITEMAP", "sitemap_invalid": "SITEMAP",
		"sitemap_empty": "SITEMAP", "sitemap_nested_index": "SITEMAP", "url_invalid": "INVALID URL",
		"url_other_host": "OTHER HOST", "url_blocked": "BLOCKED", "url_status": "BAD STATUS",
		"url_noindex": "NOINDEX", "missing_from_sitemap": "NOT IN SITEMAP", "something_new": "SOMETHING_NEW",
	}
	for kind, want := range cases {
		if got := ProblemLabel(kind); got != want {
			t.Errorf("%s: got %q, want %q", kind, got, want)
		}
	}
	if got := padEnd("NOT IN SITEMAP AT ALL", 16); got != "NOT IN SITEMAP AT ALL " {
		t.Errorf("padEnd must always leave one space, got %q", got)
	}
}

func TestRenderJSONUsesSnakeCaseFieldsAndEmptyLists(t *testing.T) {
	r := &Report{Site: "https://example.com/?a=1&b=2", Agent: "*", Sitemaps: []SitemapSummary{}, Problems: []Problem{}, Notes: []string{}}
	out := RenderJSON(r)
	if !strings.Contains(out, `"site": "https://example.com/?a=1&b=2"`) {
		t.Errorf("ampersands must stay readable:\n%s", out)
	}
	var fields map[string]any
	if err := json.Unmarshal([]byte(out), &fields); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"site", "agent", "robots_url", "robots_status", "sitemaps", "listed", "ok", "crawled", "crawl_truncated", "problems", "notes"} {
		if _, ok := fields[key]; !ok {
			t.Errorf("missing field %q", key)
		}
	}
	if !strings.Contains(out, `"problems": []`) {
		t.Errorf("an empty problem list must be [] not null:\n%s", out)
	}
}
