package merge

import (
	"math/rand"
	"reflect"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
)

// mergedPair is one machine seen by all three Source types.
func mergedPair() []model.Observation {
	g := gcp("p1", "web1", "10.0.0.1", "34.1.1.1")
	g.Labels = []string{"env=production", "team=web"}
	c := chef("Web1.Corp.Example.com.", "10.0.0.1")
	c.Labels = []string{"chef-tag=web", "role=web"}
	c.Attributes = map[string]model.Values{"run_list": {"role[web]"}}
	i := inv("web1.example.com", addr(model.KindAnsibleHost, "34.1.1.1"))
	i.Attributes = map[string]model.Values{"ansible_user": {"admin"}, "environment": {"live"}}
	i.Labels = []string{"group=web"}
	return []model.Observation{g, c, i}
}

func TestMergedHostFields(t *testing.T) {
	hosts := Hosts(mergedPair())
	if len(hosts) != 1 {
		t.Fatalf("want one Host, got %v", names(hosts))
	}
	h := hosts[0]

	t.Run("display name is most qualified, normalized; others are aliases", func(t *testing.T) {
		if h.Name != "web1.corp.example.com" {
			t.Errorf("name = %q", h.Name)
		}
		if want := []string{"web1", "web1.example.com"}; !reflect.DeepEqual(h.Aliases, want) {
			t.Errorf("aliases = %v, want %v", h.Aliases, want)
		}
	})
	t.Run("each Source keeps its own Attributes, never merged", func(t *testing.T) {
		for _, src := range h.Sources {
			switch src.SourceType {
			case "inventory":
				if src.Attributes["ansible_user"].String() != "admin" || src.Attributes["environment"].String() != "live" {
					t.Errorf("inventory attributes = %v", src.Attributes)
				}
			case "chef":
				if src.Attributes["run_list"].String() != "role[web]" || src.Attributes["ansible_user"].String() != "" {
					t.Errorf("chef attributes = %v", src.Attributes)
				}
			}
		}
	})
	t.Run("labels are one sorted set", func(t *testing.T) {
		want := []string{"chef-tag=web", "env=production", "group=web", "role=web", "team=web"}
		if !reflect.DeepEqual(h.Labels, want) {
			t.Errorf("labels = %v", h.Labels)
		}
	})
	t.Run("sources list every Observation in tile order", func(t *testing.T) {
		var got []string
		for _, s := range h.Sources {
			got = append(got, s.SourceType)
		}
		if want := []string{"inventory", "chef", "gcp"}; !reflect.DeepEqual(got, want) {
			t.Errorf("sources = %v", got)
		}
		if h.Sources[1].Attributes["run_list"].String() != "role[web]" {
			t.Errorf("per-Source attributes lost: %+v", h.Sources[1])
		}
	})
	t.Run("sources keep their own addresses and labels", func(t *testing.T) {
		gcpSrc := h.Sources[2]
		if want := []model.Address{addr(model.KindInternal, "10.0.0.1"), addr(model.KindExternal, "34.1.1.1")}; !reflect.DeepEqual(gcpSrc.Addresses, want) {
			t.Errorf("gcp addresses = %v", gcpSrc.Addresses)
		}
		if want := []string{"env=production", "team=web"}; !reflect.DeepEqual(gcpSrc.Labels, want) {
			t.Errorf("gcp labels = %v", gcpSrc.Labels)
		}
		if want := []string{"group=web"}; !reflect.DeepEqual(h.Sources[0].Labels, want) {
			t.Errorf("inventory labels = %v", h.Sources[0].Labels)
		}
	})
	t.Run("addresses ordered by kind: ansible_host, internal, external", func(t *testing.T) {
		want := []model.Address{addr(model.KindAnsibleHost, "34.1.1.1"), addr(model.KindInternal, "10.0.0.1"), addr(model.KindExternal, "34.1.1.1")}
		if !reflect.DeepEqual(h.Addresses, want) {
			t.Errorf("addresses = %v", h.Addresses)
		}
	})
}

func TestSourceOrderIsFixedThenSourceScopeName(t *testing.T) {
	obs := []model.Observation{
		gcp("p2", "web1", "10.0.0.2", "34.1.1.1"),
		gcp("p1", "web1", "10.0.0.1", "34.1.1.1"),
		chef("web1", "10.0.0.1"),
		inv("web1", addr(model.KindAnsibleHost, "34.1.1.1")),
	}
	hosts := Hosts(obs)
	if len(hosts) != 1 {
		t.Fatalf("want one Host, got %v", names(hosts))
	}
	var got []string
	for _, s := range hosts[0].Sources {
		got = append(got, s.SourceType+"/"+s.Scope)
	}
	want := []string{"inventory/" + obs[3].Scope, "chef/" + obs[2].Scope, "gcp/p1", "gcp/p2"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("sources = %v, want %v", got, want)
	}
}

func TestUnaddressedHost(t *testing.T) {
	h := Hosts([]model.Observation{chef("Node-1", "")})[0]
	if !h.Unaddressed || h.Name != "node-1" || len(h.Addresses) != 0 {
		t.Fatalf("%+v", h)
	}
}

func TestIPOnlyInventoryNameIsNotAnAlias(t *testing.T) {
	obs := []model.Observation{inv("10.0.0.1", addr(model.KindName, "10.0.0.1")), gcp("p1", "web1", "10.0.0.1", "")}
	h := Hosts(obs)[0]
	if h.Name != "web1" || len(h.Aliases) != 0 {
		t.Fatalf("%+v", h)
	}
}

// Merge output must not depend on the order Observations are given.
func TestMergeIsIndependentOfObservationOrder(t *testing.T) {
	obs := mergedPair()
	obs = append(obs,
		gcp("p2", "web1", "10.0.0.1", ""),
		gcp("p3", "web1", "10.0.0.1", ""),
		inv("10.0.0.1", addr(model.KindName, "10.0.0.1")),
		gcp("p1", "db1", "10.0.0.9", "34.1.1.9"),
		inv("db1.example.com", addr(model.KindAnsibleHost, "34.1.1.9")),
		chef("nat-a", "10.5.5.5"), chef("nat-b", "10.5.5.5"),
		gcp("p4", "api", "10.7.7.7", "35.0.0.1"), gcp("p5", "other", "10.8.8.8", "35.0.0.1"),
		inv("35.0.0.1", addr(model.KindName, "35.0.0.1")),
		chef("lonely", ""),
	)
	want := Hosts(obs)
	rng := rand.New(rand.NewSource(1))
	for i := 0; i < 300; i++ {
		shuffled := append([]model.Observation{}, obs...)
		rng.Shuffle(len(shuffled), func(a, b int) { shuffled[a], shuffled[b] = shuffled[b], shuffled[a] })
		if got := Hosts(shuffled); !reflect.DeepEqual(got, want) {
			t.Fatalf("order changed the result on iteration %d:\n got %v\nwant %v", i, names(got), names(want))
		}
	}
}
