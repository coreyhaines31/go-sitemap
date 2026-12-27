// Package sitemap checks a site's robots.txt and sitemap.xml and generates sitemaps.
//
// It is the library behind the go-sitemap command (see cmd/go-sitemap). It reads robots.txt
// following RFC 9309, reads and writes sitemap XML (https://www.sitemaps.org/protocol.html),
// fetches every listed URL, and can crawl same-origin pages to find ones a sitemap misses.
package sitemap
