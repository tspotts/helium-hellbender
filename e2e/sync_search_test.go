package e2e

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSyncThenSearchAnsibleDocsInventory(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.writeFile("inv/docs.ini", fixture(t, "ansible_docs.ini"))
	e.inventoryConfig(p)

	r := e.runC("sync")
	if r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}
	contains(t, r.stdout, "inv: ok")

	// group labels and ranges
	r = e.runC("search", "group:webfarm")
	if r.code != 0 {
		t.Fatalf("search: %+v", r)
	}
	for _, n := range []string{"www01.example.com", "www02.example.com", "www03.example.com"} {
		contains(t, r.stdout, n)
	}
	notContains(t, r.stdout, "foo.example.com")

	// ansible_host becomes the primary address
	r = e.runC("search", "jumper")
	contains(t, r.stdout, "192.0.2.50")

	// AND of fuzzy terms
	r = e.runC("search", "example", "other")
	contains(t, r.stdout, "other1.example.com")
	contains(t, r.stdout, "other2.example.com")
	notContains(t, r.stdout, "mail.example.com")

	// children groups do not leak into the group Attribute beyond direct
	// membership, but host2 is in two groups: one Attribute with two values.
	// Only GCP has Labels, so an inventory Host has none.
	r = e.runC("search", "--json", "name:host2$")
	var hosts []map[string]any
	if err := json.Unmarshal([]byte(r.stdout), &hosts); err != nil {
		t.Fatalf("json: %v\n%s", err, r.stdout)
	}
	if len(hosts) != 1 {
		t.Fatalf("hosts = %v", hosts)
	}
	src := hosts[0]["sources"].([]any)[0].(map[string]any)
	if labels, _ := hosts[0]["labels"].([]any); len(labels) != 0 {
		t.Errorf("Host labels = %v, want none", labels)
	}
	if labels, _ := src["labels"].([]any); len(labels) != 0 {
		t.Errorf("Source labels = %v, want none", labels)
	}
	groups, ok := src["attributes"].(map[string]any)["group"].([]any)
	if !ok || strings.Join(toStrings(groups), ",") != "atlanta,raleigh" {
		t.Errorf("group = %v, want [atlanta raleigh]", src["attributes"].(map[string]any)["group"])
	}
}

func toStrings(v any) []string {
	var out []string
	for _, x := range v.([]any) {
		out = append(out, x.(string))
	}
	return out
}

func TestInventoryUserPortAndIPOnlyEntries(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.writeFile("inv/list.ini", "10.1.2.3\n[db]\ndb1 ansible_host=10.0.0.5 ansible_user=dba ansible_port=2222 env=prod\ndb2:2200\n[::1]:2022\n")
	e.inventoryConfig(p)
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("%+v", r)
	}

	r := e.runC("search", "--json", "10.1.2.3")
	var hosts []map[string]any
	if err := json.Unmarshal([]byte(r.stdout), &hosts); err != nil || len(hosts) != 1 {
		t.Fatalf("%v %s", err, r.stdout)
	}
	if hosts[0]["name"] != "10.1.2.3" {
		t.Errorf("ip-only name = %v", hosts[0]["name"])
	}

	r = e.runC("search", "--json", "db1")
	if err := json.Unmarshal([]byte(r.stdout), &hosts); err != nil || len(hosts) != 1 {
		t.Fatalf("%v %s", err, r.stdout)
	}
	h := hosts[0]
	attrs := h["sources"].([]any)[0].(map[string]any)["attributes"].(map[string]any)
	if attrs["ansible_user"] != "dba" || attrs["ansible_port"] != "2222" {
		t.Errorf("user/port attributes: %v", attrs)
	}
	for _, k := range []string{"ssh_user", "ssh_port", "environment", "os", "attributes", "observed"} {
		if _, ok := h[k]; ok {
			t.Errorf("Host JSON has %q: %v", k, h)
		}
	}

	r = e.runC("search", "--json", "db2")
	json.Unmarshal([]byte(r.stdout), &hosts)
	if hosts[0]["sources"].([]any)[0].(map[string]any)["attributes"].(map[string]any)["ansible_port"] != "2200" {
		t.Errorf("host:port: %v", hosts[0])
	}

	r = e.runC("search", "--json", "::1")
	json.Unmarshal([]byte(r.stdout), &hosts)
	if len(hosts) != 1 || hosts[0]["name"] != "::1" ||
		hosts[0]["sources"].([]any)[0].(map[string]any)["attributes"].(map[string]any)["ansible_port"] != "2022" {
		t.Errorf("ipv6: %v", hosts)
	}
}
