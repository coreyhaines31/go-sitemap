package sitemap

import (
	"html"
	"strings"
)

// PageInfo is what the crawler needs from one HTML page.
type PageInfo struct {
	// Links is the href of every <a> and <area>, in document order, before resolving.
	Links []string
	// Base is the href of the first <base>, or empty when there is none.
	Base    string
	HasBase bool
	// NoIndex is true when a <meta name="robots"> (or "googlebot") says noindex or none.
	NoIndex bool
}

type attr struct {
	name, value string
}

func isHTMLSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == 0x0c
}

func isASCIIAlnum(b byte) bool { return isASCIIAlpha(b) || isASCIIDigit(b) }

// findFold is where the next needle (ASCII, compared case-insensitively) starts at or after
// from, or len(s) if there is none.
func findFold(s, needle string, from int) int {
	if from > len(s) {
		return len(s)
	}
	n := len(needle)
	for i := from; i+n <= len(s); i++ {
		if strings.EqualFold(s[i:i+n], needle) {
			return i
		}
	}
	return len(s)
}

// readAttrs reads the attributes of a tag whose name ends at start, and returns them and the
// index just past the closing ">".
func readAttrs(s string, start int) ([]attr, int) {
	var attrs []attr
	i, n := start, len(s)
	for {
		for i < n && (isHTMLSpace(s[i]) || s[i] == '/') {
			i++
		}
		if i >= n {
			return attrs, n
		}
		if s[i] == '>' {
			return attrs, i + 1
		}
		nameStart := i
		for i < n && !isHTMLSpace(s[i]) && s[i] != '=' && s[i] != '>' && s[i] != '/' {
			i++
		}
		name := strings.ToLower(s[nameStart:i])
		for i < n && isHTMLSpace(s[i]) {
			i++
		}
		value := ""
		if i < n && s[i] == '=' {
			i++
			for i < n && isHTMLSpace(s[i]) {
				i++
			}
			if i < n && (s[i] == '"' || s[i] == '\'') {
				q := s[i]
				i++
				vStart := i
				for i < n && s[i] != q {
					i++
				}
				value = s[vStart:i]
				if i < n {
					i++
				}
			} else {
				vStart := i
				for i < n && !isHTMLSpace(s[i]) && s[i] != '>' {
					i++
				}
				value = s[vStart:i]
			}
		}
		attrs = append(attrs, attr{name: name, value: html.UnescapeString(value)})
	}
}

func attrValue(attrs []attr, name string) (string, bool) {
	for _, a := range attrs {
		if a.name == name {
			return a.value, true
		}
	}
	return "", false
}

// RobotsDirectiveNoIndex reports whether a robots meta or X-Robots-Tag value forbids indexing.
func RobotsDirectiveNoIndex(value string) bool {
	for _, part := range strings.Split(strings.ToLower(value), ",") {
		d := strings.TrimSpace(part)
		// "X-Robots-Tag: googlebot: noindex" names an agent first; any agent counts here.
		if at := strings.LastIndexByte(d, ':'); at >= 0 {
			d = strings.TrimSpace(d[at+1:])
		}
		if d == "noindex" || d == "none" {
			return true
		}
	}
	return false
}

// ScanHTML scans text for links, <base> and robots meta tags. Comments and <script> and
// <style> bodies are skipped. It is a tag scanner, not a full HTML parser.
func ScanHTML(text string) PageInfo {
	info := PageInfo{Links: []string{}}
	n := len(text)
	i := 0
	for i < n {
		lt := strings.IndexByte(text[i:], '<')
		if lt < 0 {
			break
		}
		lt += i
		if lt+1 >= n {
			break
		}
		if strings.HasPrefix(text[lt:], "<!--") {
			end := findFold(text, "-->", lt+4)
			i = min(end+3, n)
			continue
		}
		j := lt + 1
		for j < n && isASCIIAlnum(text[j]) {
			j++
		}
		if j == lt+1 {
			// "</a>", "<!DOCTYPE>", "<?xml?>" or a stray "<".
			i = lt + 1
			continue
		}
		tag := strings.ToLower(text[lt+1 : j])
		attrs, after := readAttrs(text, j)
		i = after
		switch tag {
		case "a", "area":
			if h, ok := attrValue(attrs, "href"); ok {
				info.Links = append(info.Links, h)
			}
		case "base":
			if !info.HasBase {
				if h, ok := attrValue(attrs, "href"); ok {
					info.Base, info.HasBase = h, true
				}
			}
		case "meta":
			who, _ := attrValue(attrs, "name")
			who = strings.ToLower(who)
			if who == "robots" || who == "googlebot" {
				if content, _ := attrValue(attrs, "content"); RobotsDirectiveNoIndex(content) {
					info.NoIndex = true
				}
			}
		case "script", "style":
			i = findFold(text, "</"+tag, i)
		}
	}
	return info
}
