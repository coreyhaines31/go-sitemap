package sitemap

import (
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
)

// fixtureRoute is one canned answer for a request target such as "/a?b".
type fixtureRoute struct {
	status      int
	contentType string
	// header is one extra header line written as "Name: value", or empty.
	header string
	body   string
}

// fixtureSite is the routes a fixture site answers. Unknown targets answer 404. In bodies and
// headers, {{base}} becomes the server's base URL, such as http://127.0.0.1:41234.
type fixtureSite map[string]fixtureRoute

func (s fixtureSite) add(path string, status int, contentType, body string) {
	s[path] = fixtureRoute{status: status, contentType: contentType, body: body}
}

// addWith is like add, with one extra header written as "Name: value".
func (s fixtureSite) addWith(path string, status int, contentType, header, body string) {
	s[path] = fixtureRoute{status: status, contentType: contentType, header: header, body: body}
}

func (s fixtureSite) html(path, body string) {
	s.add(path, http.StatusOK, "text/html; charset=utf-8", body)
}

func (s fixtureSite) xml(path, body string) {
	s.add(path, http.StatusOK, "application/xml", body)
}

// startFixture serves site on an ephemeral 127.0.0.1 port until the test ends, and returns its
// base URL. Nothing in the tests touches the public internet.
func startFixture(t *testing.T, site fixtureSite) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	base := "http://" + ln.Addr().String()
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		route, ok := site[r.URL.RequestURI()]
		if !ok {
			w.Header().Set("Content-Type", "text/plain")
			w.WriteHeader(http.StatusNotFound)
			io.WriteString(w, "not found")
			return
		}
		w.Header().Set("Content-Type", route.contentType)
		if route.header != "" {
			name, value, _ := strings.Cut(route.header, ":")
			w.Header().Set(strings.TrimSpace(name), strings.ReplaceAll(strings.TrimSpace(value), "{{base}}", base))
		}
		w.WriteHeader(route.status)
		io.WriteString(w, strings.ReplaceAll(route.body, "{{base}}", base))
	})}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	return base
}

func TestFixtureServerAnswersOverARealSocket(t *testing.T) {
	site := fixtureSite{}
	site.add("/hello", http.StatusOK, "text/plain", "hi from {{base}}")
	base := startFixture(t, site)

	resp, err := http.Get(base + "/hello")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if got, want := string(body), "hi from "+base; resp.StatusCode != 200 || got != want {
		t.Fatalf("got %d %q, want 200 %q", resp.StatusCode, got, want)
	}

	missing, err := http.Get(base + "/nope")
	if err != nil {
		t.Fatal(err)
	}
	missing.Body.Close()
	if missing.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown route answered %d, want 404", missing.StatusCode)
	}
}
