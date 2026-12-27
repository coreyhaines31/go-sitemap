package sitemap

// CrawledPage is one page the crawler fetched.
type CrawledPage struct {
	URL    string `json:"url"`
	Status int    `json:"status"`
	// Indexable is true for 2xx HTML that does not ask to stay out of the index: a page a
	// sitemap should list.
	Indexable bool `json:"indexable"`
	// FoundOn is the first page that linked here, empty for the start page.
	FoundOn string `json:"found_on"`
}

// CrawlResult is everything one crawl found.
type CrawlResult struct {
	Pages []CrawledPage
	// Blocked are the same-origin URLs the crawler skipped because robots.txt blocks them.
	Blocked []string
	// Truncated is true when the page limit stopped the crawl with URLs still queued.
	Truncated bool
}

// PageNoIndex reports whether page asks search engines to leave it out of the index.
func PageNoIndex(page *Page, info PageInfo) bool {
	return info.NoIndex || RobotsDirectiveNoIndex(page.XRobotsTag)
}

// Crawl crawls same-origin pages breadth first from start, obeying robots for agent and
// fetching at most limit pages. Links come from <a href> and <area href> on HTML pages, and
// same-origin redirects are followed.
func (f *Fetcher) Crawl(start URL, robots *Robots, agent string, limit int) CrawlResult {
	result := CrawlResult{Pages: []CrawledPage{}, Blocked: []string{}}
	queue := []string{start.String()}
	foundOn := []string{""}
	seen := map[string]bool{start.String(): true}
	for next := 0; next < len(queue); next++ {
		urlText, from := queue[next], foundOn[next]
		u, ok := ParseURL(urlText)
		if !ok {
			continue
		}
		if !robots.Check(agent, u.Path).Allowed {
			result.Blocked = append(result.Blocked, urlText)
			continue
		}
		if len(result.Pages) >= limit {
			result.Truncated = true
			break
		}
		page := f.Fetch(urlText)
		var links []string
		indexable := false
		if page.OK() && page.IsHTML() {
			info := ScanHTML(page.Body)
			indexable = !PageNoIndex(page, info)
			base := u
			if info.HasBase {
				if b, ok := Resolve(u, info.Base); ok {
					base = b
				}
			}
			for _, href := range info.Links {
				if link, ok := Resolve(base, href); ok {
					links = append(links, link.String())
				}
			}
		} else if page.IsRedirect() && page.Location != "" {
			if link, ok := Resolve(u, page.Location); ok {
				links = append(links, link.String())
			}
		}
		for _, link := range links {
			lu, ok := ParseURL(link)
			if !ok || !SameOrigin(lu, start) || seen[link] {
				continue
			}
			seen[link] = true
			queue = append(queue, link)
			foundOn = append(foundOn, urlText)
		}
		result.Pages = append(result.Pages, CrawledPage{URL: urlText, Status: page.Status, Indexable: indexable, FoundOn: from})
	}
	return result
}
