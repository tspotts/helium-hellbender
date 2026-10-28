package e2e

import (
	"strings"
	"testing"
)

func TestSampleGCPAsksForWholeInstancesInTheScopeNamedAndPrintsFieldsPaths(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFakeGCP(t)
	e.gcpEnv(f)
	e.writeConfig("[[source]]\nname = \"gcp\"\ntype = \"gcp\"\nprojects = [\"p1\", \"p2\"]\n" + gcpT())
	f.set("p1", 200, gcpItems("", map[string][]string{"z1": {gcpInstanceIn("p1", "a-host", "z1", "10.0.0.1", "prod")}}))
	f.set("p2", 200, gcpItems("", map[string][]string{"z1": {gcpInstanceIn("p2", "b-host", "z1", "10.0.0.2", "dev")}}))

	r := e.runC("sample", "gcp", "--scope", "p2")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if got := f.requested(); strings.Contains(got, "/projects/p1/") || !strings.Contains(got, "/projects/p2/aggregated/instances") {
		t.Errorf("requests:\n%s", got)
	}
	for _, q := range f.queries {
		// Whole instances: no `fields` mask, whatever the Source's own Templates need.
		if strings.Contains(q, "fields=") {
			t.Errorf("sample sent a fields mask: %s", q)
		}
	}
	hosts := e.sampleHosts("gcp")
	if len(hosts) != 1 || hosts[0]["name"] != "b-host" {
		t.Errorf("saved %v", hosts)
	}
	// GCP's fields syntax: slash paths through lists.
	contains(t, r.stdout, "networkInterfaces/networkIP")
	contains(t, r.stdout, "10.0.0.2")
}

func TestSampleGCPKeepsTheHostsOfTheScopesThatAnswered(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFakeGCP(t)
	e.gcpEnv(f)
	e.writeConfig("[[source]]\nname = \"gcp\"\ntype = \"gcp\"\nprojects = [\"p1\", \"p2\"]\n" + gcpT())
	f.set("p1", 200, gcpItems("", map[string][]string{"z1": {gcpInstanceIn("p1", "a-host", "z1", "10.0.0.1", "prod")}}))
	f.set("p2", 403, `{"error":{"code":403,"message":"denied","errors":[{"reason":"forbidden"}]}}`)
	r := e.runC("sample", "gcp")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	contains(t, r.stderr, "p2")
	if n := len(e.sampleHosts("gcp")); n != 1 {
		t.Errorf("saved %d Hosts", n)
	}
}

func TestSampleInventoryNamesTheScopeByItsFile(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a := e.writeFile("a.ini", "alpha ansible_host=10.0.0.1\nbeta\n")
	b := e.writeFile("b.ini", "gamma ansible_host=10.0.0.3\n")
	e.inventoryConfig(a, b)

	r := e.runC("sample", "inv", "--scope", b)
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	hosts := e.sampleHosts("inv")
	if len(hosts) != 1 || hosts[0]["name"] != "gamma" {
		t.Errorf("saved %v", hosts)
	}
	contains(t, r.stdout, "10.0.0.3")
}

func TestSampleChefAsksForWholeNodesAndPrintsMergedPaths(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := e.fakeChef(
		map[string]any{"name": "web1", "chef_environment": "prod",
			"default":   map[string]any{"ntp": map[string]any{"server": "time.example.com"}},
			"automatic": map[string]any{"fqdn": "web1.example.com", "gce": map[string]any{"x.y": "dotted"}}},
		map[string]any{"name": "web2", "chef_environment": "prod",
			"automatic": map[string]any{"fqdn": "web2.example.com"}},
	)
	e.chefConfig("")

	r := e.runC("sample", "chef", "--host", "web2.example.com")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	reqs := f.Requests()
	if len(reqs) != 1 || reqs[0].Method != "POST" || string(reqs[0].Body) != "{}" {
		t.Fatalf("requests = %+v", reqs)
	}
	hosts := e.sampleHosts("chef")
	if len(hosts) != 1 || hosts[0]["name"] != "web2" {
		t.Errorf("saved %v", hosts)
	}

	// A paths listing of both nodes: layers merged, the way `fields` paths read them.
	r = e.runC("sample", "chef")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	contains(t, r.stdout, "fqdn")
	contains(t, r.stdout, "ntp.server")
	contains(t, r.stdout, "time.example.com")
	contains(t, r.stdout, `["gce", "x.y"]`)
	notContains(t, r.stdout, "automatic.")
}

func TestSampleChefStopsAfterCountNodes(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := e.fakeChef(chefNodes(2500)...)
	e.chefConfig("")
	if r := e.runC("sample", "chef", "--count", "2"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if n := len(f.Requests()); n != 1 {
		t.Errorf("%d requests, want 1", n)
	}
	if n := len(e.sampleHosts("chef")); n != 2 {
		t.Errorf("saved %d nodes", n)
	}
}
