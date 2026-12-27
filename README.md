# go-sitemap

A small command-line checker for a site's `robots.txt` and `sitemap.xml`, written in Go. It finds the sitemap problems that quietly keep pages out of search results, and it can generate a sitemap when you don't have one.

This is the Go version of [blood-sitemap](https://github.com/coreyhaines31/blood-sitemap), with the same commands, options, reports and exit codes. There is also a Rust version, [`rust-sitemap`](https://github.com/coreyhaines31/rust-sitemap).

One binary, three commands:

- **`check`** reads robots.txt and the sitemaps it names, follows a sitemap index one level down, and fetches every listed URL. It flags URLs that fail or redirect, are blocked by robots.txt, are marked `noindex`, or sit on another host. With `--crawl` it also crawls the site and flags pages that are missing from the sitemap.
- **`robots`** shows which robots.txt rules apply to a user agent (default `*`) and whether given paths are blocked.
- **`generate`** writes a `sitemap.xml` from a list of URLs, or by crawling same-host pages from a start URL.

It prints a readable report or JSON, and **exits non-zero when it finds a problem**, so it can gate CI. It has no accounts, no hosted service, no analytics and no tracking: it only talks to the site you point it at.

## Build

You need Go 1.24 or newer. CI tests Go 1.24 through 1.27 on Linux.

```sh
# Install the binary into $(go env GOPATH)/bin
go install github.com/coreyhaines31/go-sitemap/cmd/go-sitemap@latest

# Or build it from a checkout
git clone https://github.com/coreyhaines31/go-sitemap && cd go-sitemap
go build -o go-sitemap ./cmd/go-sitemap
./go-sitemap --help
```

### Dependencies

None outside the Go standard library. It uses `net/http` for fetching (with `crypto/tls` for `https://`), `encoding/xml` to read sitemaps, `encoding/json` for reports and `html` to decode attribute entities. The `go.mod` file has no `require` lines.

The package at the repository root, `github.com/coreyhaines31/go-sitemap`, is the library behind the command, so you can also call `ParseRobots`, `ParseSitemap`, `RenderSitemap` or `Fetcher.RunCheck` from your own Go code.

## Run

### Check a site

```sh
go-sitemap check https://example.com --crawl
```

```text
go-sitemap check https://example.com/ (user agent: *)

robots.txt  https://example.com/robots.txt: found
sitemap     https://example.com/sitemap_index.xml: index of 1 sitemap
sitemap     https://example.com/sitemap-pages.xml: 4 URLs
pages       4 listed, 1 OK
crawl       3 pages fetched

Problems (5)
  BAD STATUS      https://example.com/gone.html
                  HTTP 404
  BLOCKED         https://example.com/private/a.html
                  blocked for * by robots.txt line 2: Disallow: /private/
  BAD STATUS      https://example.com/blog
                  HTTP 301 redirect to /blog/; list the final URL instead
  NOT IN SITEMAP  https://example.com/blog/
                  found by crawling (linked from https://example.com/) but not in any sitemap
  NOT IN SITEMAP  https://example.com/hidden.html
                  found by crawling (linked from https://example.com/) but not in any sitemap

5 problems found.
```

Options:

| Option | Meaning |
|---|---|
| `--agent UA` | Obey the robots.txt group for this user agent, such as `Googlebot` (default `*`). |
| `--sitemap URL` | Check this sitemap instead of the ones robots.txt names. Repeatable. |
| `--crawl` | Also crawl same-host pages from the site URL and flag ones missing from the sitemap. |
| `--limit N` | Fetch at most N pages while crawling (default 100). |
| `--max-urls N` | Fetch at most N sitemap URLs (default 1000); the rest are counted but not fetched. |
| `--json` | Print the report as JSON. |

Options take their value as `--limit 50` or `--limit=50`. When robots.txt names no sitemap and you pass no `--sitemap`, `check` tries `/sitemap.xml`.

`--json` prints the same report as an object:

```sh
go-sitemap check https://example.com --json | jq '.problems[] | select(.kind == "url_status") | .url'
```

```json
{
  "site": "https://example.com/",
  "agent": "*",
  "robots_url": "https://example.com/robots.txt",
  "robots_status": "found",
  "sitemaps": [{ "url": "https://example.com/sitemap.xml", "kind": "urlset", "entries": 4 }],
  "listed": 4,
  "ok": 1,
  "crawled": 0,
  "crawl_truncated": false,
  "problems": [{ "kind": "url_status", "url": "https://example.com/gone.html", "detail": "HTTP 404" }],
  "notes": []
}
```

### Check robots.txt rules

```sh
go-sitemap robots https://example.com --path /private/a.html --path /blog/
```

```text
robots.txt https://example.com/robots.txt: found
user agent *, group: *

Rules
  line 2: Disallow: /private/

Sitemaps
  https://example.com/sitemap_index.xml

Paths
  BLOCKED  /private/a.html  Disallow: /private/ (line 2)
  allowed  /blog/
```

`--path` takes a path or a full URL and can be repeated. The command exits 1 if any path is blocked or robots.txt can't be fetched, so `go-sitemap robots https://example.com --path / --path /pricing` makes a good CI check that your key pages stay crawlable. `--json` prints the rules, sitemaps, ignored lines and path verdicts as an object.

### Generate a sitemap

```sh
# From a list of URLs: one per line, blank lines and # comments ignored, - reads stdin
go-sitemap generate --urls urls.txt --output sitemap.xml

# By crawling same-host pages, obeying robots.txt
go-sitemap generate --crawl https://example.com --limit 500 --output sitemap.xml
```

The output is a `<urlset>` with one `<loc>` per URL, escaped as the protocol requires. URLs are normalized (lowercase scheme and host, no default port, no `#fragment`) and deduplicated. A crawl includes only pages that answered 2xx with HTML and don't ask to be left out of the index. Without `--output` the sitemap goes to stdout and messages go to stderr.

`generate` exits 1 when a line of `--urls` isn't an absolute http(s) URL or a crawl finds a broken link; it skips those and still writes the sitemap of the URLs it could use. It also exits 1, writing nothing, when `--crawl` can't fetch robots.txt, since nothing may then be crawled.

### Use it in CI

```yaml
- name: Check sitemap and robots.txt
  run: |
    go install github.com/coreyhaines31/go-sitemap/cmd/go-sitemap@latest
    go-sitemap check https://staging.example.com --crawl --limit 300
```

`http://` and private addresses such as `localhost` are allowed, so you can check a preview or staging build before it ships.

## What it reports

Exit status: **0** when there are no problems, **1** when there is at least one, **2** for a usage error (a bad option, an unreadable `--urls` file, a site that isn't an http(s) URL).

| Code (`--json`) | Label | Meaning |
|---|---|---|
| `robots_unreachable` | ROBOTS.TXT | robots.txt answered 5xx or didn't answer. Crawlers then treat the whole site as blocked ([RFC 9309](https://www.rfc-editor.org/rfc/rfc9309) §2.3.1.4), and so does this tool. |
| `sitemap_unreachable` | SITEMAP | A sitemap file didn't answer 2xx. |
| `sitemap_invalid` | SITEMAP | A sitemap isn't well-formed XML, or its root isn't `<urlset>` or `<sitemapindex>`. |
| `sitemap_empty` | SITEMAP | A sitemap lists no URLs. |
| `sitemap_nested_index` | SITEMAP | A sitemap index lists another index, which the protocol doesn't allow. It isn't followed. |
| `url_invalid` | INVALID URL | A `<loc>` isn't an absolute http(s) URL. |
| `url_other_host` | OTHER HOST | A listed URL is on a different scheme, host or port than the site (for example `www.` against the bare domain). It isn't fetched. |
| `url_blocked` | BLOCKED | robots.txt blocks a listed URL for the chosen user agent. The report names the rule and its line. It isn't fetched. |
| `url_status` | BAD STATUS | A listed URL answered something other than 2xx, including redirects, or didn't answer. |
| `url_noindex` | NOINDEX | A listed URL asks not to be indexed with a robots meta tag or `X-Robots-Tag` header. |
| `missing_from_sitemap` | NOT IN SITEMAP | `--crawl` found an indexable page that no sitemap lists. |

Notes, such as ignored robots.txt lines, duplicate `<loc>` entries or a crawl that hit its limit, are printed but don't change the exit status.

### How robots.txt is read

It follows RFC 9309. Each group of `User-agent` lines owns the `Allow` and `Disallow` rules under it. The agent's own groups apply, merged, and if it has none the `*` groups apply. User agents match on their product token, case-insensitively, so `Googlebot/2.1` matches `User-agent: googlebot`. The longest matching pattern wins, and `Allow` wins a tie. `*` matches any run of characters and a trailing `$` anchors the end. An empty `Disallow` allows everything. `Sitemap` lines are read wherever they appear. A missing robots.txt (4xx) allows everything. Redirects are followed up to 5 hops for robots.txt and sitemap files.

## Limits of v1

- It fetches one URL at a time, with a 30 second limit per request and no delay between requests. It ignores `Crawl-delay`.
- It reads plain XML sitemaps only: not gzipped `.xml.gz` files, text sitemaps or RSS feeds. A sitemap index is followed one level down. Bodies over 50 MB are refused.
- It doesn't check or write `<lastmod>`, `<changefreq>`, `<priority>`, or image, video and news extensions. It doesn't check the 50,000 URL or 50 MB limits per file.
- It doesn't follow redirects for listed page URLs on purpose: a sitemap should list final URLs, so a redirect is reported.
- The crawler reads `<a href>`, `<area href>` and `<base href>` from the HTML it receives. It doesn't run JavaScript, read `rel="canonical"`, or skip `rel="nofollow"` links, and it counts only HTML pages as indexable.
- Crawled and listed URLs are compared after normalization but otherwise exactly, so `/blog` and `/blog/` are different pages, and so are different query strings.
- robots.txt paths are matched as written, without percent-encoding normalization.
- It reads sitemaps as UTF-8 whatever their XML declaration says.

## Development

```sh
go test -race ./...   # unit tests plus end-to-end tests
go vet ./...
go build ./...
```

The end-to-end tests in `cli_test.go` start a small HTTP server on an ephemeral `127.0.0.1` port (`fixture_server_test.go`), serve fixture sites from route tables, run the real command line against them with captured output and files in a temporary directory, and check the reports and exit codes. No test touches the public internet.

| File | What it holds |
|---|---|
| `url.go` | URL parsing, normalization and link resolution |
| `robots.go` | robots.txt parsing and RFC 9309 matching |
| `sitemap_xml.go` | Reading and writing sitemap XML |
| `html.go` | Link, `<base>` and robots meta scanning |
| `fetch.go`, `crawl.go` | HTTP fetching and the same-origin crawler |
| `check.go`, `report.go` | The check pipeline and its text and JSON reports |
| `cli.go`, `cmd/go-sitemap/main.go` | The command line |

## Related

This tool reports problems but doesn't fix them. If you'd rather have the SEO work done for you once it does, [Marketing Skills](https://marketing-skills.com) by Corey Haines includes SEO skills for agents. [Magister](https://magistermarketing.com/) is a marketing agent platform that gives AI agents marketing context and tools.

## Other Go primitives

Other small open-source tools in the same set of Go primitives:

- [go-analytics](https://github.com/coreyhaines31/go-analytics): a small self-hosted collector for pageviews and custom events
- [go-seo-crawler](https://github.com/coreyhaines31/go-seo-crawler): crawls a site and reports SEO problems
- [go-forms](https://github.com/coreyhaines31/go-forms): a single-binary endpoint that stores HTML form submissions
- [go-links](https://github.com/coreyhaines31/go-links): a short-link and UTM redirector with click reports
- [go-email-verifier](https://github.com/coreyhaines31/go-email-verifier): checks whether an email address can receive mail
- [go-structured-data](https://github.com/coreyhaines31/go-structured-data): checks a page's JSON-LD structured data
- [go-og-image](https://github.com/coreyhaines31/go-og-image): writes 1200x630 Open Graph PNG images
- [go-link-preview](https://github.com/coreyhaines31/go-link-preview): reads a page's title, description, and Open Graph and Twitter tags
- [go-uptime](https://github.com/coreyhaines31/go-uptime): checks a site's status, response time, and TLS certificate expiry
- [go-webhooks](https://github.com/coreyhaines31/go-webhooks): stores incoming webhooks and forwards them with retries
- [go-invoice](https://github.com/coreyhaines31/go-invoice): renders an invoice PDF from JSON
- [go-email-auth](https://github.com/coreyhaines31/go-email-auth): checks a domain's SPF, DMARC, and DKIM records
- [go-llms-txt](https://github.com/coreyhaines31/go-llms-txt): checks that a site's llms.txt exists and has the usual shape

## License

MIT. See [LICENSE](LICENSE).
