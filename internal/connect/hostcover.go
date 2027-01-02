package connect

import (
	"path/filepath"
	"strings"
)

// HostCover is the names that a `Match host <patterns> exec <command>` line of
// the ssh config covers. ssh applies that line's block to a name it matches
// when the command succeeds, and the per-name probe runs the command (`step ssh
// check-host` at a site with many Hosts, 0.2 s and 60 ms of CPU) only to see
// the block apply. For a covered name Resolve assumes the block applies and
// reaches the Host by name. It differs from the probe for a Host whose command
// fails: the probe would see no block and use the Host's Address, and a run
// that asks for the probe (--probe) still does (ADR 0020).
//
// A line counts only when its criteria are exactly one host and at least one
// exec, so that nothing else on the line (a user, a canonical pass, a negation)
// is a condition that hh has not read. A name counts only when it is a
// dotted name, because CanonicalizeHostname changes a short one before ssh
// matches host.
type HostCover struct {
	lists []string // the pattern list of each covering line
}

// NewHostCover reads the ssh config files, and what they Include. It is nil,
// which covers nothing, when ssh might read something else than these files
// (-F, or an -o that changes blocks) or when a file or an Include cannot be read
// with certainty.
func NewHostCover(files, passthrough []string) *HostCover {
	if !passthroughKeepsConfig(passthrough) {
		return nil
	}
	c := &HostCover{}
	for _, f := range files {
		ok := walkConfig(f, filepath.Dir(f), 0, func(key, rest string) bool {
			if key == "include-in-block" {
				return false // whether it applies is not known
			}
			if key != "match" {
				return true
			}
			if list, ok := coveringHostList(rest); ok {
				c.lists = append(c.lists, list)
			}
			return true
		})
		if !ok {
			return nil
		}
	}
	if len(c.lists) == 0 {
		return nil
	}
	return c
}

// Covers reports whether a covering line of the config matches name. It is
// false for a nil *HostCover.
func (c *HostCover) Covers(name string) bool {
	if c == nil || !IsFQDN(name) {
		return false
	}
	for _, l := range c.lists {
		if matchPatternList(l, name) {
			return true
		}
	}
	return false
}

// coveringHostList reads the criteria of a Match line. ok is true, and list is
// the argument of host, when the line has one host and at least one exec and no
// other criterion.
func coveringHostList(rest string) (list string, ok bool) {
	words := matchWords(rest)
	hosts, execs := 0, 0
	for i := 0; i < len(words); i++ {
		kw := strings.ToLower(words[i])
		switch kw {
		case "host", "exec":
			if i+1 >= len(words) {
				return "", false
			}
			i++
			if kw == "host" {
				hosts++
				list = words[i]
			} else {
				execs++
			}
		default:
			// Any other criterion, a negated one (!exec) included.
			return "", false
		}
	}
	return list, hosts == 1 && execs > 0
}

// matchWords splits a Match line into words; a word in double quotes may hold
// spaces.
func matchWords(s string) []string {
	var words []string
	var cur strings.Builder
	inQuote, has := false, false
	for _, r := range s {
		switch {
		case r == '"':
			inQuote, has = !inQuote, true
		case (r == ' ' || r == '\t') && !inQuote:
			if has {
				words = append(words, cur.String())
				cur.Reset()
				has = false
			}
		default:
			cur.WriteRune(r)
			has = true
		}
	}
	if has {
		words = append(words, cur.String())
	}
	return words
}

// matchPatternList is ssh's pattern-list match: a comma-separated list, true
// when a pattern matches and no pattern that starts with ! does.
func matchPatternList(list, name string) bool {
	matched := false
	for _, p := range strings.Split(list, ",") {
		if neg := strings.HasPrefix(p, "!"); neg {
			if wildMatch(p[1:], name) {
				return false
			}
		} else if wildMatch(p, name) {
			matched = true
		}
	}
	return matched
}

// wildMatch matches s against pattern, where * is any run of characters and ?
// is one, as ssh does, and case is not told apart.
func wildMatch(pattern, s string) bool {
	p, t := []rune(strings.ToLower(pattern)), []rune(strings.ToLower(s))
	pi, ti, star, mark := 0, 0, -1, 0
	for ti < len(t) {
		switch {
		case pi < len(p) && (p[pi] == '?' || p[pi] == t[ti]) && p[pi] != '*':
			pi++
			ti++
		case pi < len(p) && p[pi] == '*':
			star, mark = pi, ti
			pi++
		case star >= 0:
			pi = star + 1
			mark++
			ti = mark
		default:
			return false
		}
	}
	for pi < len(p) && p[pi] == '*' {
		pi++
	}
	return pi == len(p)
}
