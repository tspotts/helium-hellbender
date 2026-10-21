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
	g.Environment, g.OS, g.SSHUser, g.SSHPort = "production", "debian", "gcpuser", 22
	g.Labels = []string{"env=production", "team=web"}
	c := chef("Web1.Corp.Example.com.", "10.0.0.1")
	c.Environment, c.OS = "prod", "ubuntu"
	c.Labels = []string{"chef-tag=web", "role=web"}
	c.Attributes = map[string]string{"run_list": "role[web]"}
	i := inv("web1.example.com", addr(model.KindAnsibleHost, "34.1.1.1"))
	i.Environment, i.SSHUser, i.SSHPort = "live", "admin", 2222
	i.Labels = []string{"group=web"}
	return []model.Observation{g, c, i}
}

func TestMergedHostFields(t *testing.T) {
	hosts := Hosts(mergedPair(), defaultPriority)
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
	t.Run("scalars follow Source priority", func(t *testing.T) {
		if h.Environment != "live" || h.OS != "ubuntu" || h.SSHUser != "admin" || h.SSHPort != 2222 {
			t.Errorf("scalars = %q %q %q %d", h.Environment, h.OS, h.SSHUser, h.SSHPort)
		}
	})
	t.Run("all values kept with provenance, highest priority first", func(t *testing.T) {
		var got []string
		for _, o := range h.Observed["environment"] {
			got = append(got, o.Value+"@"+o.Provenance.Source)
		}
		want := []string{"live@inv", "prod@chef", "production@gcp-p1"}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("environment observed = %v, want %v", got, want)
		}
	})
	t.Run("labels are one sorted set", func(t *testing.T) {
		want := []string{"chef-tag=web", "env=production", "group=web", "role=web", "team=web"}
		if !reflect.DeepEqual(h.Labels, want) {
			t.Errorf("labels = %v", h.Labels)
		}
	})
	t.Run("sources list every Observation in priority order", func(t *testing.T) {
		var got []string
		for _, s := range h.Sources {
			got = append(got, s.SourceType)
		}
		if want := []string{"inventory", "chef", "gcp"}; !reflect.DeepEqual(got, want) {
			t.Errorf("sources = %v", got)
		}
		if h.Sources[1].Attributes["run_list"] != "role[web]" {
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

func TestSourcePriorityIsConfigurable(t *testing.T) {
	hosts := Hosts(mergedPair(), []string{"gcp", "chef", "inventory"})
	if h := hosts[0]; h.Environment != "production" || h.SSHUser != "gcpuser" || h.SSHPort != 22 {
		t.Fatalf("got %q %q %d", h.Environment, h.SSHUser, h.SSHPort)
	}
}

func TestUnaddressedHost(t *testing.T) {
	h := Hosts([]model.Observation{chef("Node-1", "")}, defaultPriority)[0]
	if !h.Unaddressed || h.Name != "node-1" || len(h.Addresses) != 0 {
		t.Fatalf("%+v", h)
	}
}

func TestIPOnlyInventoryNameIsNotAnAlias(t *testing.T) {
	obs := []model.Observation{inv("10.0.0.1", addr(model.KindName, "10.0.0.1")), gcp("p1", "web1", "10.0.0.1", "")}
	h := Hosts(obs, defaultPriority)[0]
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
	want := Hosts(obs, defaultPriority)
	rng := rand.New(rand.NewSource(1))
	for i := 0; i < 300; i++ {
		shuffled := append([]model.Observation{}, obs...)
		rng.Shuffle(len(shuffled), func(a, b int) { shuffled[a], shuffled[b] = shuffled[b], shuffled[a] })
		if got := Hosts(shuffled, defaultPriority); !reflect.DeepEqual(got, want) {
			t.Fatalf("order changed the result on iteration %d:\n got %v\nwant %v", i, names(got), names(want))
		}
	}
}
