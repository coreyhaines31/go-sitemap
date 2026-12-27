package sitemap

import (
	"strconv"
	"strings"
)

// URL is an absolute http or https URL. Host is lowercase, Port is explicit (80 or 443 when
// the text left it out) and Path starts with "/" and keeps the query but never the fragment.
type URL struct {
	Scheme string
	Host   string
	Port   int
	Path   string
}

func defaultPort(scheme string) int {
	if scheme == "https" {
		return 443
	}
	return 80
}

// Origin is "scheme://host[:port]", leaving out the scheme's default port.
func (u URL) Origin() string {
	if u.Port == defaultPort(u.Scheme) {
		return u.Scheme + "://" + u.Host
	}
	return u.Scheme + "://" + u.Host + ":" + strconv.Itoa(u.Port)
}

// String is the normalized text of u, which two equal URLs share.
func (u URL) String() string {
	return u.Origin() + u.Path
}

// PathOnly is the path without its query, such as "/blog/" for "/blog/?page=2".
func (u URL) PathOnly() string {
	if at := strings.IndexByte(u.Path, '?'); at >= 0 {
		return u.Path[:at]
	}
	return u.Path
}

// SameOrigin reports whether a and b share scheme, host and port.
func SameOrigin(a, b URL) bool {
	return a.Scheme == b.Scheme && a.Host == b.Host && a.Port == b.Port
}

func stripFragment(s string) string {
	if at := strings.IndexByte(s, '#'); at >= 0 {
		return s[:at]
	}
	return s
}

// ParseURL parses an absolute http:// or https:// URL. It reports false for anything else,
// including URLs with userinfo and out-of-range ports.
func ParseURL(text string) (URL, bool) {
	t := stripFragment(strings.TrimSpace(text))
	sep := strings.Index(t, "://")
	if sep < 0 {
		return URL{}, false
	}
	scheme := strings.ToLower(t[:sep])
	if scheme != "http" && scheme != "https" {
		return URL{}, false
	}
	rest := t[sep+3:]
	end := strings.IndexAny(rest, "/?#")
	if end < 0 {
		end = len(rest)
	}
	authority, tail := rest[:end], rest[end:]
	// Userinfo (user@host) is refused: sitemap and crawl URLs never need it.
	if authority == "" || strings.Contains(authority, "@") {
		return URL{}, false
	}
	host, portText := authority, ""
	if strings.HasPrefix(authority, "[") {
		// An IPv6 literal such as [::1]:8080.
		close := strings.IndexByte(authority, ']')
		if close < 0 {
			return URL{}, false
		}
		host, portText = authority[:close+1], authority[close+1:]
		if portText != "" && !strings.HasPrefix(portText, ":") {
			return URL{}, false
		}
		portText = strings.TrimPrefix(portText, ":")
	} else if colon := strings.LastIndexByte(authority, ':'); colon >= 0 {
		host, portText = authority[:colon], authority[colon+1:]
	}
	port := defaultPort(scheme)
	if portText != "" {
		n, err := strconv.ParseUint(portText, 10, 64)
		if err != nil || n == 0 || n > 65535 {
			return URL{}, false
		}
		port = int(n)
	}
	if host == "" {
		return URL{}, false
	}
	path := tail
	if path == "" {
		path = "/"
	} else if strings.HasPrefix(path, "?") {
		path = "/" + path
	}
	return URL{Scheme: scheme, Host: strings.ToLower(host), Port: port, Path: removeDotSegments(path)}, true
}

// removeDotSegments resolves "." and ".." segments in the path part of path (RFC 3986
// section 5.2.4), keeping the query untouched.
func removeDotSegments(path string) string {
	only, query := path, ""
	if at := strings.IndexByte(path, '?'); at >= 0 {
		only, query = path[:at], path[at:]
	}
	if !strings.Contains(only, "/.") {
		return path
	}
	parts := strings.Split(only, "/")
	last := len(parts) - 1
	var out []string
	for i, seg := range parts {
		if i == 0 {
			continue
		}
		switch seg {
		case ".":
			if i == last {
				out = append(out, "")
			}
		case "..":
			if len(out) > 0 {
				out = out[:len(out)-1]
			}
			if i == last {
				out = append(out, "")
			}
		default:
			out = append(out, seg)
		}
	}
	return "/" + strings.Join(out, "/") + query
}

func isASCIIAlpha(b byte) bool { return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') }
func isASCIIDigit(b byte) bool { return b >= '0' && b <= '9' }

// hasScheme reports whether href starts with a URI scheme such as "mailto:" or "https:".
func hasScheme(href string) bool {
	for i := 0; i < len(href); i++ {
		b := href[i]
		if b == ':' {
			return i > 0
		}
		ok := isASCIIAlpha(b) || (i > 0 && (isASCIIDigit(b) || b == '+' || b == '-' || b == '.'))
		if !ok {
			return false
		}
	}
	return false
}

// Resolve resolves a link found on page base to an absolute URL. It reports false for links
// that are not http(s), such as "mailto:" or "javascript:".
func Resolve(base URL, href string) (URL, bool) {
	h := stripFragment(strings.TrimSpace(href))
	switch {
	case hasScheme(h):
		return ParseURL(h)
	case strings.HasPrefix(h, "//"):
		return ParseURL(base.Scheme + ":" + h)
	case h == "":
		return base, true
	}
	var path string
	switch {
	case strings.HasPrefix(h, "/"):
		path = h
	case strings.HasPrefix(h, "?"):
		path = base.PathOnly() + h
	default:
		dir := base.PathOnly()
		path = dir[:strings.LastIndexByte(dir, '/')+1] + h
	}
	return ParseURL(base.Origin() + path)
}
