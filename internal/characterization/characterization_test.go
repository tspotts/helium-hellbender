// Package characterization freezes what each built-in Source produces today,
// as model.Observation goldens, before the hardcoded extraction is replaced by
// Templates (spec #331, Testing Decision 51). The Example config must later
// reproduce these goldens; a golden changes only in a commit that names which
// deliberate difference caused it.
//
// The goldens are generated from our own code, not recorded from an external
// tool. Regenerate with `go test ./internal/characterization -update` and
// review the diff.
package characterization

import (
	"context"
	"encoding/json/jsontext"
	"flag"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/chef"
	"github.com/tspotts/helium-hellbender/internal/chef/fakechef"
	"github.com/tspotts/helium-hellbender/internal/config"
	"github.com/tspotts/helium-hellbender/internal/connect"
	"github.com/tspotts/helium-hellbender/internal/engine"
	"github.com/tspotts/helium-hellbender/internal/gcp"
	"github.com/tspotts/helium-hellbender/internal/inventory"
	"github.com/tspotts/helium-hellbender/internal/jsonx"
	"github.com/tspotts/helium-hellbender/internal/merge"
	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/relbase"
)

var update = flag.Bool("update", false, "rewrite the golden files")

const (
	chefKeys    = "../../e2e/testdata/chef"
	goldenNote  = "Generated from our own code (the Source adapters as they are today), not a recording of an external tool. Inputs: see the test that writes this file."
	gcpProject  = "example-project"
	sourceChef  = "corp-chef"
	sourceRel   = "relbase"
	sourceGCP   = "gcp"
	sourceInv   = "inventory"
	inventoryIN = "../../e2e/testdata/ansible_docs.ini"
)

// checkGolden compares obs with testdata/golden/<name>.json.
func checkGolden(t *testing.T, name string, obs []model.Observation) {
	t.Helper()
	doc := struct {
		Note         string              `json:"_note"`
		Observations []model.Observation `json:"observations"`
	}{goldenNote, obs}
	got, err := jsonx.Marshal(doc, jsontext.WithIndent("  "))
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	path := filepath.Join("testdata", "golden", name+".json")
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (generate it with -update)", err)
	}
	if string(got) != string(want) {
		t.Errorf("%s differs from the golden; run with -update and review the diff.\ngot:\n%s", name, got)
	}
}

func readFile(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(rel)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// ---- GCP

// fetchGCP serves body as the project's aggregated instance list and returns
// the one Scope result.
func fetchGCP(t *testing.T, body string) model.ScopeResult {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/compute/v1/projects/"+gcpProject+"/aggregated/instances" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	c := &gcp.Client{
		HTTP: srv.Client(), Endpoint: srv.URL, Backoff: 1,
		Token: func(context.Context) (string, error) { return "test-token", nil },
	}
	src, ok := config.ExampleSource("gcp")
	if !ok {
		t.Fatal("the Example config has no gcp entry")
	}
	res := gcp.Fetch(context.Background(), sourceGCP, gcp.Options{
		Projects: []string{gcpProject}, Engine: exampleEngine(t, "gcp"), Fields: src.GCPFields(),
	}, c)
	if len(res.Scopes) != 1 {
		t.Fatalf("scopes = %+v", res.Scopes)
	}
	return res.Scopes[0]
}

// The input is a sanitized recording of a real aggregated list (taken for #235;
// instance names, projects and label values replaced). No real response had a
// natIP: the search of 15 projects found none.
func TestGCPRecordedAggregatedListGolden(t *testing.T) {
	sc := fetchGCP(t, readFile(t, "testdata/gcp-aggregated-instances.json"))
	if sc.Status != model.StatusOK {
		t.Fatalf("status = %s: %s", sc.Status, sc.Err)
	}
	checkGolden(t, "gcp", sc.Observations)
}

// UNVERIFIED: guessed shape. No recording has an accessConfigs/natIP; this is
// the documented Compute API shape.
const gcpNatIP = `{"items":{"zones/us-central1-a":{"instances":[{
 "id":"1000000000000000009","name":"vm-nat","status":"RUNNING",
 "zone":"https://www.googleapis.com/compute/v1/projects/example-project/zones/us-central1-a",
 "machineType":"https://www.googleapis.com/compute/v1/projects/example-project/zones/us-central1-a/machineTypes/e2-small",
 "labels":{"env":"prod","team":"web"},
 "networkInterfaces":[{"networkIP":"10.128.0.9","accessConfigs":[{"type":"ONE_TO_ONE_NAT","natIP":"203.0.113.7"}]}]}]}}}`

func TestGCPNatIPGolden(t *testing.T) {
	sc := fetchGCP(t, gcpNatIP)
	if sc.Status != model.StatusOK {
		t.Fatalf("status = %s: %s", sc.Status, sc.Err)
	}
	checkGolden(t, "gcp-natip-unverified", sc.Observations)
}

// ---- Chef

// fetchChef serves body as the first search page (later pages are empty) and
// returns the one Scope result.
func fetchChef(t *testing.T, body string) model.ScopeResult {
	t.Helper()
	sc, _ := fetchChefSent(t, body)
	return sc
}

// fetchChefSent is fetchChef that also returns the first request body sent.
func fetchChefSent(t *testing.T, body string) (model.ScopeResult, string) {
	t.Helper()
	pubPEM, err := os.ReadFile(filepath.Join(chefKeys, "test_client.pub.pem"))
	if err != nil {
		t.Fatal(err)
	}
	srv := fakechef.New(t, fakechef.Config{Org: "acme", ClientName: "bob", PublicKey: parsePub(t, pubPEM)})
	empty := fakechef.Response{Status: 200, Body: `{"total":0,"start":0,"rows":[]}`}
	first := fakechef.Response{Status: 200, Body: body}
	srv.SetInject(func(n int, _ *http.Request) *fakechef.Response {
		if n == 1 {
			return &first
		}
		return &empty
	})
	home := t.TempDir()
	ca := filepath.Join(home, "ca.pem")
	if err := os.WriteFile(ca, srv.CertPEM(), 0o600); err != nil {
		t.Fatal(err)
	}
	key, err := filepath.Abs(filepath.Join(chefKeys, "test_client.pem"))
	if err != nil {
		t.Fatal(err)
	}
	creds, err := chef.ResolveCredentials(chef.CredentialsInput{
		ClientName: "bob", ClientKey: key, ServerURL: srv.URL + "/organizations/acme", SSLCAFile: ca,
	}, chef.Env{Home: home})
	if err != nil {
		t.Fatal(err)
	}
	src, ok := config.ExampleSource("chef")
	if !ok || src.Fields == nil {
		t.Fatal("the Example config has no chef entry with fields")
	}
	f := chef.Fetch(sourceChef, chef.Options{Creds: creds, Fields: src.ChefFields(), Engine: exampleEngine(t, "chef")})
	if len(f.Results) != 1 {
		t.Fatalf("results = %+v", f.Results)
	}
	return f.Results[0], string(srv.Requests()[0].Body)
}

// recordedBody is the body of a recording in e2e/testdata/chef/recorded: a
// status line, headers, a blank line, the body.
func recordedBody(t *testing.T, name string) string {
	t.Helper()
	_, body, ok := strings.Cut(readFile(t, filepath.Join(chefKeys, "recorded", name+".http")), "\n\n")
	if !ok {
		t.Fatalf("%s: no blank line between headers and body", name)
	}
	return strings.TrimSpace(body)
}

// The input is the recorded first page (five rows: every null case, fqdn null
// on every row). It answers the eight-attribute partial search that the Example
// config's `fields` build, so it stays the input; recorded-partial answers
// requests with other result names. The test asserts that request.
func TestChefRecordedFirstPageGolden(t *testing.T) {
	sc, sent := fetchChefSent(t, recordedBody(t, "first-page"))
	const recordedRequest = `{"fqdn":["fqdn"],"ipaddress":["ipaddress"],"name":["name"],"platform_version":["platform_version"],"policy_group":["policy_group"],"policy_name":["policy_name"],"roles":["roles"],"tags":["tags"]}`
	if sent != recordedRequest {
		t.Errorf("request body = %s, want the eight attributes first-page.http answers: %s", sent, recordedRequest)
	}
	if sc.Status != model.StatusOK {
		t.Fatalf("status = %s: %s", sc.Status, sc.Err)
	}
	checkGolden(t, "chef", sc.Observations)
}

// UNVERIFIED: guessed shape. No recording has tags, roles, a non-null fqdn or
// an "ERROR - ..." sentinel string (the Chef Server's way of saying a node lacks
// an attribute); the sentinel text is from the Chef documentation.
const chefSentinel = `{"total":3,"start":0,"rows":[
 {"url":"u1","data":{"name":"web1","fqdn":"web1.corp.example.com","ipaddress":"10.0.0.5","platform_version":"22.04","policy_name":"web","policy_group":"prod","tags":["a","b"],"roles":["base","web"]}},
 {"url":"u2","data":{"name":"web2","fqdn":"ERROR - Attribute does not exist","ipaddress":"ERROR - Attribute does not exist","platform_version":"ERROR - Attribute does not exist","policy_name":"web","policy_group":null,"tags":[],"roles":null}},
 {"url":"u3","data":{"name":"web3","fqdn":null,"ipaddress":"10.0.0.7","platform_version":"22.04","policy_name":null,"policy_group":null,"tags":["a"],"roles":["base"]}}]}`

func TestChefErrorSentinelGolden(t *testing.T) {
	sc := fetchChef(t, chefSentinel)
	if sc.Status != model.StatusOK {
		t.Fatalf("status = %s: %s", sc.Status, sc.Err)
	}
	checkGolden(t, "chef-error-sentinel-unverified", sc.Observations)
}

// ---- Relbase

// The input is the recording the e2e tests use (devrelbase /mysqld, 2026-10-22,
// trimmed to five rows).
func TestRelbaseRecordedGolden(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(readFile(t, "testdata/relbase-mysqld.json")))
	}))
	t.Cleanup(srv.Close)
	f := relbase.Fetch(sourceRel, relbase.Options{URL: srv.URL + "/mysqld"}, exampleEngine(t, "relbase"))
	if len(f.Results) != 1 || f.Results[0].Status != model.StatusOK {
		t.Fatalf("results = %+v", f.Results)
	}
	checkGolden(t, "relbase", f.Results[0].Observations)
}

// Vitess calls a master tablet a primary, and Relbase still says master. The
// Example's tile shows the one value master/primary, so a Filter term finds the
// tablet by either word (Filter values match as substrings) and Tab completes
// either. A replica stays as it is.
func TestRelbaseExampleShowsAMasterTabletAsMasterPrimary(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(readFile(t, "testdata/relbase-mysqld.json")))
	}))
	t.Cleanup(srv.Close)
	f := relbase.Fetch(sourceRel, relbase.Options{URL: srv.URL + "/mysqld"}, exampleEngine(t, "relbase"))
	if len(f.Results) != 1 || f.Results[0].Status != model.StatusOK {
		t.Fatalf("results = %+v", f.Results)
	}
	seen := map[string]bool{}
	for _, o := range f.Results[0].Observations {
		for _, r := range o.Rows {
			if r.Label == "tablet_type" {
				seen[strings.Join(r.Values, ",")] = true
			}
		}
	}
	want := map[string]bool{"master/primary": true, "replica": true}
	if !reflect.DeepEqual(seen, want) {
		t.Errorf("tablet_type values = %v, want %v", seen, want)
	}
}

// Supergrep writes a tablet as keyspace.shard.type (etsy_shard.b7bc-b800.primary).
// A Free term is matched against one field at a time, so the Example's tile
// carries that spelling as a row in each database's group, and pasting it from
// a log finds the one tablet. The type reads primary where Relbase says master.
func TestRelbaseExampleCarriesEachTabletInTheSupergrepSpelling(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(readFile(t, "testdata/relbase-mysqld.json")))
	}))
	t.Cleanup(srv.Close)
	f := relbase.Fetch(sourceRel, relbase.Options{URL: srv.URL + "/mysqld"}, exampleEngine(t, "relbase"))
	if len(f.Results) != 1 || f.Results[0].Status != model.StatusOK {
		t.Fatalf("results = %+v", f.Results)
	}
	seen := map[string]bool{}
	for _, o := range f.Results[0].Observations {
		for _, r := range o.Rows {
			if r.Label == "supergrep" {
				seen[strings.Join(r.Values, ",")] = true
			}
		}
	}
	want := map[string]bool{
		"etsy_certs.-.primary":              true,
		"etsy_certs.-.replica":              true,
		"etsy_index_shard.-55.primary":      true,
		"etsy_failover_shard.-56.primary":   true,
		"etsy_failover_shard.56-ab.primary": true,
		"etsy_failover_shard.ab-.primary":   true,
	}
	if !reflect.DeepEqual(seen, want) {
		t.Errorf("supergrep values = %v, want %v", seen, want)
	}
}

// ---- inventory

// exampleOrder is the Source order of the Example config's entry of a type:
// its position among the [[source]] entries (ADR 0008).
func exampleOrder(t *testing.T, typ string) int {
	t.Helper()
	for i, s := range config.ExampleSources() {
		if s.Type == typ {
			return i
		}
	}
	t.Fatalf("the Example config has no %s entry", typ)
	return 0
}

// exampleEngine is the Template engine for the Example config's entry of the
// given Source type: the config the goldens must be reproduced by.
func exampleEngine(t *testing.T, typ string) *engine.Engine {
	t.Helper()
	src, ok := config.ExampleSource(typ)
	if !ok {
		t.Fatalf("the Example config has no %s entry", typ)
	}
	e, err := engine.New(src.TemplateSpec())
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// The input is e2e/testdata/ansible_docs.ini, the example inventory from the
// Ansible documentation.
func TestInventoryAnsibleDocsGolden(t *testing.T) {
	f := inventory.Fetch(sourceInv, []string{inventoryIN}, nil, exampleEngine(t, "inventory"))
	if len(f.Results) != 1 || f.Results[0].Status != model.StatusOK {
		t.Fatalf("results = %+v", f.Results)
	}
	obs := f.Results[0].Observations
	for i := range obs {
		obs[i].Scope = "ansible_docs.ini" // the path is machine-independent here
	}
	checkGolden(t, "inventory", obs)
}

// ---- the four deliberate differences, and the dropped unnamed Host
//
// Each test pins today's behaviour. When the Template engine replaces it, the
// commit that changes the test names the difference (spec #331).

// Difference 1: Chef's `unaddressed` is an Attribute on the Observation of a
// node with neither fqdn nor ipaddress; it becomes a Host-level rule.
func TestDifference1ChefUnaddressedIsDerivedAtHostLevel(t *testing.T) {
	// node-004 and 005 of the recorded page have no ipaddress and a null fqdn,
	// but their Chef names are dotted: addressed, where the Attribute flagged them.
	// web2 has no ipaddress, no fqdn and a short name: no Address, so the Host is
	// unaddressed.
	body := `{"total":2,"start":0,"rows":[
 {"url":"u1","data":{"name":"node-004.example.internal","fqdn":null,"ipaddress":null}},
 {"url":"u2","data":{"name":"web2","fqdn":null,"ipaddress":null}}]}`
	sc := fetchChef(t, body)
	for _, o := range sc.Observations {
		for _, r := range o.Rows {
			if r.Label == "unaddressed" {
				t.Errorf("%s has an unaddressed row: the Chef Attribute is gone", o.Name)
			}
		}
	}
	got := map[string]bool{}
	for _, h := range merge.Hosts(sc.Observations) {
		got[h.Name] = h.Unaddressed
	}
	want := map[string]bool{"node-004.example.internal": false, "web2": true}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Host unaddressed = %v, want %v", got, want)
	}
}

// Difference 2 (ADR 0007, ADR 0008): the display name is a dotted name from the
// earliest [[source]] entry, whatever the Source type and however many dots the
// names have; and Addresses of one kind follow Source order, not their value.
func TestDifference2ConnectFollowsSourceOrder(t *testing.T) {
	const ip = "10.0.0.5"
	// SourceOrder is the entry's position in the Example config itself.
	invObs := model.Observation{Source: "inventory", SourceType: "inventory", SourceOrder: exampleOrder(t, "inventory"), Scope: "s",
		Name: "web1.example.com", Keys: []string{ip},
		Addresses: []model.Address{{Kind: model.KindInternal, Value: ip}}}
	chefObs := model.Observation{Source: "chef", SourceType: "chef", SourceOrder: exampleOrder(t, "chef"), Scope: "chef",
		Name: "web1.a.b.corp.example.com", Keys: []string{ip},
		Addresses: []model.Address{{Kind: model.KindInternal, Value: ip}}}
	hosts := merge.Hosts([]model.Observation{chefObs, invObs})
	if len(hosts) != 1 {
		t.Fatalf("hosts = %+v", hosts)
	}
	if hosts[0].Name != "web1.example.com" {
		t.Errorf("display name = %q, want the inventory name: its entry is first, though Chef's has more dots", hosts[0].Name)
	}
	cmd, err := connect.Resolve(hosts[0], connect.Options{})
	if err != nil || cmd.Target != "web1.example.com" {
		t.Errorf("Connect target = %q (%v), want the display name", cmd.Target, err)
	}

	// GCP's internal name wins when the user lists gcp first.
	g := model.Observation{Source: "gcp", SourceType: "gcp", SourceOrder: 0, Scope: "p", Project: "p",
		Name: "web1.us-central1-a.c.p.internal", Keys: []string{ip}, Addresses: []model.Address{{Kind: model.KindInternal, Value: ip}}}
	if h := merge.Hosts([]model.Observation{chefObs, g}); len(h) != 1 || h[0].Name != g.Name {
		t.Errorf("hosts = %+v, want GCP's name from the earliest entry", h)
	}

	// Two internal Addresses: relbase precedes gcp in the Example, so its
	// address comes first although its value sorts later.
	const fq = "db1.us-central1-c.c.p.internal"
	g2 := model.Observation{Source: "gcp", SourceType: "gcp", SourceOrder: exampleOrder(t, "gcp"), Scope: "p", Project: "p", Name: fq,
		Keys: []string{fq, "10.1.1.1"}, Addresses: []model.Address{{Kind: model.KindInternal, Value: "10.1.1.1"}}}
	r := model.Observation{Source: "relbase", SourceType: "relbase", SourceOrder: exampleOrder(t, "relbase"), Scope: "relbase", Name: fq,
		Keys: []string{fq, "10.1.1.2"}, Addresses: []model.Address{{Kind: model.KindName, Value: fq}, {Kind: model.KindInternal, Value: "10.1.1.2"}}}
	// Linked by the shared qualified name.
	h := merge.Hosts([]model.Observation{g2, r})
	if len(h) != 1 || len(h[0].Addresses) != 3 {
		t.Fatalf("hosts = %+v", h)
	}
	if h[0].Addresses[0].Value != "10.1.1.2" || h[0].Addresses[1].Value != "10.1.1.1" {
		t.Errorf("addresses = %+v, want relbase's internal address before GCP's", h[0].Addresses)
	}
}

// Difference 3: inventory free-form host variables follow the named rows (the
// group row first), where today the tile sorts every Attribute by key.
func TestDifference3InventoryVarsFollowTheNamedRows(t *testing.T) {
	f := inventory.Fetch(sourceInv, []string{inventoryIN}, nil, exampleEngine(t, "inventory"))
	var o model.Observation
	for _, c := range f.Results[0].Observations {
		if c.Name == "other1.example.com" {
			o = c
		}
	}
	if o.Name == "" {
		t.Fatal("other1.example.com not found")
	}
	want := []model.Row{
		{Label: "group", Values: model.Values{"targets"}},
		{Label: "ansible_connection", Values: model.Values{"ssh"}},
		{Label: "ansible_user", Values: model.Values{"myuser"}},
	}
	if !reflect.DeepEqual(o.Rows, want) {
		t.Errorf("rows = %+v, want %+v", o.Rows, want)
	}
}

// Difference 4: a GCP answer that lists unreachable zones fails the whole
// Scope: it keeps no Observations and its error names the zones.
func TestDifference4PartialGCPResultFailsTheScope(t *testing.T) {
	body := `{"items":{"zones/us-central1-a":{"instances":[{"id":"1","name":"vm-1","status":"RUNNING",
 "zone":"https://www.googleapis.com/compute/v1/projects/example-project/zones/us-central1-a"}]}},
 "unreachables":["https://www.googleapis.com/compute/v1/projects/example-project/zones/us-east1-b"]}`
	sc := fetchGCP(t, body)
	if sc.Status != model.StatusFailed || len(sc.Observations) != 0 || !strings.Contains(sc.Err, "us-east1-b") {
		t.Errorf("scope = status %s, %d Observations, err %q", sc.Status, len(sc.Observations), sc.Err)
	}
}

// The dropped unnamed Host: a Chef row that has no name no longer fails the
// Scope; its Observation is unnamed and the Host it would make is dropped.
func TestChefUnnamedRowIsDroppedNotFailed(t *testing.T) {
	sc := fetchChef(t, `{"total":1,"start":0,"rows":[{"url":"u","data":{"name":null,"fqdn":null,"ipaddress":"10.0.0.1"}}]}`)
	if sc.Status != model.StatusOK || len(sc.Observations) != 1 || sc.Observations[0].Name != "" {
		t.Fatalf("chef scope = %s %q with %+v, want ok with one unnamed Observation", sc.Status, sc.Err, sc.Observations)
	}
	if h := merge.Hosts(sc.Observations); len(h) != 0 {
		t.Errorf("hosts = %+v, want the unnamed Host dropped", h)
	}
}

// The dropped unnamed Host, for Relbase: a row with no host no longer fails the
// Scope. Its Observation is unnamed and Merge drops the Host.
func TestRelbaseRowWithNoHostIsLeftToMerge(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"status":"success","data":[{"host":"","enabled":true}]}`))
	}))
	t.Cleanup(srv.Close)
	f := relbase.Fetch(sourceRel, relbase.Options{URL: srv.URL + "/mysqld"}, exampleEngine(t, "relbase"))
	r := f.Results[0]
	if r.Status != model.StatusOK || len(r.Observations) != 1 || r.Observations[0].Name != "" {
		t.Errorf("relbase scope = %s %q with %+v, want ok with one unnamed Observation", r.Status, r.Err, r.Observations)
	}
	if h := merge.Hosts(r.Observations); len(h) != 0 {
		t.Errorf("hosts = %+v, want the unnamed Host dropped", h)
	}
}
