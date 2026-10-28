// Package merge derives Hosts from Observations. It is a pure, deterministic
// function: the result does not depend on the order of the Observations.
package merge

import (
	"encoding/json"
	"net/netip"
	"sort"
	"strings"

	"github.com/tspotts/helium-hellbender/internal/model"
)

// tileOrder is the order of a Host's Source tiles, by Source type: inventory,
// chef, gcp, relbase. A type missing here sorts after them. It changes
// together with the Observation.SourceType comment in model.
var tileOrder = map[string]int{"inventory": 0, "chef": 1, "gcp": 2, "relbase": 3}

const typeGCP = "gcp"

// keyOther is the kind of a Merge key that is neither an IP address nor a
// dotted name, such as an instance ID.
const keyOther = "key"

// Merged is one Host with the indexes, into the slice given to Merge, of the
// Observations it was built from.
type Merged struct {
	Host    model.Host
	Members []int
}

// Hosts merges Observations into Hosts.
func Hosts(obs []model.Observation) []model.Host {
	ms := Merge(obs)
	hosts := make([]model.Host, len(ms))
	for i, m := range ms {
		hosts[i] = m.Host
	}
	return hosts
}

// Merge is Hosts that also reports which Observations make up each Host, in
// the same order as Hosts.
func Merge(obs []model.Observation) []Merged {
	out, _ := merge(obs)
	return out
}

// Dropped is how many Hosts Merge leaves out because no Observation names
// them.
func Dropped(obs []model.Observation) int {
	_, n := merge(obs)
	return n
}

func merge(obs []model.Observation) ([]Merged, int) {
	canon, orig := canonical(obs)
	clusters := cluster(canon)

	out := make([]Merged, 0, len(clusters))
	dropped := 0
	for _, members := range clusters {
		idx := make([]int, len(members))
		for i, m := range members {
			idx[i] = orig[m]
		}
		sort.Ints(idx)
		h := build(canon, members)
		if h.Name == "" {
			// No Observation names this Host: it is dropped (ADR 0008).
			dropped++
			continue
		}
		out = append(out, Merged{Host: h, Members: idx})
	}
	sort.SliceStable(out, func(i, j int) bool { return lessHost(out[i].Host, out[j].Host) })
	return out, dropped
}

// SortHosts puts Hosts in the order Hosts returns them.
func SortHosts(hosts []model.Host) {
	sort.SliceStable(hosts, func(i, j int) bool { return lessHost(hosts[i], hosts[j]) })
}

func lessHost(a, b model.Host) bool {
	ka, kb := hostKey(a), hostKey(b)
	if ka != kb {
		return ka < kb
	}
	// Distinct Hosts can share a key; break the tie on content so the order
	// never depends on which Observations were merged together. A Host is
	// plain data, so Marshal cannot fail.
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return string(ja) < string(jb)
}

// link is one key through which an Observation can link to others: an IP
// address, or its qualified name. kind decides how a shared key is treated.
type link struct{ key, kind string }

// links lists the distinct keys of o that can link it to other Observations:
// its IP addresses and, when it is qualified, its name. It is the one linking
// rule: cluster groups by it, and LinkKeys exposes it so the Cache's
// incremental rebuild follows the same links.
func links(o model.Observation) []link {
	seen := map[string]bool{}
	var out []link
	if o.Templated {
		// A Templated Observation links through its rendered Merge keys alone;
		// the kind of each comes from its value (ADR 0007).
		for _, k := range o.Keys {
			k = normName(k)
			if k == "" || seen[k] {
				continue
			}
			seen[k] = true
			kind := keyOther
			if a, ok := model.AddressOfKey(k); ok {
				kind = a.Kind
			}
			out = append(out, link{k, kind})
		}
		return out
	}
	for _, a := range o.Addresses {
		if ip, kind := ipKind(a); kind != "" && !seen[ip] {
			seen[ip] = true
			out = append(out, link{ip, kind})
		}
	}
	// Two Observations with the same qualified name are of one Host: Relbase
	// registers a database Host under the FQDN GCP derives for it, and shares
	// no IP with it. A short name such as web1
	// could be anyone's, so it links nothing. An IP literal is an address,
	// linked above when it is one. A qualified name is never an IP, so the
	// two kinds of key cannot collide.
	if n := normName(o.Name); qualification(n) >= 1 {
		out = append(out, link{n, model.KindName})
	}
	return out
}

// LinkKeys lists the keys through which o can link to other Observations: its
// IP addresses and, when qualified, its name. A new linking rule belongs in
// links.
func LinkKeys(o model.Observation) []string {
	var out []string
	for _, l := range links(o) {
		out = append(out, l.key)
	}
	return out
}

func hostKey(h model.Host) string {
	k := h.Name
	for _, s := range h.Sources {
		k += "\x00" + s.Source + "\x00" + s.Scope + "\x00" + s.Name
	}
	return k
}

// canonical returns a normalized copy of obs in a fixed order, so that every
// later step is independent of the caller's ordering, and for each result
// the index it had in the input.
func canonical(in []model.Observation) ([]model.Observation, []int) {
	type keyed struct {
		o model.Observation
		k string
		i int
	}
	ks := make([]keyed, len(in))
	for i, o := range in {
		o.Name = normName(o.Name)
		b, _ := json.Marshal(o) // map keys marshal sorted
		ks[i] = keyed{o, string(b), i}
	}
	sort.SliceStable(ks, func(i, j int) bool { return ks[i].k < ks[j].k })
	out := make([]model.Observation, len(ks))
	orig := make([]int, len(ks))
	for i, k := range ks {
		out[i], orig[i] = k.o, k.i
	}
	return out, orig
}

func normName(n string) string { return strings.TrimRight(strings.ToLower(strings.TrimSpace(n)), ".") }

func isIP(s string) bool {
	_, err := netip.ParseAddr(strings.Trim(s, "[]"))
	return err == nil
}

// shortName is the first DNS label; empty for IP-only names.
func shortName(n string) string {
	if n == "" || isIP(n) {
		return ""
	}
	if i := strings.IndexByte(n, '.'); i >= 0 {
		return n[:i]
	}
	return n
}

func shortConflict(a, b model.Observation) bool {
	sa, sb := shortName(a.Name), shortName(b.Name)
	return sa != "" && sb != "" && sa != sb
}

// ipKind classifies an address as internal or external, or "" when it is not
// an IP address.
func ipKind(a model.Address) (ip string, kind string) {
	p, err := netip.ParseAddr(strings.Trim(a.Value, "[]"))
	if err != nil {
		return "", ""
	}
	switch a.Kind {
	case model.KindInternal, model.KindExternal:
		return p.String(), a.Kind
	}
	if p.IsPrivate() || p.IsLoopback() || p.IsLinkLocalUnicast() {
		return p.String(), model.KindInternal
	}
	return p.String(), model.KindExternal
}

func ips(o model.Observation, want string) map[string]bool {
	out := map[string]bool{}
	for _, a := range o.Addresses {
		if ip, k := ipKind(a); k == want {
			out[ip] = true
		}
	}
	return out
}

func sharesInternal(a, b model.Observation) bool {
	ia := ips(a, model.KindInternal)
	for ip := range ips(b, model.KindInternal) {
		if ia[ip] {
			return true
		}
	}
	return false
}

func differentProjects(a, b model.Observation) bool {
	return a.SourceType == typeGCP && b.SourceType == typeGCP && a.Project != b.Project
}

// blocked reports whether two Observations may never share a Host, however
// they are linked.
func blocked(a, b model.Observation) bool {
	return shortConflict(a, b) || (differentProjects(a, b) && sharesInternal(a, b))
}

// cluster groups Observation indexes into Hosts. Observations are linked by
// shared keys (IPs and qualified names, see links); a link is applied only if
// no pair across the two groups is blocked. obs is canonically sorted, and
// links are applied in sorted order.
func cluster(obs []model.Observation) [][]int {
	parent := make([]int, len(obs))
	members := make([][]int, len(obs))
	for i := range obs {
		parent[i] = i
		members[i] = []int{i}
	}
	find := func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}

	type bucket struct {
		kind string
		idx  []int
	}
	buckets := map[string]*bucket{}
	for i, o := range obs {
		for _, l := range links(o) {
			b := buckets[l.key]
			if b == nil {
				b = &bucket{kind: l.kind}
				buckets[l.key] = b
			}
			b.idx = append(b.idx, i)
		}
	}
	keys := make([]string, 0, len(buckets))
	for k := range buckets {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, key := range keys {
		b := buckets[key]
		for x := 0; x < len(b.idx); x++ {
			for y := x + 1; y < len(b.idx); y++ {
				i, j := b.idx[x], b.idx[y]
				if !linkable(obs[i], obs[j], b.kind) {
					continue
				}
				ri, rj := find(i), find(j)
				if ri == rj {
					continue
				}
				ok := true
			check:
				for _, m := range members[ri] {
					for _, n := range members[rj] {
						if blocked(obs[m], obs[n]) {
							ok = false
							break check
						}
					}
				}
				if !ok {
					continue
				}
				if ri > rj {
					ri, rj = rj, ri
				}
				parent[rj] = ri
				members[ri] = append(members[ri], members[rj]...)
				members[rj] = nil
			}
		}
	}

	var out [][]int
	for i := range obs {
		if parent[i] == i {
			sort.Ints(members[i])
			out = append(out, members[i])
		}
	}
	return out
}

// linkable applies the pairwise merge rule for a shared key of the given kind.
func linkable(a, b model.Observation, kind string) bool {
	if shortConflict(a, b) {
		return false
	}
	// Internal addresses are only meaningful inside one network: names must
	// be compatible (equal short names or one side IP-only; shortConflict has
	// ruled out the rest) and two GCP projects never share a private range.
	if kind == model.KindInternal && differentProjects(a, b) {
		return false
	}
	// A shared qualified name (kind name) needs nothing more: equal names
	// cannot conflict on their short name, and the name says which Host.
	return true
}

// qualification orders names: more labels is more qualified; IP-only names
// are the least qualified.
func qualification(n string) int {
	if isIP(n) {
		return -1
	}
	return strings.Count(n, ".")
}

func build(obs []model.Observation, members []int) model.Host {
	ms := make([]model.Observation, len(members))
	for i, m := range members {
		ms[i] = obs[m]
	}

	// Display name (ADR 0008): a dotted name beats a short one, a short one beats
	// an IP-only one; within a class the earliest Source in Source order wins,
	// and alphabetical order breaks the tie inside one Source.
	display, best := "", nameRank{class: 3}
	for _, o := range ms {
		if o.Name == "" {
			continue
		}
		r := nameRank{class: nameClass(o.Name), order: o.SourceOrder, name: o.Name}
		if display == "" || r.less(best) {
			display, best = o.Name, r
		}
	}
	aliasSet := map[string]bool{}
	for _, o := range ms {
		if o.Name != display && o.Name != "" && !isIP(o.Name) {
			aliasSet[o.Name] = true
		}
	}
	// A qualified display name keeps its short name as an alias, so a short
	// name in ssh config still matches.
	if sn := shortName(display); sn != display && sn != "" {
		aliasSet[sn] = true
	}
	aliases := make([]string, 0, len(aliasSet))
	for a := range aliasSet {
		aliases = append(aliases, a)
	}
	sort.Strings(aliases)

	h := model.Host{Name: display, Aliases: aliases}

	// Addresses, ordered by kind preference, then the earliest Source in Source
	// order that has the Address, then value.
	addrOrder := map[model.Address]int{}
	for _, o := range ms {
		for _, a := range o.Addresses {
			cur, seen := addrOrder[a]
			if !seen {
				h.Addresses = append(h.Addresses, a)
			}
			if !seen || o.SourceOrder < cur {
				addrOrder[a] = o.SourceOrder
			}
		}
	}
	kindOrder := map[string]int{model.KindAnsibleHost: 0, model.KindInternal: 1, model.KindExternal: 2, model.KindName: 3}
	sort.SliceStable(h.Addresses, func(i, j int) bool {
		a, b := h.Addresses[i], h.Addresses[j]
		if kindOrder[a.Kind] != kindOrder[b.Kind] {
			return kindOrder[a.Kind] < kindOrder[b.Kind]
		}
		if addrOrder[a] != addrOrder[b] {
			return addrOrder[a] < addrOrder[b]
		}
		return a.Value < b.Value
	})
	if h.Addresses == nil {
		h.Addresses = []model.Address{}
		h.Unaddressed = true
	}

	labelSet := map[string]bool{}
	for _, o := range ms {
		for _, l := range o.Labels {
			labelSet[l] = true
		}
	}
	h.Labels = make([]string, 0, len(labelSet))
	for l := range labelSet {
		h.Labels = append(h.Labels, l)
	}
	sort.Strings(h.Labels)

	// Source tiles: inventory, chef, gcp, relbase, then Source name, Scope and
	// name, so the order is deterministic.
	bySource := append([]model.Observation{}, ms...)
	sort.SliceStable(bySource, func(i, j int) bool {
		a, b := bySource[i], bySource[j]
		ra, oka := tileOrder[a.SourceType]
		rb, okb := tileOrder[b.SourceType]
		if oka != okb {
			return oka
		}
		if ra != rb {
			return ra < rb
		}
		if a.Source != b.Source {
			return a.Source < b.Source
		}
		if a.Scope != b.Scope {
			return a.Scope < b.Scope
		}
		return a.Name < b.Name
	})
	for _, o := range bySource {
		h.Sources = append(h.Sources, model.Provenance{Source: o.Source, SourceType: o.SourceType, Scope: o.Scope,
			Name: o.Name, Addresses: o.Addresses, Labels: o.Labels, Attributes: o.Attributes, Rows: o.Rows, Keys: o.Keys})
	}
	return h
}

// nameRank orders the candidate display names of a Host: lowest wins.
type nameRank struct {
	class int // 0 dotted, 1 short, 2 IP-only
	order int
	name  string
}

func (a nameRank) less(b nameRank) bool {
	if a.class != b.class {
		return a.class < b.class
	}
	if a.order != b.order {
		return a.order < b.order
	}
	return a.name < b.name
}

func nameClass(n string) int {
	switch q := qualification(n); {
	case q >= 1:
		return 0
	case q == 0:
		return 1
	}
	return 2
}
