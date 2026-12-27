package sitemap

import (
	"reflect"
	"testing"
)

const sampleRobots = `# Example robots.txt
User-agent: *
Disallow: /admin/
Disallow: /search
Allow: /admin/help
Disallow: /*.pdf$

User-agent: Googlebot
User-agent: bingbot/2.0
Disallow: /private
Allow: /

Sitemap: https://example.com/sitemap.xml
Sitemap: https://example.com/news-sitemap.xml
Crawl-delay: 10
Noindex: /x
`

func expectAllowed(t *testing.T, r *Robots, agent, path string, want bool) {
	t.Helper()
	if got := r.Check(agent, path).Allowed; got != want {
		t.Errorf("Check(%q, %q).Allowed = %v, want %v", agent, path, got, want)
	}
}

func TestParseRobotsReadsGroupsRulesAndSitemaps(t *testing.T) {
	r := ParseRobots(sampleRobots)
	if len(r.Groups) != 2 {
		t.Fatalf("got %d groups, want 2", len(r.Groups))
	}
	if !reflect.DeepEqual(r.Groups[0].Agents, []string{"*"}) || len(r.Groups[0].Rules) != 4 {
		t.Errorf("first group = %+v", r.Groups[0])
	}
	if !reflect.DeepEqual(r.Groups[1].Agents, []string{"googlebot", "bingbot"}) {
		t.Errorf("second group agents = %v", r.Groups[1].Agents)
	}
	wantSitemaps := []string{"https://example.com/sitemap.xml", "https://example.com/news-sitemap.xml"}
	if !reflect.DeepEqual(r.Sitemaps, wantSitemaps) {
		t.Errorf("sitemaps = %v", r.Sitemaps)
	}
	// Crawl-delay is known and silent; Noindex is not part of the standard.
	if want := []string{"line 16: unknown field `noindex`, ignored"}; !reflect.DeepEqual(r.Warnings, want) {
		t.Errorf("warnings = %q, want %q", r.Warnings, want)
	}
}

func TestTheLongestMatchWinsAndAllowWinsATie(t *testing.T) {
	r := ParseRobots(sampleRobots)
	expectAllowed(t, r, "*", "/admin/users", false)
	expectAllowed(t, r, "*", "/admin/help", true)
	expectAllowed(t, r, "*", "/admin/helpdesk", true)
	expectAllowed(t, r, "*", "/search?q=x", false)
	expectAllowed(t, r, "*", "/searching", false)
	expectAllowed(t, r, "*", "/about", true)
	tie := ParseRobots("User-agent: *\nDisallow: /page\nAllow: /page\n")
	expectAllowed(t, tie, "*", "/page", true)
	v := r.Check("*", "/admin/users")
	if v.Rule == nil || *v.Rule != (Rule{Kind: Disallow, Pattern: "/admin/", Line: 3}) {
		t.Errorf("deciding rule = %+v", v.Rule)
	}
}

func TestWildcardsAndEndAnchors(t *testing.T) {
	r := ParseRobots(sampleRobots)
	expectAllowed(t, r, "*", "/files/report.pdf", false)
	expectAllowed(t, r, "*", "/files/report.pdf?download=1", true)
	cases := []struct {
		pattern, path string
		want          bool
	}{
		{"/*/edit", "/posts/12/edit", true},
		{"/a*b*c", "/aXXbYYc/more", true},
		{"/a*b*c", "/aXXbYY", false},
		{"/exact$", "/exact", true},
		{"/exact$", "/exact/", false},
		{"*", "/anything", true},
		{"/*$", "/", true},
		{"/a*", "/b", false},
	}
	for _, c := range cases {
		if got := PatternMatches(c.pattern, c.path); got != c.want {
			t.Errorf("PatternMatches(%q, %q) = %v, want %v", c.pattern, c.path, got, c.want)
		}
	}
}

func TestANamedAgentUsesItsOwnGroupAndIgnoresTheStarGroup(t *testing.T) {
	r := ParseRobots(sampleRobots)
	expectAllowed(t, r, "Googlebot", "/admin/users", true)
	expectAllowed(t, r, "googlebot", "/private/notes", false)
	expectAllowed(t, r, "Bingbot", "/private", false)
	if got := r.RulesFor("Googlebot/2.1").Matched; got != "googlebot" {
		t.Errorf("RulesFor(Googlebot/2.1).Matched = %q", got)
	}
	// An agent with no group of its own falls back to "*".
	if got := r.RulesFor("DuckDuckBot").Matched; got != "*" {
		t.Errorf("RulesFor(DuckDuckBot).Matched = %q", got)
	}
	expectAllowed(t, r, "DuckDuckBot", "/admin/users", false)
}

func TestGroupsForTheSameAgentMergeAndAnAgentWithNoGroupMayCrawlEverything(t *testing.T) {
	r := ParseRobots("User-agent: a\nDisallow: /x\n\nUser-agent: b\nDisallow: /y\n\nUser-agent: a\nDisallow: /z\n")
	expectAllowed(t, r, "a", "/x", false)
	expectAllowed(t, r, "a", "/z", false)
	expectAllowed(t, r, "a", "/y", true)
	expectAllowed(t, r, "c", "/x", true)
	if got := r.RulesFor("c").Matched; got != "" {
		t.Errorf("RulesFor(c).Matched = %q, want empty", got)
	}
}

func TestRobotsEdgeCases(t *testing.T) {
	// Empty disallow, rules before a group, a missing colon, a BOM and robots.txt itself.
	r := ParseRobots("\ufeffDisallow: /early\nUser-agent: *\nDisallow:\njunk line\n")
	expectAllowed(t, r, "*", "/anything", true)
	expectAllowed(t, r, "*", "/early", true)
	want := []string{"line 1: `disallow` before any user-agent, ignored", "line 4: no `field: value`, ignored"}
	if !reflect.DeepEqual(r.Warnings, want) {
		t.Errorf("warnings = %q, want %q", r.Warnings, want)
	}
	all := RobotsDisallowAll()
	expectAllowed(t, all, "*", "/", false)
	expectAllowed(t, all, "Googlebot", "/x", false)
	expectAllowed(t, all, "*", "/robots.txt", true)
	expectAllowed(t, RobotsAllowAll(), "*", "/admin", true)
}

func TestCRLFLineEndingsAndCommentsAfterValues(t *testing.T) {
	r := ParseRobots("User-agent: *\r\nDisallow: /tmp # scratch\r\nSitemap: https://example.com/s.xml\r\n")
	expectAllowed(t, r, "*", "/tmp/a", false)
	if want := []string{"https://example.com/s.xml"}; !reflect.DeepEqual(r.Sitemaps, want) {
		t.Errorf("sitemaps = %v", r.Sitemaps)
	}
}
