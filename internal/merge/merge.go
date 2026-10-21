// Package merge derives Hosts from Observations. It is a pure, deterministic
// function: the result does not depend on the order of the Observations.
package merge

import (
	"encoding/json"
	"net/netip"
	"sort"
	"strconv"
	"strings"

	"github.com/tspotts/helium-hellbender/internal/model"
)

// DefaultPriority is the default Source priority, by Source type.
var DefaultPriority = []string{"inventory", "chef", "gcp"}

const typeGCP = "gcp"

// Merged is one Host with the indexes, into the slice given to Merge, of the
// Observations it was built from.
type Merged struct {
	Host    model.Host
	Members []int
}

// Hosts merges Observations into Hosts. priority lists Source types, most
// preferred first, and decides which value wins a scalar conflict.
func Hosts(obs []model.Observation, priority []string) []model.Host {
	ms := Merge(obs, priority)
	hosts := make([]model.Host, len(ms))
	for i, m := range ms {
		hosts[i] = m.Host
	}
	return hosts
}

// Merge is Hosts that also reports which Observations make up each Host, in
// the same order as Hosts.
func Merge(obs []model.Observation, priority []string) []Merged {
	if len(priority) == 0 {
		priority = DefaultPriority
	}
	rank := map[string]int{}
	for i, t := range priority {
		rank[t] = i
	}

	canon, orig := canonical(obs)
	clusters := cluster(canon)

	out := make([]Merged, 0, len(clusters))
	for _, members := range clusters {
		idx := make([]int, len(members))
		for i, m := range members {
			idx[i] = orig[m]
		}
		sort.Ints(idx)
		out = append(out, Merged{Host: build(canon, members, rank), Members: idx})
	}
	sort.SliceStable(out, func(i, j int) bool { return lessHost(out[i].Host, out[j].Host) })
	return out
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

// link is an IP address of an Observation that can link it to others, with
// the kind that decides how a shared address is treated.
type link struct{ ip, kind string }

// links lists the distinct IP addresses of o that can link it to other
// Observations. It is the one linking rule: cluster groups by it, and LinkIPs
// exposes it so the Cache's incremental rebuild follows the same links.
func links(o model.Observation) []link {
	seen := map[string]bool{}
	var out []link
	for _, a := range o.Addresses {
		if ip, kind := ipKind(a); kind != "" && !seen[ip] {
			seen[ip] = true
			out = append(out, link{ip, kind})
		}
	}
	return out
}

// LinkIPs lists the IP addresses through which o can link to other
// Observations. A new linking rule belongs in links.
func LinkIPs(o model.Observation) []string {
	var out []string
	for _, l := range links(o) {
		out = append(out, l.ip)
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
// shared IPs; a link is applied only if no pair across the two groups is
// blocked. obs is canonically sorted, and links are applied in sorted order.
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
			b := buckets[l.ip]
			if b == nil {
				b = &bucket{kind: l.kind}
				buckets[l.ip] = b
			}
			b.idx = append(b.idx, i)
		}
	}
	keys := make([]string, 0, len(buckets))
	for k := range buckets {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, ip := range keys {
		b := buckets[ip]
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

// linkable applies the pairwise merge rule for a shared IP of the given kind.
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

func build(obs []model.Observation, members []int, rank map[string]int) model.Host {
	ms := make([]model.Observation, len(members))
	for i, m := range members {
		ms[i] = obs[m]
	}

	// Display name: most qualified, then longest, then alphabetical. A GCP
	// internal DNS name only resolves inside GCP, so it is the display name
	// only when no other Source knows a qualified name.
	cands := ms
	var others []model.Observation
	for _, o := range ms {
		if o.SourceType != typeGCP && qualification(o.Name) >= 1 {
			others = append(others, o)
		}
	}
	if len(others) > 0 {
		cands = others
	}
	display := cands[0].Name
	for _, o := range cands[1:] {
		qa, qb := qualification(o.Name), qualification(display)
		if qa > qb || (qa == qb && (len(o.Name) > len(display) || (len(o.Name) == len(display) && o.Name < display))) {
			display = o.Name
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

	// Addresses, ordered by kind preference then value.
	seenAddr := map[model.Address]bool{}
	for _, o := range ms {
		for _, a := range o.Addresses {
			if !seenAddr[a] {
				seenAddr[a] = true
				h.Addresses = append(h.Addresses, a)
			}
		}
	}
	kindOrder := map[string]int{model.KindAnsibleHost: 0, model.KindInternal: 1, model.KindExternal: 2, model.KindName: 3}
	sort.SliceStable(h.Addresses, func(i, j int) bool {
		a, b := h.Addresses[i], h.Addresses[j]
		if kindOrder[a.Kind] != kindOrder[b.Kind] {
			return kindOrder[a.Kind] < kindOrder[b.Kind]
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

	// Provenance and scalars: Source priority decides, ties broken by Source
	// name, Scope and name so the outcome is deterministic.
	byPriority := append([]model.Observation{}, ms...)
	sort.SliceStable(byPriority, func(i, j int) bool {
		a, b := byPriority[i], byPriority[j]
		ra, oka := rank[a.SourceType]
		rb, okb := rank[b.SourceType]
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
	prov := func(o model.Observation) model.Provenance {
		return model.Provenance{Source: o.Source, SourceType: o.SourceType, Scope: o.Scope, Name: o.Name,
			Addresses: o.Addresses, Labels: o.Labels, Attributes: o.Attributes}
	}
	for _, o := range byPriority {
		h.Sources = append(h.Sources, prov(o))
	}

	h.Observed = map[string][]model.Observed{}
	add := func(field, value string, o model.Observation) {
		if value != "" {
			h.Observed[field] = append(h.Observed[field], model.Observed{Value: value, Provenance: prov(o)})
		}
	}
	for _, o := range byPriority {
		add("environment", o.Environment, o)
		add("os", o.OS, o)
		add("ssh_user", o.SSHUser, o)
		if o.SSHPort != 0 {
			add("ssh_port", strconv.Itoa(o.SSHPort), o)
		}
	}
	if len(h.Observed) == 0 {
		h.Observed = nil
	}
	for _, o := range byPriority {
		if h.Environment == "" {
			h.Environment = o.Environment
		}
		if h.OS == "" {
			h.OS = o.OS
		}
		if h.SSHUser == "" {
			h.SSHUser = o.SSHUser
		}
		if h.SSHPort == 0 {
			h.SSHPort = o.SSHPort
		}
		for k, v := range o.Attributes {
			if h.Attributes == nil {
				h.Attributes = map[string]string{}
			}
			if _, ok := h.Attributes[k]; !ok {
				h.Attributes[k] = v
			}
		}
	}
	return h
}
