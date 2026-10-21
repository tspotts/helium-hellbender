// Package search matches Hosts against a query of ANDed fuzzy terms and
// key:value filters.
package search

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/tspotts/helium-hellbender/internal/model"
)

var filterRe = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_-]*):(.+)$`)

// Query is a parsed search query.
type Query struct {
	terms   []string
	filters [][2]string // lowercased key, value
}

// Parse splits a query on whitespace into fuzzy terms and key:value filters.
func Parse(q string) Query {
	var out Query
	for _, t := range strings.Fields(strings.ToLower(q)) {
		if m := filterRe.FindStringSubmatch(t); m != nil {
			out.filters = append(out.filters, [2]string{m[1], m[2]})
		} else {
			out.terms = append(out.terms, t)
		}
	}
	return out
}

// Run returns the matching Hosts, best matches first (ties by name).
func Run(hosts []model.Host, q Query) []model.Host {
	type scored struct {
		h model.Host
		s int
	}
	var res []scored
	for _, h := range hosts {
		s, ok := match(h, q)
		if ok {
			res = append(res, scored{h, s})
		}
	}
	sort.SliceStable(res, func(i, j int) bool {
		if res[i].s != res[j].s {
			return res[i].s < res[j].s
		}
		return res[i].h.Name < res[j].h.Name
	})
	out := make([]model.Host, len(res))
	for i, r := range res {
		out[i] = r.h
	}
	return out
}

func match(h model.Host, q Query) (int, bool) {
	for _, f := range q.filters {
		if !filterMatches(h, f[0], f[1]) {
			return 0, false
		}
	}
	if len(q.terms) == 0 {
		return 0, true
	}
	hay := haystack(h)
	total := 0
	for _, t := range q.terms {
		best, ok := -1, false
		for _, f := range hay {
			s, m := fuzzy(f.text, t, f.fuzzy)
			if m && (!ok || s < best) {
				best, ok = s, true
			}
		}
		if !ok {
			return 0, false
		}
		total += best
	}
	return total, true
}

type field struct {
	text  string
	fuzzy bool // names tolerate subsequence matches; other fields need substrings
}

// haystack is every searchable string of a Host, lowercased.
func haystack(h model.Host) []field {
	out := []field{{strings.ToLower(h.Name), true}}
	for _, a := range h.Aliases {
		out = append(out, field{strings.ToLower(a), true})
	}
	for _, a := range h.Addresses {
		out = append(out, field{strings.ToLower(a.Value), false})
	}
	for _, l := range h.Labels {
		out = append(out, field{strings.ToLower(l), false})
	}
	for _, s := range h.Sources {
		out = append(out, field{strings.ToLower(s.Source), false}, field{strings.ToLower(s.Name), true})
	}
	for _, e := range []string{h.Environment, h.OS, h.SSHUser} {
		if e != "" {
			out = append(out, field{strings.ToLower(e), false})
		}
	}
	// Every observed value is searchable, not only the Source-priority winner.
	for _, vals := range h.Observed {
		for _, o := range vals {
			out = append(out, field{strings.ToLower(o.Value), false})
		}
	}
	for _, kv := range attributePairs(h) {
		out = append(out, field{strings.ToLower(kv[0] + "=" + kv[1]), false})
	}
	return out
}

// attributePairs is every raw attribute of the Host: the merged set plus each
// Source's own, so values hidden by a higher-priority Source stay searchable.
func attributePairs(h model.Host) [][2]string {
	var out [][2]string
	for k, v := range h.Attributes {
		out = append(out, [2]string{k, v})
	}
	for _, s := range h.Sources {
		for k, v := range s.Attributes {
			out = append(out, [2]string{k, v})
		}
	}
	return out
}

// observedAny reports whether the winning value or any observed value of
// field satisfies eq.
func observedAny(h model.Host, field, winner string, eq func(string) bool) bool {
	if winner != "" && eq(winner) {
		return true
	}
	for _, o := range h.Observed[field] {
		if eq(o.Value) {
			return true
		}
	}
	return false
}

// fuzzy reports whether term is a substring (score 0) or subsequence (score
// = extra characters spanned, plus 1) of field.
func fuzzy(field, term string, subsequence bool) (int, bool) {
	if strings.Contains(field, term) {
		return 0, true
	}
	if !subsequence {
		return 0, false
	}
	i, first := 0, -1
	last := 0
	for j := 0; j < len(field) && i < len(term); j++ {
		if field[j] == term[i] {
			if first < 0 {
				first = j
			}
			last = j
			i++
		}
	}
	if i < len(term) {
		return 0, false
	}
	return 1 + (last - first + 1 - len(term)), true
}

// filterMatches reports whether any observed value for key equals value.
func filterMatches(h model.Host, key, value string) bool {
	eq := func(s string) bool { return strings.ToLower(s) == value }
	switch key {
	case "env", "environment":
		if observedAny(h, "environment", h.Environment, eq) {
			return true
		}
	case "os":
		if observedAny(h, "os", h.OS, eq) {
			return true
		}
	case "user":
		if observedAny(h, "ssh_user", h.SSHUser, eq) {
			return true
		}
	case "port":
		w := ""
		if h.SSHPort != 0 {
			w = strconv.Itoa(h.SSHPort)
		}
		if observedAny(h, "ssh_port", w, eq) {
			return true
		}
	case "source":
		for _, s := range h.Sources {
			if eq(s.Source) || eq(s.SourceType) {
				return true
			}
		}
	case "name":
		if eq(h.Name) {
			return true
		}
		for _, a := range h.Aliases {
			if eq(a) {
				return true
			}
		}
	case "addr", "address", "ip":
		for _, a := range h.Addresses {
			if eq(a.Value) {
				return true
			}
		}
	}
	for _, l := range h.Labels {
		l = strings.ToLower(l)
		if l == key+":"+value || l == key+"="+value {
			return true
		}
	}
	for _, kv := range attributePairs(h) {
		if strings.ToLower(kv[0]) == key && eq(kv[1]) {
			return true
		}
	}
	return false
}

// Highlight marks, per rune of text, the characters the query's fuzzy terms
// matched. A term marks its first substring occurrence; failing that, and only
// when subsequence is true, the first greedy subsequence match, as Run scores
// it. Key:value filters mark nothing.
func (q Query) Highlight(text string, subsequence bool) []bool {
	rs := []rune(text)
	lower := make([]rune, len(rs))
	for i, r := range rs {
		lower[i] = unicode.ToLower(r)
	}
	marks := make([]bool, len(rs))
	for _, t := range q.terms {
		tr := []rune(t)
		if at := indexRunes(lower, tr); at >= 0 {
			for i := range tr {
				marks[at+i] = true
			}
			continue
		}
		if !subsequence {
			continue
		}
		var hit []int
		for j, i := 0, 0; j < len(lower) && i < len(tr); j++ {
			if lower[j] == tr[i] {
				hit = append(hit, j)
				i++
			}
		}
		if len(hit) == len(tr) {
			for _, j := range hit {
				marks[j] = true
			}
		}
	}
	return marks
}

func indexRunes(hay, needle []rune) int {
	for i := 0; i+len(needle) <= len(hay); i++ {
		match := true
		for j, r := range needle {
			if hay[i+j] != r {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}
