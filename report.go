package sitemap

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// ProblemLabel is a short label for a problem code, shown in the text report.
func ProblemLabel(kind string) string {
	switch kind {
	case "robots_unreachable":
		return "ROBOTS.TXT"
	case "sitemap_unreachable", "sitemap_invalid", "sitemap_empty", "sitemap_nested_index":
		return "SITEMAP"
	case "url_invalid":
		return "INVALID URL"
	case "url_other_host":
		return "OTHER HOST"
	case "url_blocked":
		return "BLOCKED"
	case "url_status":
		return "BAD STATUS"
	case "url_noindex":
		return "NOINDEX"
	case "missing_from_sitemap":
		return "NOT IN SITEMAP"
	default:
		return strings.ToUpper(kind)
	}
}

// padEnd is s followed by spaces up to width bytes, and always at least one.
func padEnd(s string, width int) string {
	return s + strings.Repeat(" ", max(width-len(s), 1))
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// RenderText is the report as text for a terminal or a CI log.
func RenderText(r *Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "go-sitemap check %s (user agent: %s)\n\n", r.Site, r.Agent)
	fmt.Fprintf(&b, "robots.txt  %s: %s\n", r.RobotsURL, r.RobotsStatus)
	for _, s := range r.Sitemaps {
		what := "could not be read"
		switch s.Kind {
		case "index":
			what = "index of " + plural(s.Entries, "sitemap", "sitemaps")
		case "urlset":
			what = plural(s.Entries, "URL", "URLs")
		}
		fmt.Fprintf(&b, "sitemap     %s: %s\n", s.URL, what)
	}
	fmt.Fprintf(&b, "pages       %d listed, %d OK\n", r.Listed, r.OK)
	if r.Crawled > 0 {
		more := ""
		if r.CrawlTruncated {
			more = " (stopped at the page limit)"
		}
		fmt.Fprintf(&b, "crawl       %s fetched%s\n", plural(r.Crawled, "page", "pages"), more)
	}
	if len(r.Notes) > 0 {
		b.WriteString("\nNotes\n")
		for _, n := range r.Notes {
			fmt.Fprintf(&b, "  - %s\n", n)
		}
	}
	if len(r.Problems) == 0 {
		b.WriteString("\nNo problems found.\n")
		return b.String()
	}
	fmt.Fprintf(&b, "\nProblems (%d)\n", len(r.Problems))
	indent := strings.Repeat(" ", 16)
	for _, p := range r.Problems {
		fmt.Fprintf(&b, "  %s%s\n", padEnd(ProblemLabel(p.Kind), 16), p.URL)
		fmt.Fprintf(&b, "  %s%s\n", indent, p.Detail)
	}
	fmt.Fprintf(&b, "\n%s found.\n", plural(len(r.Problems), "problem", "problems"))
	return b.String()
}

// renderJSON is v as pretty-printed JSON, leaving &, < and > in URLs unescaped.
func renderJSON(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		// Reports hold only strings, numbers and booleans, so encoding can't fail.
		panic(err)
	}
	return buf.String()
}

// RenderJSON is the report as pretty-printed JSON.
func RenderJSON(r *Report) string {
	return renderJSON(r)
}
