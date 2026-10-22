package merge

import (
	"reflect"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
)

// relbase is a Relbase Observation: named by the row's host FQDN, with that
// name as its one Address and no IPs, so only its name can link it.
func relbase(name string) model.Observation {
	return model.Observation{Source: "relbase", SourceType: "relbase", Scope: "relbase", Name: name,
		Addresses: []model.Address{addr(model.KindName, name)}}
}

// The two sides of one database, as GCP and Relbase both name them.
const (
	certsA = "devdbcerts001a.us-central1-a.c.etsy-mysql-dev.internal"
	certsB = "devdbcerts001b.us-central1-c.c.etsy-mysql-dev.internal"
)

func reversed(obs []model.Observation) []model.Observation {
	out := make([]model.Observation, len(obs))
	for i, o := range obs {
		out[len(obs)-1-i] = o
	}
	return out
}

// Relbase and GCP share no IP: they meet only through the machine's FQDN.
func TestEqualQualifiedNamesLinkWithoutASharedIP(t *testing.T) {
	g := gcp("etsy-mysql-dev", certsB, "10.248.0.5", "")
	hs := Hosts([]model.Observation{g, relbase(certsB)})
	if len(hs) != 1 || hs[0].Name != certsB {
		t.Fatalf("hosts = %v, want one Host named %s", names(hs), certsB)
	}
	h := hs[0]
	if len(h.Sources) != 2 || h.Sources[0].SourceType != "gcp" || h.Sources[1].SourceType != "relbase" {
		t.Errorf("sources = %+v, want a gcp and a relbase tile", h.Sources)
	}
	if h.Unaddressed || len(h.Addresses) != 2 || h.Addresses[0].Value != "10.248.0.5" || h.Addresses[1].Value != certsB {
		t.Errorf("addresses = %+v, want GCP's IP then the name", h.Addresses)
	}
	if !reflect.DeepEqual(h.Aliases, []string{"devdbcerts001b"}) {
		t.Errorf("aliases = %v", h.Aliases)
	}
}

func TestNameLinkNeedsAnEqualQualifiedName(t *testing.T) {
	tests := []struct {
		name string
		obs  []model.Observation
		want []string // Host display names, sorted
	}{
		{"equal qualified names link",
			[]model.Observation{relbase(certsB), chef(certsB, "")}, []string{certsB}},
		{"names are normalized before they are compared",
			[]model.Observation{relbase(certsB), chef("DevDbCerts001B.us-central1-c.c.etsy-mysql-dev.internal.", "")}, []string{certsB}},
		{"equal short names do not link",
			[]model.Observation{inv("web1"), chef("web1", "")}, []string{"web1", "web1"}},
		{"equal IP-only names do not link by name",
			[]model.Observation{inv("10.0.0.1"), chef("10.0.0.1", "")}, []string{"10.0.0.1", "10.0.0.1"}},
		{"the A and B sides of a database are two Hosts",
			[]model.Observation{gcp("etsy-mysql-dev", certsB, "10.248.0.5", ""), relbase(certsA), relbase(certsB)}, []string{certsA, certsB}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Hosts(tt.obs)
			if n := names(got); !reflect.DeepEqual(n, tt.want) {
				t.Fatalf("hosts = %v, want %v", n, tt.want)
			}
			if again := Hosts(reversed(tt.obs)); !reflect.DeepEqual(again, got) {
				t.Errorf("result depends on Observation order:\n %+v\n %+v", got, again)
			}
		})
	}
}

// Source tiles sort inventory, chef, gcp, relbase, whatever order the
// Observations arrive in.
func TestSourceTilesSortInventoryChefGCPRelbase(t *testing.T) {
	obs := []model.Observation{
		relbase(certsB),
		gcp("etsy-mysql-dev", certsB, "10.248.0.5", ""),
		chef(certsB, "10.248.0.5"),
		inv(certsB, addr(model.KindAnsibleHost, "10.248.0.5")),
	}
	for _, in := range [][]model.Observation{obs, reversed(obs)} {
		hs := Hosts(in)
		if len(hs) != 1 {
			t.Fatalf("hosts = %v", names(hs))
		}
		var got []string
		for _, s := range hs[0].Sources {
			got = append(got, s.SourceType)
		}
		if want := []string{"inventory", "chef", "gcp", "relbase"}; !reflect.DeepEqual(got, want) {
			t.Errorf("tile order = %v, want %v", got, want)
		}
	}
}

// A name link and an IP link chain: the inventory shares its IP with GCP and
// its name with Relbase, so all three are one Host, named by the registered
// FQDN rather than GCP's internal DNS name.
func TestNameAndIPLinksMergeTransitively(t *testing.T) {
	g := gcp("p1", "db1.us-central1-a.c.p1.internal", "10.0.0.1", "")
	i := inv("db1.db.example.com", addr(model.KindAnsibleHost, "10.0.0.1"))
	r := relbase("db1.db.example.com")
	for _, obs := range [][]model.Observation{{g, i, r}, {r, g, i}} {
		hs := Hosts(obs)
		if len(hs) != 1 || hs[0].Name != "db1.db.example.com" || len(hs[0].Sources) != 3 {
			t.Fatalf("hosts = %v, sources = %d", names(hs), len(hs[0].Sources))
		}
	}
}
