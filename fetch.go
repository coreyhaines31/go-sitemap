package sitemap

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// UserAgent is the User-Agent header this tool sends. The robots.txt group it obeys is chosen
// separately with --agent.
const UserAgent = "go-sitemap/0.1 (+https://github.com/coreyhaines31/go-sitemap)"

// MaxBodyBytes is the largest body read. The sitemap protocol caps a file at 50 MB
// uncompressed.
const MaxBodyBytes = 52_428_800

// MaxRedirects is how many redirects are followed for robots.txt and sitemap files.
const MaxRedirects = 5

// RequestTimeout limits each request, from connecting to reading the whole body.
const RequestTimeout = 30 * time.Second

// Page is the answer to one GET. Status is 0 when no response arrived; Error says why.
type Page struct {
	URL         string
	Status      int
	Error       string
	ContentType string
	Location    string
	XRobotsTag  string
	Body        string
}

// OK reports whether the page answered 2xx.
func (p *Page) OK() bool { return p.Status >= 200 && p.Status <= 299 }

// IsRedirect reports whether the page answered 3xx.
func (p *Page) IsRedirect() bool { return p.Status >= 300 && p.Status <= 399 }

// IsHTML reports whether the page says it is HTML or XHTML.
func (p *Page) IsHTML() bool {
	ct := strings.ToLower(p.ContentType)
	return strings.Contains(ct, "text/html") || strings.Contains(ct, "application/xhtml")
}

// Outcome is the status as report text: "HTTP 404", or the network error.
func (p *Page) Outcome() string {
	if p.Status == 0 {
		return p.Error
	}
	return "HTTP " + strconv.Itoa(p.Status)
}

// Fetcher makes one GET at a time and reduces each answer to what the checks need.
type Fetcher struct {
	direct, following *http.Client
}

// NewFetcher returns a Fetcher. Cleartext http:// and private addresses are allowed, so the
// tool can check a local or staging site as well as a public one.
func NewFetcher() *Fetcher {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	return &Fetcher{
		direct: &http.Client{
			Transport: transport,
			Timeout:   RequestTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		following: &http.Client{
			Transport: transport,
			Timeout:   RequestTimeout,
			CheckRedirect: func(_ *http.Request, via []*http.Request) error {
				if len(via) > MaxRedirects {
					return fmt.Errorf("more than %d redirects", MaxRedirects)
				}
				return nil
			},
		},
	}
}

// Fetch GETs rawURL without following redirects, so a redirecting page shows up as one.
// Network failures come back as a Page with status 0, so one bad URL never stops a run.
func (f *Fetcher) Fetch(rawURL string) *Page {
	return fetchWith(f.direct, rawURL)
}

// FetchFollowing GETs rawURL, following up to MaxRedirects redirects, as RFC 9309 asks for
// robots.txt. It is used for robots.txt and sitemap files.
func (f *Fetcher) FetchFollowing(rawURL string) *Page {
	return fetchWith(f.following, rawURL)
}

func fetchWith(client *http.Client, rawURL string) *Page {
	page := &Page{URL: rawURL}
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		page.Error = "bad request: " + err.Error()
		return page
	}
	req.Header.Set("User-Agent", UserAgent)
	resp, err := client.Do(req)
	if err != nil {
		page.Error = describeError(err)
		return page
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxBodyBytes+1))
	if err != nil {
		page.Error = "reading the body: " + describeError(err)
		return page
	}
	if len(body) > MaxBodyBytes {
		page.Error = fmt.Sprintf("body is larger than %d bytes", MaxBodyBytes)
		return page
	}
	page.Status = resp.StatusCode
	page.ContentType = resp.Header.Get("Content-Type")
	page.Location = resp.Header.Get("Location")
	page.XRobotsTag = strings.Join(resp.Header.Values("X-Robots-Tag"), ", ")
	page.Body = strings.ToValidUTF8(string(body), "�")
	return page
}

// describeError drops the `Get "URL": ` prefix net/http puts on errors, since reports already
// name the URL.
func describeError(err error) string {
	var ue *url.Error
	if errors.As(err, &ue) {
		if ue.Timeout() {
			return "timed out after " + RequestTimeout.String()
		}
		return ue.Err.Error()
	}
	return err.Error()
}
