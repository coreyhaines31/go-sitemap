package sitemap

import "fmt"

// Problem is one thing the report flags. Any problem makes the run exit 1.
type Problem struct {
	// Kind is a stable code such as "url_status" or "missing_from_sitemap" (see the README).
	Kind   string `json:"kind"`
	URL    string `json:"url"`
	Detail string `json:"detail"`
}

// SitemapSummary is one sitemap file the check read.
type SitemapSummary struct {
	URL string `json:"url"`
	// Kind is "urlset", "index", or "error".
	Kind string `json:"kind"`
	// Entries is how many URLs it lists: pages for a urlset, child sitemaps for an index.
	Entries int `json:"entries"`
}

// Report is everything check found.
type Report struct {
	Site      string `json:"site"`
	Agent     string `json:"agent"`
	RobotsURL string `json:"robots_url"`
	// RobotsStatus is "found", "missing" (4xx, so everything is allowed) or "unreachable"
	// (so nothing is).
	RobotsStatus string           `json:"robots_status"`
	Sitemaps     []SitemapSummary `json:"sitemaps"`
	// Listed is how many distinct page URLs the sitemaps list.
	Listed int `json:"listed"`
	// OK is how many listed URLs were fetched and answered 2xx with nothing wrong.
	OK int `json:"ok"`
	// Crawled is how many pages --crawl fetched, 0 without it.
	Crawled        int       `json:"crawled"`
	CrawlTruncated bool      `json:"crawl_truncated"`
	Problems       []Problem `json:"problems"`
	// Notes are things worth knowing that are not problems, such as ignored robots.txt lines.
	Notes []string `json:"notes"`
}

// CheckOptions configures RunCheck. Use DefaultCheckOptions for the command line's defaults.
type CheckOptions struct {
	Site  string
	Agent string
	// Sitemaps to read instead of the ones robots.txt names.
	Sitemaps []string
	Crawl    bool
	// Limit is the most pages to fetch while crawling.
	Limit int
	// MaxURLs is the most listed URLs to fetch; the rest are counted but not fetched.
	MaxURLs int
}

// DefaultCheckOptions are the command line's defaults for site.
func DefaultCheckOptions(site string) CheckOptions {
	return CheckOptions{Site: site, Agent: "*", Limit: 100, MaxURLs: 1000}
}

// UsageError is a command line or URL the tool can't use. The run exits 2.
type UsageError struct {
	Detail string
}

func (e *UsageError) Error() string { return e.Detail }

func usageErrorf(format string, args ...any) *UsageError {
	return &UsageError{Detail: fmt.Sprintf(format, args...)}
}

// RobotsFetch is how robots.txt was read.
type RobotsFetch struct {
	URL string
	// Status is "found", "missing" or "unreachable".
	Status string
	Robots *Robots
	// Error says why it couldn't be read, when Status is "unreachable".
	Error string
}

// FetchRobots fetches and parses origin's robots.txt, following up to 5 redirects. A 4xx
// means no rules; a 5xx, a network error or too many redirects means everything is blocked
// (RFC 9309 section 2.3.1).
func (f *Fetcher) FetchRobots(origin URL) RobotsFetch {
	u := origin.Origin() + "/robots.txt"
	page := f.FetchFollowing(u)
	switch {
	case page.OK():
		return RobotsFetch{URL: u, Status: "found", Robots: ParseRobots(page.Body)}
	case page.Status >= 400 && page.Status <= 499:
		return RobotsFetch{URL: u, Status: "missing", Robots: RobotsAllowAll()}
	default:
		return RobotsFetch{URL: u, Status: "unreachable", Robots: RobotsDisallowAll(), Error: page.Outcome()}
	}
}

func (r *Report) problem(kind, url, detail string) {
	r.Problems = append(r.Problems, Problem{Kind: kind, URL: url, Detail: detail})
}

func (r *Report) note(format string, args ...any) {
	r.Notes = append(r.Notes, fmt.Sprintf(format, args...))
}

// readSitemap reads one sitemap file, recording it in the report. It returns nil when the
// file couldn't be fetched or parsed.
func (f *Fetcher) readSitemap(report *Report, u string) *SitemapDoc {
	page := f.FetchFollowing(u)
	if !page.OK() {
		report.Sitemaps = append(report.Sitemaps, SitemapSummary{URL: u, Kind: "error"})
		report.problem("sitemap_unreachable", u, page.Outcome())
		return nil
	}
	doc, err := ParseSitemap(page.Body)
	if err != nil {
		report.Sitemaps = append(report.Sitemaps, SitemapSummary{URL: u, Kind: "error"})
		report.problem("sitemap_invalid", u, err.Error())
		return nil
	}
	kind := "urlset"
	if doc.Kind == Index {
		kind = "index"
	}
	report.Sitemaps = append(report.Sitemaps, SitemapSummary{URL: u, Kind: kind, Entries: len(doc.Locs)})
	if len(doc.Locs) == 0 {
		report.problem("sitemap_empty", u, "lists no URLs")
	}
	return doc
}

// RunCheck runs the whole check. Only a bad Site URL fails, with a *UsageError; everything
// else is a problem in the report.
func (f *Fetcher) RunCheck(opts CheckOptions) (*Report, error) {
	site, ok := ParseURL(opts.Site)
	if !ok {
		return nil, usageErrorf("not an absolute http(s) URL: %s", opts.Site)
	}
	rf := f.FetchRobots(site)
	report := &Report{
		Site: site.String(), Agent: opts.Agent, RobotsURL: rf.URL, RobotsStatus: rf.Status,
		Sitemaps: []SitemapSummary{}, Problems: []Problem{}, Notes: []string{},
	}
	switch rf.Status {
	case "unreachable":
		report.problem("robots_unreachable", rf.URL, rf.Error+"; crawlers treat the whole site as blocked")
	case "missing":
		report.note("no robots.txt (%s); every path is allowed", rf.URL)
	}
	for _, w := range rf.Robots.Warnings {
		report.note("robots.txt %s", w)
	}

	// Which sitemaps to read: the ones asked for, else robots.txt's, else /sitemap.xml.
	roots := opts.Sitemaps
	if len(roots) == 0 {
		roots = rf.Robots.Sitemaps
		if len(roots) == 0 {
			guess := site.Origin() + "/sitemap.xml"
			report.note("robots.txt names no sitemap; trying %s", guess)
			roots = []string{guess}
		}
	}

	// Page URLs, normalized and deduplicated, in the order the sitemaps list them.
	var pages []URL
	listed := map[string]bool{}
	for _, root := range roots {
		doc := f.readSitemap(report, root)
		if doc == nil {
			continue
		}
		var locs []string
		if doc.Kind == Index {
			for _, child := range doc.Locs {
				cd := f.readSitemap(report, child)
				if cd == nil {
					continue
				}
				if cd.Kind == Index {
					report.problem("sitemap_nested_index", child, "a sitemap index inside a sitemap index is not allowed; not followed")
					continue
				}
				locs = append(locs, cd.Locs...)
			}
		} else {
			locs = doc.Locs
		}
		for _, loc := range locs {
			u, ok := ParseURL(loc)
			if !ok {
				report.problem("url_invalid", loc, "not an absolute http(s) URL")
				continue
			}
			if listed[u.String()] {
				report.note("listed more than once: %s", u)
				continue
			}
			listed[u.String()] = true
			pages = append(pages, u)
		}
	}
	report.Listed = len(pages)

	fetched, overLimit := 0, 0
	for _, u := range pages {
		p := u.String()
		if !SameOrigin(u, site) {
			report.problem("url_other_host", p, fmt.Sprintf("not on %s; sitemaps may only list URLs on their own site", site.Origin()))
			continue
		}
		if v := rf.Robots.Check(opts.Agent, u.Path); !v.Allowed {
			report.problem("url_blocked", p, BlockedDetail(v, opts.Agent))
			continue
		}
		if fetched >= opts.MaxURLs {
			overLimit++
			continue
		}
		fetched++
		page := f.Fetch(p)
		if !page.OK() {
			detail := page.Outcome()
			if page.IsRedirect() && page.Location != "" {
				detail += " redirect to " + page.Location + "; list the final URL instead"
			}
			report.problem("url_status", p, detail)
			continue
		}
		noindex := RobotsDirectiveNoIndex(page.XRobotsTag) || (page.IsHTML() && ScanHTML(page.Body).NoIndex)
		if noindex {
			report.problem("url_noindex", p, "the page asks not to be indexed (robots meta tag or X-Robots-Tag)")
			continue
		}
		report.OK++
	}
	if overLimit > 0 {
		report.note("%d listed URLs were not fetched (--max-urls %d); raise it to check them", overLimit, opts.MaxURLs)
	}

	if opts.Crawl {
		result := f.Crawl(site, rf.Robots, opts.Agent, opts.Limit)
		report.Crawled = len(result.Pages)
		report.CrawlTruncated = result.Truncated
		if result.Truncated {
			report.note("the crawl stopped at --limit %d pages; raise it to crawl further", opts.Limit)
		}
		for _, cp := range result.Pages {
			if cp.Indexable && !listed[cp.URL] {
				via := "the start page"
				if cp.FoundOn != "" {
					via = "linked from " + cp.FoundOn
				}
				report.problem("missing_from_sitemap", cp.URL, "found by crawling ("+via+") but not in any sitemap")
			}
		}
	}
	return report, nil
}

// BlockedDetail explains a blocking verdict, such as
// "blocked for * by robots.txt line 2: Disallow: /private/".
func BlockedDetail(v Verdict, agent string) string {
	switch {
	case v.Rule == nil:
		return "blocked by robots.txt"
	case v.Rule.Line == 0:
		return "robots.txt could not be fetched, so everything is blocked"
	default:
		return fmt.Sprintf("blocked for %s by robots.txt line %d: %s: %s", agent, v.Rule.Line, v.Rule.Kind, v.Rule.Pattern)
	}
}
