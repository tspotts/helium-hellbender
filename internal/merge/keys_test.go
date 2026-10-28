package merge

import (
	"reflect"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
)

// tpl is an Observation as the Template engine produces it.
func tpl(source string, order int, name string, keys ...string) model.Observation {
	o := model.Observation{Source: source, SourceType: "inventory", SourceOrder: order, Scope: "s", Name: name, Templated: true, Keys: keys}
	for _, k := range keys {
		if a, ok := model.AddressOfKey(k); ok {
			o.Addresses = append(o.Addresses, a)
		}
	}
	return o
}

func TestObservationsSharingAnyRenderedKeyAreOneHost(t *testing.T) {
	hosts := Hosts([]model.Observation{
		tpl("a", 0, "web1", "i-0abc", "10.0.0.1"),
		tpl("b", 1, "web1", "i-0abc"),
		tpl("c", 2, "web1", "i-0zzz"),
	})
	if len(hosts) != 2 {
		t.Fatalf("hosts = %d, want 2 (a and b share i-0abc): %+v", len(hosts), hosts)
	}
}

func TestATemplatedObservationLinksOnlyThroughItsKeys(t *testing.T) {
	// Same qualified name and no key: nothing links them.
	hosts := Hosts([]model.Observation{
		tpl("a", 0, "web1.example.com"),
		tpl("b", 1, "web1.example.com"),
	})
	if len(hosts) != 2 {
		t.Errorf("hosts = %d, want 2: keys = [] links nothing", len(hosts))
	}
}

func TestTheBuiltInMergeGuardsStillApplyToSharedKeys(t *testing.T) {
	// Different short names never merge, whatever the key says.
	hosts := Hosts([]model.Observation{
		tpl("a", 0, "web1", "i-0abc"),
		tpl("b", 1, "db1", "i-0abc"),
	})
	if len(hosts) != 2 {
		t.Errorf("different short names merged: %+v", hosts)
	}
	// Two GCP projects never share a private IP.
	g1 := tpl("g", 0, "vm", "10.0.0.1")
	g1.SourceType, g1.Project = "gcp", "p1"
	g2 := tpl("g", 0, "vm", "10.0.0.1")
	g2.SourceType, g2.Project = "gcp", "p2"
	if hosts := Hosts([]model.Observation{g1, g2}); len(hosts) != 2 {
		t.Errorf("GCP projects merged on a private IP: %+v", hosts)
	}
}

func TestDisplayNameIsADottedNameFromTheEarliestSource(t *testing.T) {
	// The later Source has more dots; the earlier one still wins.
	hosts := Hosts([]model.Observation{
		tpl("late", 3, "web1.us-central1-a.c.p.internal", "10.0.0.1"),
		tpl("early", 1, "web1.corp.example.com", "10.0.0.1"),
		tpl("none", 0, "web1", "10.0.0.1"),
	})
	if len(hosts) != 1 || hosts[0].Name != "web1.corp.example.com" {
		t.Fatalf("hosts = %+v", hosts)
	}
	if !reflect.DeepEqual(hosts[0].Aliases, []string{"web1", "web1.us-central1-a.c.p.internal"}) {
		t.Errorf("aliases = %v", hosts[0].Aliases)
	}
}

func TestInOneSourceTheAlphabeticallyFirstDottedNameWins(t *testing.T) {
	hosts := Hosts([]model.Observation{
		tpl("a", 0, "web1.b.example.com", "10.0.0.1"),
		tpl("a", 0, "web1.a.example.com", "10.0.0.1"),
	})
	if len(hosts) != 1 || hosts[0].Name != "web1.a.example.com" {
		t.Errorf("hosts = %+v", hosts)
	}
}

func TestAShortNameBeatsAnIPOnlyName(t *testing.T) {
	hosts := Hosts([]model.Observation{
		tpl("a", 0, "10.0.0.1", "10.0.0.1"),
		tpl("b", 1, "web1", "10.0.0.1"),
	})
	if len(hosts) != 1 || hosts[0].Name != "web1" {
		t.Errorf("hosts = %+v", hosts)
	}
}

func TestAHostNoObservationNamesIsDropped(t *testing.T) {
	hosts := Hosts([]model.Observation{
		tpl("a", 0, "", "10.0.0.1"),
		tpl("a", 0, "web2", "10.0.0.2"),
	})
	if len(hosts) != 1 || hosts[0].Name != "web2" {
		t.Errorf("hosts = %+v, want only web2", hosts)
	}
	// An unnamed Observation still contributes its keys to a named Host.
	hosts = Hosts([]model.Observation{
		tpl("a", 0, "", "10.0.0.1"),
		tpl("b", 1, "web1", "10.0.0.1"),
	})
	if len(hosts) != 1 || hosts[0].Name != "web1" || len(hosts[0].Sources) != 2 {
		t.Errorf("hosts = %+v", hosts)
	}
}

func TestAddressesOfOneKindFollowSourceOrder(t *testing.T) {
	hosts := Hosts([]model.Observation{
		tpl("late", 2, "web1.example.com", "10.0.0.1", "i-1"),
		tpl("early", 1, "web1.example.com", "10.0.0.5", "i-1"),
	})
	var internal []string
	for _, a := range hosts[0].Addresses {
		if a.Kind == model.KindInternal {
			internal = append(internal, a.Value)
		}
	}
	if want := []string{"10.0.0.5", "10.0.0.1"}; !reflect.DeepEqual(internal, want) {
		t.Errorf("internal = %v, want the earlier Source's address first: %v", internal, want)
	}
}
