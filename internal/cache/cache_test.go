package cache

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/tspotts/helium-hellbender/internal/model"
)

func open(t *testing.T) (*Cache, string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "cache.db")
	c, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c, p
}

func ob(src, typ, scope, name, env string, addrs ...model.Address) model.Observation {
	return model.Observation{Source: src, SourceType: typ, Scope: scope, Name: name, Environment: env, Addresses: addrs}
}

var now = time.Unix(1_700_000_000, 0)

func hostNames(t *testing.T, c *Cache) []string {
	t.Helper()
	hs, err := c.Hosts()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, h := range hs {
		out = append(out, h.Name)
	}
	return out
}

func eq(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func ip(v string) model.Address { return model.Address{Kind: model.KindInternal, Value: v} }

func TestHostsAreRebuiltAcrossScopesInEachApply(t *testing.T) {
	c, _ := open(t)
	if err := c.ApplyScope("inv", "/a.ini", model.StatusOK, "", []model.Observation{ob("inv", "inventory", "/a.ini", "web1.example.com", "", ip("10.0.0.1"))}, now); err != nil {
		t.Fatal(err)
	}
	if got := hostNames(t, c); !eq(got, []string{"web1.example.com"}) {
		t.Fatalf("after first scope: %v", got)
	}

	// A second Scope observing the same machine merges into the existing Host.
	if err := c.ApplyScope("chef", "srv", model.StatusOK, "", []model.Observation{ob("chef", "chef", "srv", "web1", "prod", ip("10.0.0.1"))}, now); err != nil {
		t.Fatal(err)
	}
	hs, _ := c.Hosts()
	if len(hs) != 1 || len(hs[0].Sources) != 2 || hs[0].Environment != "prod" {
		t.Fatalf("after second scope: %+v", hs)
	}

	// The machine vanishing from one Scope leaves the other's Host.
	if err := c.ApplyScope("inv", "/a.ini", model.StatusOK, "", nil, now); err != nil {
		t.Fatal(err)
	}
	hs, _ = c.Hosts()
	if len(hs) != 1 || hs[0].Name != "web1" || len(hs[0].Sources) != 1 {
		t.Fatalf("after vanish: %+v", hs)
	}
}

func TestFailedScopeKeepsItsHosts(t *testing.T) {
	c, _ := open(t)
	c.ApplyScope("inv", "/a.ini", model.StatusOK, "", []model.Observation{ob("inv", "inventory", "/a.ini", "a", "", ip("10.0.0.1"))}, now)
	c.ApplyScope("inv", "/a.ini", model.StatusFailed, "boom", nil, now)
	if got := hostNames(t, c); !eq(got, []string{"a"}) {
		t.Fatalf("hosts = %v", got)
	}
}

func TestPruneScopesRebuildsHosts(t *testing.T) {
	c, _ := open(t)
	c.ApplyScope("inv", "/a.ini", model.StatusOK, "", []model.Observation{ob("inv", "inventory", "/a.ini", "a", "", ip("10.0.0.1"))}, now)
	c.ApplyScope("inv", "/b.ini", model.StatusOK, "", []model.Observation{ob("inv", "inventory", "/b.ini", "b", "", ip("10.0.0.2"))}, now)
	if err := c.PruneScopes("inv", []string{"/b.ini"}); err != nil {
		t.Fatal(err)
	}
	if got := hostNames(t, c); !eq(got, []string{"b"}) {
		t.Fatalf("hosts = %v", got)
	}
}

func TestMaterializedHostsFollowSourcePriorityChange(t *testing.T) {
	c, p := open(t)
	c.ApplyScope("inv", "/a.ini", model.StatusOK, "", []model.Observation{ob("inv", "inventory", "/a.ini", "a", "live", ip("10.0.0.1"))}, now)
	c.ApplyScope("gcp", "p1", model.StatusOK, "", []model.Observation{ob("gcp", "gcp", "p1", "a", "production", ip("10.0.0.1"))}, now)
	if hs, _ := c.Hosts(); hs[0].Environment != "live" {
		t.Fatalf("default priority: %+v", hs[0])
	}
	c.Close()

	c2, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	c2.SetPriority([]string{"gcp", "inventory"})
	hs, err := c2.Hosts()
	if err != nil {
		t.Fatal(err)
	}
	if hs[0].Environment != "production" {
		t.Fatalf("new priority not applied: %+v", hs[0])
	}
}
