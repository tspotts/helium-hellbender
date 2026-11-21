package search

import (
	"slices"
	"sort"
	"strings"

	"github.com/tspotts/helium-hellbender/internal/model"
)

// Completion is one way to finish a Filter term: the whole Term to put in
// place of the one typed, and the number of Hosts that have that key or that
// key and value. A value's Term ends in "$", so it asks for exactly the value
// the count is of; a value that ends in "$" itself gets one more.
type Completion struct {
	Term  string
	Hosts int
}

// Vocabulary is every Filter term key and value of a set of Hosts, indexed
// once so a keystroke only looks things up.
type Vocabulary struct {
	// hosts are the Hosts indexed, so the rest of a Query can be run over them.
	hosts []model.Host
	// keys maps a folded key to the Hosts that have it, by index, ascending.
	keys map[string][]int
	// values maps a folded key to its folded values, each with the Hosts that have it.
	values map[string]map[string][]int
	// enumerated maps an enumerated Built-in key to its folded values, each
	// with the Hosts that have it, so Complete can list them.
	enumerated map[string]map[string][]int
}

// NewVocabulary indexes the keys and values of hosts. The built-in keys are
// there when some Host has them; row label keys as the Hosts carry them.
func NewVocabulary(hosts []model.Host) *Vocabulary {
	v := &Vocabulary{
		hosts:      hosts,
		keys:       map[string][]int{},
		values:     map[string]map[string][]int{},
		enumerated: map[string]map[string][]int{},
	}
	for i, h := range hosts {
		for _, b := range builtinKeys {
			vals := slices.DeleteFunc(b.values(h), func(s string) bool { return s == "" })
			if len(vals) == 0 {
				continue
			}
			v.keys[b.name] = addHost(v.keys[b.name], i)
			if !b.enumerated {
				continue
			}
			if v.enumerated[b.name] == nil {
				v.enumerated[b.name] = map[string][]int{}
			}
			for _, val := range vals {
				v.enumerated[b.name][fold(val)] = addHost(v.enumerated[b.name][fold(val)], i)
			}
		}
		for _, kv := range attributePairs(h) {
			if kv[1] != "" {
				v.add(rowKey(kv[0]), fold(kv[1]), i)
			}
		}
	}
	return v
}

// add records that Host i has key k with value val. A key a built-in key
// shadows is skipped: Search never reaches it.
func (v *Vocabulary) add(k, val string, i int) {
	if k == "" || isBuiltin(normalizeKey(k)) || strings.ContainsAny(k, " \t\n"+separators) {
		return
	}
	v.keys[k] = addHost(v.keys[k], i)
	if v.values[k] == nil {
		v.values[k] = map[string][]int{}
	}
	v.values[k][val] = addHost(v.values[k][val], i)
}

// addHost appends Host i once: Hosts are indexed in order, so a repeat is the last.
func addHost(hosts []int, i int) []int {
	if n := len(hosts); n > 0 && hosts[n-1] == i {
		return hosts
	}
	return append(hosts, i)
}

// Complete lists the ways to finish term, the Term before the Caret: every key
// when it is empty, the keys it prefixes when it has no separator, else the
// values of its key that it prefixes and then those that merely contain it.
// Matching ignores case; the key and separator come back as typed. Most common
// first, ties by name.
func (v *Vocabulary) Complete(term string) []Completion {
	return v.complete(term, nil)
}

// CompleteIn lists the ways to finish term in the context of rest, the Query
// without that Term: Complete counting only the Hosts rest keeps. A Choice no
// kept Host has is still listed, with a count of 0.
func (v *Vocabulary) CompleteIn(term, rest string) []Completion {
	return v.CompleteWithin(term, Kept(v.hosts, Parse(rest)))
}

// CompleteWithin is Complete counting only the Hosts at the kept indexes (of
// the Hosts the Vocabulary was built from). A Choice no kept Host has is still
// listed, with a count of 0.
func (v *Vocabulary) CompleteWithin(term string, kept []int) []Completion {
	set := make(map[int]struct{}, len(kept))
	for _, i := range kept {
		set[i] = struct{}{}
	}
	return v.complete(term, set)
}

// complete is Complete counting the Hosts in kept; nil counts them all.
// A leading "!" negates the Term: every Choice keeps it and counts the Hosts
// that lack what the positive Choice has, since a Host is dropped when any of
// its tiles has it. A key Choice is the step "!key:", which keeps every Host
// until a value follows, so it counts the Hosts that lack the key but is not
// that list. "*" is never offered, it only matters when typed. Negation does
// not nest, so a "!!" Term has no Choices.
func (v *Vocabulary) complete(term string, kept map[int]struct{}) []Completion {
	if rest, neg := strings.CutPrefix(term, "!"); neg {
		if strings.HasPrefix(rest, "!") {
			return nil
		}
		total := len(v.hosts)
		if kept != nil {
			total = len(kept)
		}
		cs := v.complete(rest, kept)
		for i := range cs {
			cs[i] = Completion{"!" + cs[i].Term, total - cs[i].Hosts}
		}
		return cs
	}
	key, sep, value, ok := SplitTerm(term)
	if !ok {
		return v.completeKey(term, kept)
	}
	return v.completeValue(key, sep, value, kept)
}

// countIn is how many of hosts are in kept; nil kept counts them all.
func countIn(hosts []int, kept map[int]struct{}) int {
	if kept == nil {
		return len(hosts)
	}
	n := 0
	for _, h := range hosts {
		if _, ok := kept[h]; ok {
			n++
		}
	}
	return n
}

func (v *Vocabulary) completeKey(typed string, kept map[int]struct{}) []Completion {
	typed = fold(typed)
	var out []Completion
	for k, hosts := range v.keys {
		if strings.HasPrefix(k, typed) {
			out = append(out, Completion{k + ":", countIn(hosts, kept)})
		}
	}
	sortCompletions(out)
	return out
}

func (v *Vocabulary) completeValue(key, sep, typed string, kept map[int]struct{}) []Completion {
	if key == "" {
		return nil
	}
	want := fold(typed)
	counts := v.valueCounts(normalizeKey(fold(key)), kept)
	var prefix, contains []Completion
	for val, n := range counts {
		if val == want || strings.ContainsAny(val, " \t\n") {
			continue
		}
		c := Completion{key + sep + val + "$", n}
		switch {
		case strings.HasPrefix(val, want):
			prefix = append(prefix, c)
		case strings.Contains(val, want):
			contains = append(contains, c)
		}
	}
	sortCompletions(prefix)
	sortCompletions(contains)
	return append(prefix, contains...)
}

// valueCounts is, for a normalized key, each value of the key and the number of
// kept Hosts with it (all when kept is nil). The key is found the way Search
// finds it: the built-in key, or any key it is, or is a suffix of whole
// segments of.
func (v *Vocabulary) valueCounts(key string, kept map[int]struct{}) map[string]int {
	if b, ok := lookupBuiltin(key); ok {
		if !b.enumerated {
			return nil
		}
		out := map[string]int{}
		for s, hosts := range v.enumerated[b.name] {
			out[s] = countIn(hosts, kept)
		}
		return out
	}
	sets := map[string]map[int]struct{}{}
	for k, vals := range v.values {
		if !keyMatches(k, key) {
			continue
		}
		for val, hosts := range vals {
			if sets[val] == nil {
				sets[val] = map[int]struct{}{}
			}
			for _, h := range hosts {
				if _, ok := kept[h]; ok || kept == nil {
					sets[val][h] = struct{}{}
				}
			}
		}
	}
	out := make(map[string]int, len(sets))
	for val, hosts := range sets {
		out[val] = len(hosts)
	}
	return out
}

func sortCompletions(cs []Completion) {
	sort.Slice(cs, func(i, j int) bool {
		if cs[i].Hosts != cs[j].Hosts {
			return cs[i].Hosts > cs[j].Hosts
		}
		return cs[i].Term < cs[j].Term
	})
}

// isBuiltin reports whether key names a Built-in key.
func isBuiltin(key string) bool { _, ok := lookupBuiltin(key); return ok }
