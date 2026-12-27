// Command go-sitemap checks a site's robots.txt and sitemap.xml, and generates sitemaps.
//
// Run go-sitemap --help for usage.
package main

import (
	"os"

	sitemap "github.com/coreyhaines31/go-sitemap"
)

func main() {
	os.Exit(sitemap.Run(os.Args[1:]))
}
