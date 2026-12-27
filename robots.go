package sitemap

import (
	"fmt"
	"strings"
)

// RuleKind says whether a rule allows or disallows.
type RuleKind int

const (
	Allow RuleKind = iota
	Disallow
)

func (k RuleKind) String() string {
	if k == Allow {
		return "Allow"
	}
	return "Disallow"
}

// Rule is one Allow or Disallow line.
type Rule struct {
	Kind    RuleKind
	Pattern string
	// Line is the 1-based line number in robots.txt, or 0 for a rule this tool made up, as
	// when robots.txt can't be fetched.
	Line int
}

// Group is one group of User-agent lines and the rules that apply to them.
type Group struct {
	Agents []string
	Rules  []Rule
}

// Robots is a parsed robots.txt.
type Robots struct {
	Groups []Group
	// Sitemaps are the Sitemap: URLs, in file order.
	Sitemaps []string
	// Warnings are the lines that were ignored, with the reason.
	Warnings []string
}

// AgentRules are the rules that apply to one user agent.
type AgentRules struct {
	// Matched is the group name that matched, such as "googlebot" or "*", or empty when no
	// group did.
	Matched string
	Rules   []Rule
}

// Verdict says whether one path may be crawled, and the rule that decided it.
type Verdict struct {
	Allowed bool
	// Rule is the deciding rule, or nil when no rule matched.
	Rule *Rule
}

// AgentToken is the product token of a user agent, lowercased: "Googlebot/2.1" becomes
// "googlebot".
func AgentToken(agent string) string {
	t := strings.TrimSpace(agent)
	if t == "*" {
		return "*"
	}
	var out strings.Builder
	for i := 0; i < len(t); i++ {
		b := t[i]
		if !isASCIIAlpha(b) && b != '-' && b != '_' {
			break
		}
		out.WriteByte(lowerASCII(b))
	}
	return out.String()
}

func lowerASCII(b byte) byte {
	if b >= 'A' && b <= 'Z' {
		return b + 'a' - 'A'
	}
	return b
}

// RobotsAllowAll is a robots.txt that allows everything, as when the file is missing (a 4xx
// answer).
func RobotsAllowAll() *Robots {
	return &Robots{Sitemaps: []string{}, Warnings: []string{}}
}

// RobotsDisallowAll is a robots.txt that blocks everything, as when it can't be fetched (a 5xx
// answer or a network error). RFC 9309 section 2.3.1.4 tells crawlers to assume this.
func RobotsDisallowAll() *Robots {
	r := RobotsAllowAll()
	r.Groups = []Group{{Agents: []string{"*"}, Rules: []Rule{{Kind: Disallow, Pattern: "/", Line: 0}}}}
	return r
}

// splitLines splits text on "\n", dropping a "\r" before it and the empty line after a final
// newline.
func splitLines(text string) []string {
	text = strings.TrimSuffix(text, "\n")
	if text == "" {
		return nil
	}
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSuffix(l, "\r")
	}
	return lines
}

// ParseRobots parses robots.txt text. It never fails: lines it can't use become warnings.
func ParseRobots(text string) *Robots {
	robots := RobotsAllowAll()
	var agents []string
	var rules []Rule
	// True once the current group has a rule, so the next User-agent line starts a new group.
	inRules := false
	for i, raw := range splitLines(text) {
		n := i + 1
		line := raw
		if at := strings.IndexByte(line, '#'); at >= 0 {
			line = line[:at]
		}
		line = strings.TrimSpace(line)
		// A UTF-8 byte order mark may start the file.
		if n == 1 && strings.HasPrefix(line, "\ufeff") {
			line = strings.TrimSpace(line[len("\ufeff"):])
		}
		if line == "" {
			continue
		}
		colon := strings.IndexByte(line, ':')
		if colon < 0 {
			robots.Warnings = append(robots.Warnings, fmt.Sprintf("line %d: no `field: value`, ignored", n))
			continue
		}
		field := strings.ToLower(strings.TrimSpace(line[:colon]))
		value := strings.TrimSpace(line[colon+1:])
		switch field {
		case "user-agent":
			if inRules {
				robots.Groups = append(robots.Groups, Group{Agents: agents, Rules: rules})
				agents, rules, inRules = nil, nil, false
			}
			if token := AgentToken(value); token == "" {
				robots.Warnings = append(robots.Warnings, fmt.Sprintf("line %d: empty user-agent, ignored", n))
			} else {
				agents = append(agents, token)
			}
		case "allow", "disallow":
			if len(agents) == 0 {
				robots.Warnings = append(robots.Warnings, fmt.Sprintf("line %d: `%s` before any user-agent, ignored", n, field))
				continue
			}
			inRules = true
			// An empty pattern matches nothing (RFC 9309 section 2.2.2).
			if value == "" {
				continue
			}
			kind := Disallow
			if field == "allow" {
				kind = Allow
			}
			rules = append(rules, Rule{Kind: kind, Pattern: value, Line: n})
		case "sitemap":
			if value == "" {
				robots.Warnings = append(robots.Warnings, fmt.Sprintf("line %d: empty sitemap, ignored", n))
			} else {
				robots.Sitemaps = append(robots.Sitemaps, value)
			}
		case "crawl-delay", "host", "clean-param":
			// Nonstandard but common; they don't change what is allowed.
		default:
			robots.Warnings = append(robots.Warnings, fmt.Sprintf("line %d: unknown field `%s`, ignored", n, field))
		}
	}
	if len(agents) > 0 {
		robots.Groups = append(robots.Groups, Group{Agents: agents, Rules: rules})
	}
	return robots
}

// RulesFor is the rules for agent: every group naming its product token, merged, or else every
// "*" group. An agent no group names, with no "*" group, has no rules and may crawl everything.
func (r *Robots) RulesFor(agent string) AgentRules {
	token := AgentToken(agent)
	found := r.collectRules(token)
	if found.Matched != "" || token == "*" {
		return found
	}
	return r.collectRules("*")
}

func (r *Robots) collectRules(token string) AgentRules {
	out := AgentRules{Rules: []Rule{}}
	for _, g := range r.Groups {
		for _, a := range g.Agents {
			if a == token {
				out.Matched = token
				out.Rules = append(out.Rules, g.Rules...)
				break
			}
		}
	}
	return out
}

// Check reports whether agent may crawl path (the URL path with its query, starting with "/").
// The longest matching pattern wins, and Allow wins a tie.
func (r *Robots) Check(agent, path string) Verdict {
	if path == "/robots.txt" {
		return Verdict{Allowed: true}
	}
	var best *Rule
	for _, rule := range r.RulesFor(agent).Rules {
		if !PatternMatches(rule.Pattern, path) {
			continue
		}
		if best == nil || len(rule.Pattern) > len(best.Pattern) ||
			(len(rule.Pattern) == len(best.Pattern) && rule.Kind == Allow && best.Kind == Disallow) {
			chosen := rule
			best = &chosen
		}
	}
	if best == nil {
		return Verdict{Allowed: true}
	}
	return Verdict{Allowed: best.Kind == Allow, Rule: best}
}

// PatternMatches reports whether robots.txt pattern matches the start of path. "*" matches
// any run of bytes and a final "$" anchors the end.
func PatternMatches(pattern, path string) bool {
	anchored := strings.HasSuffix(pattern, "$")
	pat := strings.TrimSuffix(pattern, "$")
	// Classic wildcard matching with one backtrack point for the last "*".
	p, s := 0, 0
	star, starS := -1, 0
	for {
		if p == len(pat) && (!anchored || s == len(path)) {
			return true
		}
		if p < len(pat) && pat[p] == '*' {
			star, starS = p, s
			p++
			continue
		}
		if p < len(pat) && s < len(path) && pat[p] == path[s] {
			p++
			s++
			continue
		}
		if star < 0 || starS >= len(path) {
			return false
		}
		starS++
		s = starS
		p = star + 1
	}
}
