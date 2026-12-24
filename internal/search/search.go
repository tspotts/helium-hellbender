// Package search matches Hosts against a query of ANDed fuzzy terms and
// key:value filters.
package search

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/tspotts/helium-hellbender/internal/model"
)

// Query is a parsed search query.
type Query struct {
	terms           []string
	notTerms        []string // negated Free terms: the Host must not contain any
	filters         []filter
	doubleNegations []string // terms that start "!!", folded to lower case; they constrain nothing
}

// filter is a Filter term: a folded key and value, whether the value must
// match whole instead of as a substring, whether the value as typed is just
// "*" (any value, so not "*$"), and whether the term is negated.
type filter struct {
	key, value string
	exact      bool
	anyValue   bool
	neg        bool
}

// Parse splits a query on whitespace into Free terms and Filter terms. The
// first ":" or "=" of a term splits the field from the value, which is
// everything after it; a term with no separator or an empty field is a Free
// term, and a term with a field but an empty value is ignored. A trailing "$"
// on the value asks for an exact match and is not part of the value. A value
// of just "*" matches any value of the field; "*$" is the exact value "*". A
// leading "!" negates the term; a "!" with nothing after it is ignored, and so
// is a term that starts "!!" (see DoubleNegations).
func Parse(q string) Query {
	var out Query
	for _, typed := range strings.Fields(fold(q)) {
		t, neg := strings.CutPrefix(typed, "!")
		if t == "" {
			continue // a "!" with no term yet constrains nothing
		}
		if neg && strings.HasPrefix(t, "!") {
			if !slices.Contains(out.doubleNegations, typed) {
				out.doubleNegations = append(out.doubleNegations, typed)
			}
			continue
		}
		f, isFilter := parseFilter(t)
		f.neg = neg
		switch {
		case !isFilter && neg:
			out.notTerms = append(out.notTerms, t)
		case !isFilter:
			out.terms = append(out.terms, t)
		case f.value == "":
			// a field with no value yet constrains nothing
		default:
			out.filters = append(out.filters, f)
		}
	}
	return out
}

// Constrains reports whether the Query has any complete Term. One without
// (empty, a lone "!", a field with no value yet, a "!!" term) matches every
// Host.
func (q Query) Constrains() bool {
	return len(q.terms)+len(q.notTerms)+len(q.filters) > 0
}

// separators are the characters that split a Filter term's key from its value.
const separators = ":="

// SplitTerm splits a Term at its first separator into key, separator and
// value; ok is false for a Term with none.
func SplitTerm(t string) (key, sep, value string, ok bool) {
	i := strings.IndexAny(t, separators)
	if i < 0 {
		return t, "", "", false
	}
	return t[:i], t[i : i+1], t[i+1:], true
}

// parseFilter reports whether t has a field and a separator. The filter's
// value may still be empty.
func parseFilter(t string) (filter, bool) {
	key, _, value, ok := SplitTerm(t)
	if !ok || key == "" {
		return filter{}, false
	}
	f := filter{key: key, value: value, anyValue: value == "*"}
	if v, ok := strings.CutSuffix(f.value, "$"); ok {
		f.value, f.exact = v, true
	}
	return f, true
}

// Ranking tiers of one Term, best first.
const (
	tierNameSubstring   = iota // substring of the name or an alias
	tierNameSubsequence        // subsequence of the name or an alias
	tierMetaSubstring          // substring of an address, row or Source
	tierNameTypo               // within one edit of part of the name or an alias
)

// minTypoLen is the shortest Free term that tolerates a typo. A Host that
// matches only through a typo (tierNameTypo) is kept only when no Host matches
// the Query without one; see matches.
const minTypoLen = 4

// rank orders matching Hosts: tier first (a Host takes its worst Term's tier),
// then the runes the subsequence matches span.
type rank struct{ tier, span int }

func (a rank) less(b rank) bool {
	if a.tier != b.tier {
		return a.tier < b.tier
	}
	return a.span < b.span
}

// Run returns the matching Hosts, best matches first (ties by name).
func Run(hosts []model.Host, q Query) []model.Host {
	res := matches(hosts, q)
	sort.SliceStable(res, func(i, j int) bool {
		if res[i].r != res[j].r {
			return res[i].r.less(res[j].r)
		}
		return hosts[res[i].i].Name < hosts[res[j].i].Name
	})
	out := make([]model.Host, len(res))
	for i, r := range res {
		out[i] = hosts[r.i]
	}
	return out
}

// Kept is the index in hosts of each Host q keeps, ascending.
func Kept(hosts []model.Host, q Query) []int {
	out := []int{}
	for _, m := range matches(hosts, q) {
		out = append(out, m.i)
	}
	return out
}

// scored is a Host q keeps: its index in hosts and its rank.
type scored struct {
	i int
	r rank
}

// matches is every Host q keeps, in hosts order. A typo is a fallback: when
// any Host matches without one, the typo-only Hosts are dropped, so a name
// that exists is not buried under its one-digit neighbours.
func matches(hosts []model.Host, q Query) []scored {
	var res []scored
	exact := false
	for i, h := range hosts {
		if r, ok := match(h, q); ok {
			res = append(res, scored{i, r})
			exact = exact || r.tier < tierNameTypo
		}
	}
	if !exact {
		return res
	}
	kept := res[:0]
	for _, m := range res {
		if m.r.tier < tierNameTypo {
			kept = append(kept, m)
		}
	}
	return kept
}

func match(h model.Host, q Query) (rank, bool) {
	for _, f := range q.filters {
		if filterMatches(h, f) == f.neg {
			return rank{}, false
		}
	}
	var total rank
	if len(q.terms) == 0 && len(q.notTerms) == 0 {
		return total, true
	}
	hay := haystack(h)
	for _, t := range q.notTerms {
		for _, f := range hay {
			if strings.Contains(f.text, t) {
				return rank{}, false
			}
		}
	}
	for _, t := range q.terms {
		r, ok := termRank(hay, t)
		if !ok {
			return rank{}, false
		}
		total.tier = max(total.tier, r.tier)
		total.span += r.span
	}
	return total, true
}

// termRank is the best rank of a Free term over the Host's fields.
func termRank(hay []field, term string) (rank, bool) {
	best, ok := rank{}, false
	consider := func(r rank) {
		if !ok || r.less(best) {
			best, ok = r, true
		}
	}
	for _, f := range hay {
		switch {
		case strings.Contains(f.text, term):
			if f.name {
				consider(rank{tier: tierNameSubstring})
			} else {
				consider(rank{tier: tierMetaSubstring})
			}
		case f.name:
			if span, ok := subsequenceSpan(f.text, term); ok {
				consider(rank{tier: tierNameSubsequence, span: span})
			}
		}
	}
	if ok {
		return best, true
	}
	if utf8.RuneCountInString(term) >= minTypoLen {
		for _, f := range hay {
			if f.name && withinOneEdit(f.text, term) {
				return rank{tier: tierNameTypo}, true
			}
		}
	}
	return rank{}, false
}

type field struct {
	text string
	name bool // a name or alias: tolerates subsequence and typo matches; other fields need substrings
}

// haystack is every searchable string of a Host, folded.
func haystack(h model.Host) []field {
	out := []field{{fold(h.Name), true}}
	for _, a := range h.Aliases {
		out = append(out, field{fold(a), true})
	}
	for _, a := range h.Addresses {
		out = append(out, field{fold(a.Value), false})
	}
	for _, s := range h.Sources {
		out = append(out, field{fold(s.Source), false}, field{fold(s.Name), true})
	}
	for _, kv := range attributePairs(h) {
		out = append(out, field{fold(kv[0] + "=" + kv[1]), false})
	}
	return out
}

// attributePairs is every label and value of the Host's Sources, one pair for
// each value, from the stored rows in order. The label is as stored; a Filter
// term key is rowKey of it.
func attributePairs(h model.Host) [][2]string {
	var out [][2]string
	for _, s := range h.Sources {
		for _, r := range s.Rows {
			for _, v := range r.Values {
				out = append(out, [2]string{r.Label, v})
			}
		}
	}
	return out
}

// rowKey is the Filter key of a row's label: case folded, with each whitespace
// character, ":" and "=" turned into "_", so "Machine type" answers to
// machine_type.
func rowKey(label string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || r == ':' || r == '=' {
			return '_'
		}
		return unicode.ToLower(r)
	}, label)
}

// ShadowedByBuiltin reports whether a row labelled label has a Filter key that
// is a Built-in key, which then wins: the row still draws and a Free term
// still finds it, but a Filter term cannot reach it.
func ShadowedByBuiltin(label string) bool { return isBuiltin(rowKey(label)) }

// fold is the one case folding Parse, Run and Highlight share.
func fold(s string) string { return strings.Map(unicode.ToLower, s) }

// subsequenceSpan reports whether term is a subsequence of field, and if so
// the extra runes it spans, plus 1. Both are already folded.
func subsequenceSpan(field, term string) (int, bool) {
	fr, tr := []rune(field), []rune(term)
	i, first := 0, -1
	last := 0
	for j := 0; j < len(fr) && i < len(tr); j++ {
		if fr[j] == tr[i] {
			if first < 0 {
				first = j
			}
			last = j
			i++
		}
	}
	if i < len(tr) {
		return 0, false
	}
	return 1 + (last - first + 1 - len(tr)), true
}

// withinOneEdit reports whether some part of field is one insertion, deletion,
// substitution or adjacent transposition away from term.
func withinOneEdit(field, term string) bool {
	fr, tr := []rune(field), []rune(term)
	for n := len(tr) - 1; n <= len(tr)+1; n++ {
		for start := 0; start+n <= len(fr); start++ {
			if oneEditApart(fr[start:start+n], tr) {
				return true
			}
		}
	}
	return false
}

// oneEditApart reports whether a and b differ by exactly one edit.
func oneEditApart(a, b []rune) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	switch len(b) - len(a) {
	case 0:
		diff := -1
		for i := range a {
			if a[i] == b[i] {
				continue
			}
			if diff < 0 {
				diff = i
				continue
			}
			// a second mismatch: only an adjacent swap is still one edit
			return diff == i-1 && a[diff] == b[i] && a[i] == b[diff] && slices.Equal(a[i+1:], b[i+1:])
		}
		return diff >= 0
	case 1:
		i := 0
		for i < len(a) && a[i] == b[i] {
			i++
		}
		return slices.Equal(a[i:], b[i+1:])
	}
	return false
}

// builtinKey defines a Built-in key once: how its values are read from a Host,
// whether they come from a closed set, and which field a drawn text must be in
// to be highlighted by it.
type builtinKey struct {
	name    string
	aliases []string
	// enumerated keys have a closed set of values, which Complete lists.
	enumerated  bool
	highlightIn Field
	// values are a Host's raw values for the key.
	values func(model.Host) []string
}

// builtinKeys is every Built-in key. Adding one is one entry here. Built-in
// keys win over row labels of the same name.
var builtinKeys = []builtinKey{
	{
		name:        "name",
		highlightIn: NameField,
		values:      func(h model.Host) []string { return append([]string{h.Name}, h.Aliases...) },
	},
	{
		name:        "source",
		enumerated:  true,
		highlightIn: SourceField,
		values: func(h model.Host) []string {
			var out []string
			for _, s := range h.Sources {
				out = append(out, s.Source, s.SourceType)
			}
			return out
		},
	},
	{
		name:        "addr",
		aliases:     []string{"address", "ip"},
		highlightIn: AddrField,
		values: func(h model.Host) []string {
			var out []string
			for _, a := range h.Addresses {
				out = append(out, a.Value)
			}
			return out
		},
	},
}

// lookupBuiltin finds the Built-in key a Filter term key names, by name or alias.
func lookupBuiltin(key string) (builtinKey, bool) {
	for _, b := range builtinKeys {
		if b.name == key || slices.Contains(b.aliases, key) {
			return b, true
		}
	}
	return builtinKey{}, false
}

// span is where the Filter term's value matches in value, as a rune offset and
// length: the whole value for an exact term, else the first
// substring occurrence. An any-value term spans the whole value, but an empty
// value is no value and it matches nothing. value is already folded.
func (f filter) span(value string) (at, n int, ok bool) {
	if f.anyValue {
		return 0, utf8.RuneCountInString(value), value != ""
	}
	if f.exact {
		return 0, utf8.RuneCountInString(value), value == f.value
	}
	i := strings.Index(value, f.value)
	if i < 0 {
		return 0, 0, false
	}
	return utf8.RuneCountInString(value[:i]), utf8.RuneCountInString(f.value), true
}

// filterMatches reports whether h satisfies the Filter term: the built-in key,
// or any row whose label key ends with the term's key.
func filterMatches(h model.Host, f filter) bool {
	eq := func(s string) bool { _, _, ok := f.span(s); return ok }
	if b, ok := lookupBuiltin(f.key); ok {
		for _, v := range b.values(h) {
			if eq(fold(v)) {
				return true
			}
		}
		return false
	}
	key := normalizeKey(f.key)
	for _, kv := range attributePairs(h) {
		if keyMatches(rowKey(kv[0]), key) && eq(fold(kv[1])) {
			return true
		}
	}
	return false
}

// normalizeKey treats "-", "_" and "." as the same separator.
func normalizeKey(k string) string {
	return strings.Map(func(r rune) rune {
		if r == '-' || r == '_' {
			return '.'
		}
		return r
	}, k)
}

// keyMatches reports whether key, normalized, is want or ends with ".want":
// a suffix of whole dot-separated segments.
func keyMatches(key, want string) bool {
	key = normalizeKey(key)
	return key == want || strings.HasSuffix(key, "."+want)
}

// Field is the field of a Host that a drawn text belongs to, so Highlight knows
// which Filter terms apply to it.
type Field struct {
	kind fieldKind
	key  string
	// vals is the values of a row drawn joined with ", ", separated by NUL,
	// so Highlight can mark each one apart from the joiner. Empty for a field
	// with one value.
	vals string
}

type fieldKind int

const (
	nameField fieldKind = iota
	sourceField
	addrField
	attributeField
)

var (
	// NameField is a Host name.
	NameField = Field{kind: nameField}
	// SourceField is a Source name.
	SourceField = Field{kind: sourceField}
	// AddrField is an address value.
	AddrField = Field{kind: addrField}
)

// AttributeField is the value of the row with the given
// key or label.
func AttributeField(key string) Field { return Field{kind: attributeField, key: rowKey(key)} }

// RowField is the text of the row labelled label whose values are drawn joined
// with ", ". A Filter term matches each value alone and Highlight never marks
// across the ", ".
func RowField(label string, values []string) Field {
	f := AttributeField(label)
	if len(values) > 1 {
		f.vals = strings.Join(values, "\x00")
	}
	return f
}

// Highlight marks, per rune of text, the characters the query matched in the
// field f. A fuzzy term marks its first substring occurrence; failing that, and
// only in a Host name (NameField), the first greedy subsequence match, as Run
// scores it. A Filter term marks the part of the value it matched, only in a
// field its key applies to: the whole value for an exact match or an any-value
// term, the substring otherwise. Keys are never marked.
func (q Query) Highlight(text string, f Field) []bool {
	if f.vals != "" {
		if vals := strings.Split(f.vals, "\x00"); strings.Join(vals, ", ") == text {
			f.vals = ""
			var marks []bool
			for i, v := range vals {
				if i > 0 {
					marks = append(marks, false, false)
				}
				marks = append(marks, q.Highlight(v, f)...)
			}
			return marks
		}
		f.vals = ""
	}
	subsequence := f.kind == nameField
	lower := []rune(fold(text))
	marks := make([]bool, len(lower))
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
	for _, flt := range q.filters {
		if flt.neg || !f.applies(flt) {
			continue
		}
		if at, n, ok := flt.span(fold(text)); ok {
			for i := range n {
				marks[at+i] = true
			}
		}
	}
	return marks
}

// applies reports whether Filter term flt applies to field f.
func (f Field) applies(flt filter) bool {
	if b, ok := lookupBuiltin(flt.key); ok {
		return f.kind == b.highlightIn.kind
	}
	return f.kind == attributeField && keyMatches(fold(f.key), normalizeKey(flt.key))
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

// DoubleNegation is a term that starts "!!". Negation does not nest, so Parse
// ignores the term rather than read it as the key or text "!x".
type DoubleNegation struct {
	Term string
}

// Message is the one wording of a double negation, shown the way an
// UnknownKey's is.
func (d DoubleNegation) Message() string {
	return fmt.Sprintf("double negation %q: use a single \"!\"", d.Term)
}

// DoubleNegations lists the terms of q that start "!!", each once, in query
// order.
func (q Query) DoubleNegations() []DoubleNegation {
	out := make([]DoubleNegation, len(q.doubleNegations))
	for i, t := range q.doubleNegations {
		out[i] = DoubleNegation{Term: t}
	}
	return out
}

// UnknownKey is a Filter term key that no built-in key or row label of
// any Host matches, with the nearest known key when one is close.
type UnknownKey struct {
	Key        string
	Suggestion string
}

// Message is the one wording of an unknown Filter term key, quoting the key
// and the suggestion when there is one. The cli shows it on the Picker's Query
// line and, after "hh: ", on stderr.
func (u UnknownKey) Message() string {
	if u.Suggestion == "" {
		return fmt.Sprintf("unknown filter key %q", u.Key)
	}
	return fmt.Sprintf("unknown filter key %q (did you mean %q?)", u.Key, u.Suggestion)
}

// UnknownKeys lists the Filter term keys of q that match nothing in hosts, each
// once, in query order. An empty host set knows nothing, so it reports none. A
// Free term has no key: only a term with a separator and a value is checked.
func UnknownKeys(hosts []model.Host, q Query) []UnknownKey {
	if len(q.filters) == 0 || len(hosts) == 0 {
		return nil
	}
	var cands []string // original spellings of every known key
	known := map[string]bool{}
	add := func(k string) {
		cands = append(cands, k)
		n := normalizeKey(k)
		known[n] = true
		for i := 0; i < len(n); i++ {
			if n[i] == '.' {
				known[n[i+1:]] = true
			}
		}
	}
	for _, b := range builtinKeys {
		add(b.name)
		for _, a := range b.aliases {
			add(a)
		}
	}
	for _, h := range hosts {
		for _, kv := range attributePairs(h) {
			add(rowKey(kv[0]))
		}
	}
	var out []UnknownKey
	seen := map[string]bool{}
	for _, f := range q.filters {
		if seen[f.key] || known[normalizeKey(f.key)] {
			continue
		}
		seen[f.key] = true
		sug := nearestKey(cands, f.key)
		for i := 0; sug == "" && i < len(f.key); i++ {
			// A prefix the key never had, such as a Source's name, is dropped.
			if f.key[i] == '.' && known[normalizeKey(f.key[i+1:])] {
				sug = nearestKey(cands, f.key[i+1:])
			}
		}
		out = append(out, UnknownKey{Key: f.key, Suggestion: sug})
	}
	return out
}

// nearestKey is the known key (or its trailing dot-separated segments) closest
// to key, or "" when none is within a couple of edits. A key that only needs
// more characters to match counts as one edit away, so a half-typed key still
// gets a completion.
func nearestKey(cands []string, key string) string {
	want := []rune(normalizeKey(key))
	limit := 2
	if len(want) < 5 {
		limit = 1
	}
	best, bestD := "", limit+1
	for _, c := range cands {
		for i := range c {
			if i > 0 && c[i-1] != '-' && c[i-1] != '_' && c[i-1] != '.' {
				continue
			}
			s := c[i:]
			got := []rune(normalizeKey(s))
			d := editDistance(got, want)
			if len(want) >= 3 && len(got) > len(want) && slices.Equal(got[:len(want)], want) {
				d = min(d, 1)
			}
			if d < bestD || d == bestD && d <= limit && (len(s) < len(best) || len(s) == len(best) && s < best) {
				best, bestD = s, d
			}
		}
	}
	return best
}

// editDistance is the Damerau-Levenshtein distance (optimal string alignment)
// of a and b: insertions, deletions, substitutions and adjacent swaps.
func editDistance(a, b []rune) int {
	prev2 := make([]int, len(b)+1)
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				cur[j] = min(cur[j], prev2[j-2]+1)
			}
		}
		prev2, prev, cur = prev, cur, prev2
	}
	return prev[len(b)]
}
