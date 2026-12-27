package sitemap

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Version is the go-sitemap version.
const Version = "0.1.0"

// Usage is the --help text.
const Usage = `go-sitemap checks robots.txt and sitemap.xml, and generates sitemaps.

Usage:
  go-sitemap check SITE [--agent UA] [--sitemap URL]... [--crawl] [--limit N] [--max-urls N] [--json]
  go-sitemap robots SITE [--agent UA] [--path PATH]... [--json]
  go-sitemap generate (--urls FILE | --crawl URL) [--limit N] [--agent UA] [--output FILE]

Commands:
  check     Read robots.txt and the sitemaps it names (or /sitemap.xml), follow a sitemap
            index one level down, and fetch every listed URL. Flags URLs that fail, redirect,
            are blocked by robots.txt, are noindex, or are on another host. With --crawl,
            also crawls the site and flags pages missing from the sitemap.
  robots    Show the robots.txt rules for a user agent, and whether each --path is blocked.
  generate  Write a sitemap.xml from a list of URLs (one per line, # for comments, - for
            stdin) or by crawling same-host pages from a start URL.

Options:
  --agent UA      robots.txt user agent to obey (default *)
  --sitemap URL   sitemap to check instead of the ones robots.txt names (repeatable)
  --crawl         check: also crawl the site; generate: crawl from this URL
  --limit N       most pages to fetch while crawling (default 100)
  --max-urls N    most sitemap URLs to fetch in check (default 1000)
  --path PATH     path to test against robots.txt (repeatable)
  --urls FILE     generate: read URLs from FILE (- for stdin)
  --output FILE   generate: write the sitemap to FILE instead of stdout
  --json          print the report as JSON
  -h, --help      show this help
  --version       show the version

Exit status: 0 no problems, 1 problems found, 2 usage or input error.

`

// Exit statuses.
const (
	ExitOK       = 0
	ExitProblems = 1
	ExitUsage    = 2
)

type args struct {
	command, operand string
	agent            string
	sitemaps, paths  []string
	crawl            bool
	crawlURL         string
	urlsFile, output string
	limit, maxURLs   int
	json             bool
}

func parseCount(flag, value string) (int, error) {
	n, err := strconv.ParseUint(value, 10, 31)
	if err != nil {
		return 0, usageErrorf("%s needs a whole number, got `%s`", flag, value)
	}
	if n == 0 {
		return 0, usageErrorf("%s must be at least 1", flag)
	}
	return int(n), nil
}

func parseArgs(argv []string) (*args, error) {
	a := &args{agent: "*", limit: 100, maxURLs: 1000}
	for i := 0; i < len(argv); i++ {
		arg := argv[i]
		// "--flag=value" and "--flag value" both work.
		flag, inline, hasInline := arg, "", false
		if strings.HasPrefix(arg, "--") {
			if name, value, ok := strings.Cut(arg, "="); ok {
				flag, inline, hasInline = name, value, true
			}
		}
		takesValue := false
		switch flag {
		case "--agent", "--sitemap", "--path", "--limit", "--max-urls", "--urls", "--output":
			takesValue = true
		case "--crawl":
			takesValue = a.command == "generate"
		}
		value := ""
		if takesValue {
			switch {
			case hasInline:
				value = inline
			case i+1 < len(argv):
				i++
				value = argv[i]
			default:
				return nil, usageErrorf("%s needs a value", flag)
			}
		} else if hasInline {
			return nil, usageErrorf("%s takes no value", flag)
		}
		var err error
		switch {
		case flag == "--agent":
			if AgentToken(value) == "" {
				return nil, usageErrorf("--agent needs a product token such as Googlebot or *")
			}
			a.agent = value
		case flag == "--sitemap":
			a.sitemaps = append(a.sitemaps, value)
		case flag == "--path":
			a.paths = append(a.paths, value)
		case flag == "--limit":
			a.limit, err = parseCount(flag, value)
		case flag == "--max-urls":
			a.maxURLs, err = parseCount(flag, value)
		case flag == "--urls":
			a.urlsFile = value
		case flag == "--output":
			a.output = value
		case flag == "--crawl":
			a.crawl, a.crawlURL = true, value
		case flag == "--json":
			a.json = true
		case flag == "-h" || flag == "--help":
			a.command = "help"
			return a, nil
		case flag == "--version":
			a.command = "version"
			return a, nil
		case strings.HasPrefix(flag, "-") && flag != "-":
			return nil, usageErrorf("unknown option %s", flag)
		case a.command == "":
			a.command = flag
		case a.operand == "":
			a.operand = flag
		default:
			return nil, usageErrorf("unexpected argument `%s`", flag)
		}
		if err != nil {
			return nil, err
		}
	}
	return a, nil
}

// CLI runs the go-sitemap command line with its own streams and fetcher, so tests can capture
// what it prints.
type CLI struct {
	Stdin          io.Reader
	Stdout, Stderr io.Writer
	Fetcher        *Fetcher
}

// Run runs the command line argv (without the program name) on the process's standard streams
// and returns the exit status: 0 when nothing is wrong, 1 when the run found a problem, 2 for
// a usage error.
func Run(argv []string) int {
	c := &CLI{Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr, Fetcher: NewFetcher()}
	return c.Run(argv)
}

// Run runs the command line argv (without the program name) and returns the exit status.
func (c *CLI) Run(argv []string) int {
	code, err := c.run(argv)
	var ue *UsageError
	if errors.As(err, &ue) {
		fmt.Fprintf(c.Stderr, "go-sitemap: %s\nRun `go-sitemap --help` for usage.\n", ue.Detail)
		return ExitUsage
	}
	return code
}

func (c *CLI) out(text string) {
	if _, err := io.WriteString(c.Stdout, text); err != nil {
		fmt.Fprintf(c.Stderr, "go-sitemap: could not write the report (%v)\n", err)
	}
}

func (c *CLI) errf(format string, args ...any) {
	fmt.Fprintf(c.Stderr, format+"\n", args...)
}

func (c *CLI) run(argv []string) (int, error) {
	a, err := parseArgs(argv)
	if err != nil {
		return 0, err
	}
	switch a.command {
	case "":
		c.out(Usage)
		return ExitUsage, nil
	case "help":
		c.out(Usage)
		return ExitOK, nil
	case "version":
		c.out("go-sitemap " + Version + "\n")
		return ExitOK, nil
	case "check":
		return c.checkCommand(a)
	case "robots":
		return c.robotsCommand(a)
	case "generate":
		return c.generateCommand(a)
	}
	return 0, usageErrorf("unknown command `%s`; try check, robots or generate", a.command)
}

func needSite(a *args) (string, error) {
	if a.operand == "" {
		return "", usageErrorf("%s needs a site URL, such as https://example.com", a.command)
	}
	return a.operand, nil
}

func (c *CLI) checkCommand(a *args) (int, error) {
	site, err := needSite(a)
	if err != nil {
		return 0, err
	}
	report, err := c.Fetcher.RunCheck(CheckOptions{
		Site: site, Agent: a.agent, Sitemaps: a.sitemaps, Crawl: a.crawl, Limit: a.limit, MaxURLs: a.maxURLs,
	})
	if err != nil {
		return 0, err
	}
	if a.json {
		c.out(RenderJSON(report))
	} else {
		c.out(RenderText(report))
	}
	if len(report.Problems) > 0 {
		return ExitProblems, nil
	}
	return ExitOK, nil
}

// RobotsReport is what robots --json prints.
type RobotsReport struct {
	URL    string `json:"url"`
	Status string `json:"status"`
	Agent  string `json:"agent"`
	// Group is the group that applies, such as "googlebot" or "*"; empty when none does.
	Group    string        `json:"group"`
	Rules    []RuleOut     `json:"rules"`
	Sitemaps []string      `json:"sitemaps"`
	Warnings []string      `json:"warnings"`
	Paths    []PathVerdict `json:"paths"`
}

// RuleOut is one rule in a RobotsReport.
type RuleOut struct {
	// Kind is "allow" or "disallow".
	Kind    string `json:"kind"`
	Pattern string `json:"pattern"`
	Line    int    `json:"line"`
}

// PathVerdict is whether one --path may be crawled.
type PathVerdict struct {
	Path    string `json:"path"`
	Allowed bool   `json:"allowed"`
	// Rule is the deciding rule as "Disallow: /x (line 3)", empty when no rule matched.
	Rule string `json:"rule"`
}

func ruleText(r Rule) string {
	return r.Kind.String() + ": " + r.Pattern
}

func (c *CLI) robotsCommand(a *args) (int, error) {
	siteText, err := needSite(a)
	if err != nil {
		return 0, err
	}
	site, ok := ParseURL(siteText)
	if !ok {
		return 0, usageErrorf("not an absolute http(s) URL: %s", siteText)
	}
	rf := c.Fetcher.FetchRobots(site)
	set := rf.Robots.RulesFor(a.agent)
	report := RobotsReport{
		URL: rf.URL, Status: rf.Status, Agent: a.agent, Group: set.Matched, Rules: []RuleOut{},
		Sitemaps: rf.Robots.Sitemaps, Warnings: rf.Robots.Warnings, Paths: []PathVerdict{},
	}
	for _, r := range set.Rules {
		report.Rules = append(report.Rules, RuleOut{Kind: strings.ToLower(r.Kind.String()), Pattern: r.Pattern, Line: r.Line})
	}
	blocked := 0
	for _, raw := range a.paths {
		// Full URLs work too; only the path and query matter.
		path := raw
		if u, ok := ParseURL(raw); ok {
			path = u.Path
		} else if !strings.HasPrefix(raw, "/") {
			path = "/" + raw
		}
		v := rf.Robots.Check(a.agent, path)
		if !v.Allowed {
			blocked++
		}
		rule := ""
		if v.Rule != nil {
			if v.Rule.Line == 0 {
				rule = "robots.txt unreachable"
			} else {
				rule = fmt.Sprintf("%s (line %d)", ruleText(*v.Rule), v.Rule.Line)
			}
		}
		report.Paths = append(report.Paths, PathVerdict{Path: path, Allowed: v.Allowed, Rule: rule})
	}
	if a.json {
		c.out(renderJSON(report))
	} else {
		c.out(renderRobotsText(report, rf, set))
	}
	if rf.Status == "unreachable" || blocked > 0 {
		return ExitProblems, nil
	}
	return ExitOK, nil
}

func renderRobotsText(report RobotsReport, rf RobotsFetch, set AgentRules) string {
	var b strings.Builder
	fmt.Fprintf(&b, "robots.txt %s: %s", report.URL, report.Status)
	if rf.Status == "unreachable" {
		fmt.Fprintf(&b, " (%s; everything is blocked)", rf.Error)
	}
	b.WriteString("\n")
	group := report.Group
	if group == "" {
		group = "none (everything allowed)"
	}
	fmt.Fprintf(&b, "user agent %s, group: %s\n", report.Agent, group)
	if len(set.Rules) > 0 {
		b.WriteString("\nRules\n")
		for _, r := range set.Rules {
			if r.Line > 0 {
				fmt.Fprintf(&b, "  line %d: %s\n", r.Line, ruleText(r))
			}
		}
	}
	if len(report.Sitemaps) > 0 {
		b.WriteString("\nSitemaps\n")
		for _, s := range report.Sitemaps {
			fmt.Fprintf(&b, "  %s\n", s)
		}
	}
	if len(report.Warnings) > 0 {
		b.WriteString("\nIgnored lines\n")
		for _, w := range report.Warnings {
			fmt.Fprintf(&b, "  %s\n", w)
		}
	}
	if len(report.Paths) > 0 {
		b.WriteString("\nPaths\n")
		for _, p := range report.Paths {
			word := "allowed"
			if !p.Allowed {
				word = "BLOCKED"
			}
			why := ""
			if p.Rule != "" {
				why = "  " + p.Rule
			}
			fmt.Fprintf(&b, "  %s%s%s\n", padEnd(word, 9), p.Path, why)
		}
	}
	return b.String()
}

func (c *CLI) generateCommand(a *args) (int, error) {
	if a.operand != "" {
		return 0, usageErrorf("generate takes --urls FILE or --crawl URL, not `%s`", a.operand)
	}
	if (a.urlsFile == "") == (a.crawlURL == "") {
		return 0, usageErrorf("generate needs exactly one of --urls FILE or --crawl URL")
	}
	urls := []string{}
	problems := 0
	if a.urlsFile != "" {
		text, err := c.readInput(a.urlsFile)
		if err != nil {
			return 0, err
		}
		seen := map[string]bool{}
		for i, raw := range splitLines(text) {
			line := strings.TrimSpace(raw)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			u, ok := ParseURL(line)
			if !ok {
				c.errf("line %d: not an absolute http(s) URL, skipped: %s", i+1, line)
				problems++
				continue
			}
			if !seen[u.String()] {
				seen[u.String()] = true
				urls = append(urls, u.String())
			}
		}
	} else {
		start, ok := ParseURL(a.crawlURL)
		if !ok {
			return 0, usageErrorf("not an absolute http(s) URL: %s", a.crawlURL)
		}
		rf := c.Fetcher.FetchRobots(start)
		if rf.Status == "unreachable" {
			c.errf("robots.txt %s is unreachable (%s), so nothing may be crawled", rf.URL, rf.Error)
			return ExitProblems, nil
		}
		result := c.Fetcher.Crawl(start, rf.Robots, a.agent, a.limit)
		for _, p := range result.Pages {
			if p.Indexable {
				urls = append(urls, p.URL)
			} else if p.Status == 0 || p.Status >= 400 {
				answer := "no response"
				if p.Status != 0 {
					answer = "HTTP " + strconv.Itoa(p.Status)
				}
				c.errf("broken link: %s answered %s (linked from %s)", p.URL, answer, p.FoundOn)
				problems++
			}
		}
		if result.Truncated {
			c.errf("stopped at --limit %d pages; the sitemap may be incomplete", a.limit)
		}
		if len(result.Blocked) > 0 {
			c.errf("skipped %s blocked by robots.txt for %s", plural(len(result.Blocked), "URL", "URLs"), a.agent)
		}
	}
	xmlText := RenderSitemap(urls)
	if a.output == "" {
		c.out(xmlText)
	} else {
		if err := os.WriteFile(a.output, []byte(xmlText), 0o644); err != nil {
			return 0, usageErrorf("could not write %s: %v", a.output, err)
		}
		c.errf("wrote %d URLs to %s", len(urls), a.output)
	}
	if problems > 0 {
		return ExitProblems, nil
	}
	return ExitOK, nil
}

// readInput reads path, or stdin for "-".
func (c *CLI) readInput(path string) (string, error) {
	var data []byte
	var err error
	if path == "-" {
		data, err = io.ReadAll(c.Stdin)
	} else {
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return "", usageErrorf("could not read %s", path)
	}
	if !utf8.Valid(data) {
		return "", usageErrorf("%s is not UTF-8 text", path)
	}
	return string(data), nil
}
