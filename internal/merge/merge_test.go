package merge

import (
	"reflect"
	"sort"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
)

func addr(kind, v string) model.Address { return model.Address{Kind: kind, Value: v} }

// keyed sets o's Merge keys as the Template engine would for a Source that
// keys on its IP addresses and its qualified name: each IP address, and the
// name when it has a dot and is not an IP.
func keyed(o model.Observation) model.Observation {
	o.Keys = nil
	for _, a := range o.Addresses {
		if k, ok := model.AddressOfKey(a.Value); ok && k.Kind != model.KindName {
			o.Keys = append(o.Keys, a.Value)
		}
	}
	if k, ok := model.AddressOfKey(o.Name); ok && k.Kind == model.KindName {
		o.Keys = append(o.Keys, o.Name)
	}
	return o
}

func gcp(project, name, internal, external string) model.Observation {
	o := model.Observation{Source: "gcp-" + project, SourceType: "gcp", Scope: project, Project: project, Name: name}
	if internal != "" {
		o.Addresses = append(o.Addresses, addr(model.KindInternal, internal))
	}
	if external != "" {
		o.Addresses = append(o.Addresses, addr(model.KindExternal, external))
	}
	return keyed(o)
}

func chef(name, ip string) model.Observation {
	o := model.Observation{Source: "chef", SourceType: "chef", Scope: "server", Name: name}
	if ip != "" {
		o.Addresses = []model.Address{addr(model.KindInternal, ip)}
	}
	return keyed(o)
}

func inv(name string, addrs ...model.Address) model.Observation {
	return keyed(model.Observation{Source: "inv", SourceType: "inventory", Scope: "/inv.ini", Name: name, Addresses: addrs})
}

func names(hosts []model.Host) []string {
	var out []string
	for _, h := range hosts {
		out = append(out, h.Name)
	}
	sort.Strings(out)
	return out
}

func TestMergeGolden(t *testing.T) {
	tests := []struct {
		name string
		obs  []model.Observation
		want []string // host display names, sorted
	}{
		{"single observation", []model.Observation{chef("a.example.com", "10.0.0.1")}, []string{"a.example.com"}},
		{"shared external IP merges",
			[]model.Observation{gcp("p1", "web1", "10.0.0.1", "34.1.1.1"), inv("web1.example.com", addr(model.KindExternal, "34.1.1.1"))},
			[]string{"web1.example.com"}},
		{"shared external IP with conflicting short names stays apart",
			[]model.Observation{gcp("p1", "web1", "10.0.0.1", "34.1.1.1"), gcp("p2", "db1", "10.9.0.1", "34.1.1.1")},
			[]string{"db1", "web1"}},
		{"external IP merges when one side is IP-only",
			[]model.Observation{gcp("p1", "web1", "10.0.0.1", "34.1.1.1"), inv("34.1.1.1", addr(model.KindName, "34.1.1.1"))},
			[]string{"web1"}},
		{"internal IP merges on equal short names",
			[]model.Observation{chef("web1.corp.example.com", "10.0.0.1"), gcp("p1", "web1", "10.0.0.1", "")},
			[]string{"web1.corp.example.com"}},
		{"internal IP with different short names stays apart",
			[]model.Observation{chef("web1.corp.example.com", "10.0.0.1"), gcp("p1", "db1", "10.0.0.1", "")},
			[]string{"db1", "web1.corp.example.com"}},
		{"internal IP merges when one side is IP-only",
			[]model.Observation{inv("10.0.0.1", addr(model.KindName, "10.0.0.1")), gcp("p1", "web1", "10.0.0.1", "")},
			[]string{"web1"}},
		{"same internal IP in two GCP projects stays apart",
			[]model.Observation{gcp("p1", "web1", "10.0.0.1", ""), gcp("p2", "web1", "10.0.0.1", "")},
			[]string{"web1", "web1"}},
		{"IP-only entry does not bridge two GCP projects",
			[]model.Observation{gcp("p1", "web1", "10.0.0.1", ""), gcp("p2", "web1", "10.0.0.1", ""), inv("10.0.0.1", addr(model.KindName, "10.0.0.1"))},
			[]string{"web1", "web1"}},
		{"transitive merge through shared addresses",
			[]model.Observation{
				gcp("p1", "web1", "10.0.0.1", "34.1.1.1"),
				inv("web1.example.com", addr(model.KindExternal, "34.1.1.1")),
				chef("web1.corp.example.com", "10.0.0.1")},
			[]string{"web1.corp.example.com"}},
		{"unaddressed node stays its own Host",
			[]model.Observation{chef("node-1", ""), chef("node-2", "10.0.0.2")},
			[]string{"node-1", "node-2"}},
		{"IP-only inventory entry is named by its IP",
			[]model.Observation{inv("10.1.2.3", addr(model.KindName, "10.1.2.3"))},
			[]string{"10.1.2.3"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := names(Hosts(tt.obs))
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("hosts = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestChefFQDNBeatsGCPInternalNameAsDisplay(t *testing.T) {
	g := gcp("p1", "web1.us-central1-a.c.p1.internal", "10.0.0.1", "")
	c := chef("web1.corp.example.com", "10.0.0.1")
	for _, obs := range [][]model.Observation{{g, c}, {c, g}} {
		hs := Hosts(obs)
		if len(hs) != 1 || hs[0].Name != "web1.corp.example.com" {
			t.Fatalf("hosts = %v", names(hs))
		}
		if want := []string{"web1", "web1.us-central1-a.c.p1.internal"}; !reflect.DeepEqual(hs[0].Aliases, want) {
			t.Errorf("aliases = %v, want %v", hs[0].Aliases, want)
		}
	}
}

func TestGCPFQDNIsDisplayWhenOnlyOtherNameIsShort(t *testing.T) {
	hs := Hosts([]model.Observation{
		gcp("p1", "web1.us-central1-a.c.p1.internal", "10.0.0.1", ""),
		chef("web1", "10.0.0.1"),
	})
	if len(hs) != 1 || hs[0].Name != "web1.us-central1-a.c.p1.internal" {
		t.Fatalf("hosts = %v", names(hs))
	}
	if !reflect.DeepEqual(hs[0].Aliases, []string{"web1"}) {
		t.Errorf("aliases = %v", hs[0].Aliases)
	}
}

func TestShortOnlyHostGetsNoSelfAlias(t *testing.T) {
	hs := Hosts([]model.Observation{inv("web1")})
	if len(hs[0].Aliases) != 0 {
		t.Errorf("aliases = %v", hs[0].Aliases)
	}
}
