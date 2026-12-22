package e2e

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json/v2"
	"encoding/pem"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tspotts/helium-hellbender/internal/chef/fakechef"
	"github.com/tspotts/helium-hellbender/internal/config"
)

// The rows are hand-written, in the shape recorded from a real server (see
// e2e/testdata/chef/recorded): fqdn is null on a real server, and ipaddress and
// platform_version are null on nodes that have not reported them. The last is
// a guessed policyfile node, which no recording covers (UNVERIFIED: guessed shape).
// Recorded 2026-10-23 on a real server: tags is [] or null and roles is null, as
// on bare-node. No recording has a non-empty list, so web1's tags and roles are
// UNVERIFIED: guessed shape.
func chefFixture() []map[string]any {
	return []map[string]any{
		{"name": "web1", "fqdn": "web1.prod.example.com", "ipaddress": "10.1.2.3", "platform_version": "22.04", "platform": "ubuntu", "chef_environment": "prod", "run_list": []string{"role[base]", "recipe[nginx]", "role[web]"}, "tags": []string{"frontend", "canary"}, "roles": []string{"base", "web"}, "policy_name": "web", "policy_group": "prod"},
		{"name": "bare-node", "fqdn": nil, "ipaddress": nil, "platform": nil, "chef_environment": "_default", "run_list": []string{}, "tags": []string{}, "roles": nil},
		{"name": "nofields", "chef_environment": "lab"},
		{"name": "dbfailover001a.example.test", "fqdn": nil, "ipaddress": "192.0.2.112", "platform": nil, "chef_environment": "stable", "run_list": []string{"recipe[base_init::default]", "recipe[hostgroup_dbfailover::default]"}, "tags": []string{}, "policy_name": "dbfailover", "policy_group": "stable"},
	}
}

const (
	chefOrg    = "test"
	chefClient = "hh-test"
	chefKey    = "testdata/chef/test_client.pem"
)

// chefFake is a fake Chef Server and the [[source]] keys that reach it.
type chefFake struct {
	*fakechef.Server
	keys string
	ca   string // path of the file holding its certificate
}

func chefTestPub(t *testing.T) *rsa.PublicKey {
	t.Helper()
	b, err := os.ReadFile("testdata/chef/test_client.pub.pem")
	if err != nil {
		t.Fatal(err)
	}
	blk, _ := pem.Decode(b)
	pub, err := x509.ParsePKIXPublicKey(blk.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	return pub.(*rsa.PublicKey)
}

// newChefFake starts a fake Chef Server serving nodes and writes its
// certificate where ssl_ca_file can name it. A Source reaches it through the
// real chef_server_url and ssl_ca_file keys.
func (e *env) newChefFake(nodes []map[string]any) *chefFake {
	e.t.Helper()
	srv := fakechef.New(e.t, fakechef.Config{Org: chefOrg, ClientName: chefClient, PublicKey: chefTestPub(e.t)})
	srv.SetNodes(nodes)
	ca := e.writeFile(fmt.Sprintf("chef-ca-%d.pem", len(e.chefFakes)), string(srv.CertPEM()))
	key, err := filepath.Abs(chefKey)
	if err != nil {
		e.t.Fatal(err)
	}
	f := &chefFake{Server: srv, ca: ca, keys: fmt.Sprintf("client_name = %q\nclient_key = %q\nchef_server_url = %q\nssl_ca_file = %q\n",
		chefClient, key, srv.URL+"/organizations/"+chefOrg, ca)}
	e.chefFakes = append(e.chefFakes, f)
	return f
}

// fakeChef starts a fake Chef Server serving nodes; chefConfig and chefSource
// point the Chef Source at the first one started.
func (e *env) fakeChef(nodes ...map[string]any) *chefFake { return e.newChefFake(nodes) }

// chefSourceOn is a [[source]] block named name that reaches f, followed by
// extra keys and the Example config's Chef Templates.
func chefSourceOn(name string, f *chefFake, extra string) string {
	return chefSourceHead(name, f, extra) + config.ExampleTemplates("chef")
}

// chefSourceHead is chefSourceOn without the Templates.
func chefSourceHead(name string, f *chefFake, extra string) string {
	keys := ""
	if f != nil {
		keys = f.keys
	}
	return fmt.Sprintf("[[source]]\nname = %q\ntype = \"chef\"\n", name) + keys + extra
}

// chefSource is the Source named "chef" that reaches the env's first fake.
func (e *env) chefSource(extra string) string {
	var f *chefFake
	if len(e.chefFakes) > 0 {
		f = e.chefFakes[0]
	}
	return chefSourceOn("chef", f, extra)
}

func (e *env) chefConfig(extra string) { e.writeConfig(e.chefSource(extra)) }

var lastErrorRE = regexp.MustCompile(`\s(?:yes|no)\s+\d+\s+(.*)$`)

// chefLastError is the LAST-ERROR column of the Chef Source's row in
// `hh sources`.
func (e *env) chefLastError() string {
	e.t.Helper()
	r := e.runC("sources")
	for _, l := range strings.Split(r.stdout, "\n") {
		if strings.HasPrefix(l, "chef ") {
			if m := lastErrorRE.FindStringSubmatch(l); m != nil {
				return m[1]
			}
		}
	}
	e.t.Fatalf("no chef row in hh sources:\n%s", r.stdout)
	return ""
}

// jsonHost is the part of a `hh search --json` Host the tests read.
type jsonHost struct {
	Name        string   `json:"name"`
	Aliases     []string `json:"aliases"`
	Unaddressed bool     `json:"unaddressed"`
	Addresses   []struct {
		Kind  string `json:"kind"`
		Value string `json:"value"`
	} `json:"addresses"`
	Labels  []string `json:"labels"`
	Sources []struct {
		Source     string   `json:"source"`
		SourceType string   `json:"source_type"`
		Name       string   `json:"name"`
		Labels     []string `json:"labels"`
		// Attributes are strings, or arrays of strings when a Source gave
		// several values.
		Attributes map[string]any `json:"attributes"`
		// Rows are a Templated Source's stored rows.
		Rows []struct {
			Label  string `json:"label"`
			Values any    `json:"values"` // a string, or an array of strings
			Group  string `json:"group"`
		} `json:"rows"`
	} `json:"sources"`
}

// attr is the single-valued Attribute k of the Host's first Source; it is empty
// when the Attribute is absent or holds several values.
func (h jsonHost) attr(k string) string {
	if vs := h.rowValues(k); len(vs) == 1 {
		return vs[0]
	}
	s, _ := h.Sources[0].Attributes[k].(string)
	return s
}

// rowValues is the values of the first Source's stored row labelled k.
func (h jsonHost) rowValues(k string) []string {
	for _, r := range h.Sources[0].Rows {
		if r.Label != k {
			continue
		}
		switch v := r.Values.(type) {
		case string:
			return []string{v}
		case []any:
			var out []string
			for _, e := range v {
				s, _ := e.(string)
				out = append(out, s)
			}
			return out
		}
	}
	return nil
}

// attrList is the values of the multi-valued Attribute k of the Host's first
// Source, nil unless it is a JSON array.
func (h jsonHost) attrList(k string) []string {
	if vs := h.rowValues(k); len(vs) > 1 {
		return vs
	}
	vs, _ := h.Sources[0].Attributes[k].([]any)
	var out []string
	for _, v := range vs {
		s, _ := v.(string)
		out = append(out, s)
	}
	return out
}

func (e *env) searchJSON(q string) []jsonHost {
	e.t.Helper()
	r := e.runC("search", "--json", q)
	if r.code != 0 {
		e.t.Fatalf("search: %+v", r)
	}
	var hs []jsonHost
	if err := json.Unmarshal([]byte(r.stdout), &hs); err != nil {
		e.t.Fatalf("%v\n%s", err, r.stdout)
	}
	return hs
}

func TestChefSourceCapturesNodeFields(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := e.fakeChef(chefFixture()...)
	e.chefConfig("")
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	hs := e.searchJSON("web1")
	if len(hs) != 1 {
		t.Fatalf("hosts = %+v", hs)
	}
	h := hs[0]
	if h.Name != "web1.prod.example.com" {
		t.Errorf("host = %+v", h)
	}
	// The ipaddress and the fqdn (a dotted name) are both Addresses.
	if len(h.Addresses) != 2 || h.Addresses[0].Value != "10.1.2.3" || h.Addresses[1].Value != "web1.prod.example.com" {
		t.Errorf("addresses = %+v", h.Addresses)
	}
	if len(h.Labels) != 0 || len(h.Sources[0].Labels) != 0 {
		t.Errorf("labels = %v / %v, want none: only GCP has Labels", h.Labels, h.Sources[0].Labels)
	}
	if got := h.attrList("tag"); !slices.Equal(got, []string{"frontend", "canary"}) {
		t.Errorf("tag = %v, want the node's tags", h.Sources[0].Attributes["tag"])
	}
	if got := h.attrList("role"); !slices.Equal(got, []string{"base", "web"}) {
		t.Errorf("role = %v, want the node's roles", h.Sources[0].Attributes["role"])
	}
	if len(e.searchJSON("tag:canary")) != 1 || len(e.searchJSON("role:web")) != 1 {
		t.Error("tag and role Attributes did not filter")
	}
	if r := e.runC("search", "--json", "role:db"); r.code != 3 || !strings.Contains(r.stderr, "no match") {
		t.Errorf("role:db matched a node that has no such role: %+v", r)
	}
	if h.attr("platform_version") != "22.04" || h.attr("policy_name") != "web" || h.attr("policy_group") != "prod" {
		t.Errorf("attributes = %+v", h.Sources[0].Attributes)
	}
	reqs := f.Requests()
	if len(reqs) != 1 {
		t.Fatalf("requests = %d, want 1", len(reqs))
	}
	q := reqs[0]
	vals, _ := url.ParseQuery(q.RawQuery)
	if q.Method != "POST" || q.Path != "/organizations/test/search/node" || vals.Get("q") != "*:*" || vals.Get("start") != "0" || vals.Get("rows") != "1000" {
		t.Errorf("request = %s %s?%s", q.Method, q.Path, q.RawQuery)
	}
	if string(q.Body) != `{"fqdn":["fqdn"],"ipaddress":["ipaddress"],"name":["name"],"platform_version":["platform_version"],"policy_group":["policy_group"],"policy_name":["policy_name"],"roles":["roles"],"tags":["tags"]}` {
		t.Errorf("body = %s", q.Body)
	}
	if q.Header.Get("X-Ops-Userid") != chefClient || q.Header.Get("X-Ops-Authorization-1") == "" {
		t.Errorf("request is not signed: %v", q.Header)
	}
}

// Nodes that never reported fqdn or platform carry null for them.
func TestChefSourceKeepsNodesWithNullAttributes(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	// UNVERIFIED: guessed shape (nodes with null attributes)
	e.fakeChef(
		map[string]any{"name": "async-worker.example.test", "fqdn": nil, "ipaddress": "192.0.2.37", "platform": nil, "chef_environment": "stable", "run_list": []string{"recipe[base_init::default]"}, "tags": []string{}},
		map[string]any{"name": "ubuntu-builder.example.test", "fqdn": nil, "ipaddress": nil, "platform": nil, "chef_environment": "stable", "run_list": []string{}, "tags": []string{}},
	)
	e.chefConfig("")
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	hs := e.searchJSON("async-worker")
	if len(hs) != 1 || hs[0].Name != "async-worker.example.test" {
		t.Fatalf("hosts = %+v", hs)
	}
	if len(hs[0].Addresses) != 2 || hs[0].Addresses[0].Value != "192.0.2.37" {
		t.Errorf("addresses = %+v", hs[0].Addresses)
	}
	if len(e.searchJSON("ubuntu-builder")) != 1 {
		t.Error("unaddressed node dropped")
	}
}

func TestChefNodeWithoutFqdnOrIPIsKeptUnaddressed(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.fakeChef(chefFixture()...)
	e.chefConfig("")
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, name := range []string{"bare-node", "nofields"} {
		hs := e.searchJSON(name)
		if len(hs) != 1 {
			t.Fatalf("%s: hosts = %+v", name, hs)
		}
		// Difference 1: the Host is unaddressed because no Merge key is an
		// Address, not because of a Chef Attribute.
		if hs[0].Name != name || len(hs[0].Addresses) != 0 || !hs[0].Unaddressed || len(hs[0].Sources[0].Rows) != 0 {
			t.Errorf("%s: host = %+v", name, hs[0])
		}
	}
}

// chefQueries is the q of every request the fake received.
func chefQueries(f *chefFake) []string {
	var out []string
	for _, r := range f.Requests() {
		vals, _ := url.ParseQuery(r.RawQuery)
		out = append(out, vals.Get("q"))
	}
	return out
}

func TestChefQueryWithAColonIsSentUnchanged(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := e.fakeChef(chefFixture()...)
	e.chefConfig("query = \"role:web\"\n")
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if got := chefQueries(f); len(got) != 1 || got[0] != "role:web" {
		t.Errorf("q = %q", got)
	}
}

func TestChefQueryWithoutAColonIsFuzzed(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := e.fakeChef(chefFixture()...)
	e.chefConfig("query = \"web\"\n")
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	want := "tags:*web* OR roles:*web* OR fqdn:*web* OR addresses:*web* OR policy_name:*web* OR policy_group:*web*"
	if got := chefQueries(f); len(got) != 1 || got[0] != want {
		t.Errorf("q = %q", got)
	}
}

func TestChefQueryIsTrimmedBeforeTheRequest(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := e.fakeChef(chefFixture()...)
	// A TOML multi-line string leaves a leading space and a trailing newline.
	e.chefConfig("query = \"\"\"\n  name:*.a-* OR name:*.b-*\n\"\"\"\n")
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if got := chefQueries(f); len(got) != 1 || got[0] != "name:*.a-* OR name:*.b-*" {
		t.Errorf("q = %q", got)
	}
}

func TestChefFailureKeepsOldDataAndIsStale(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := e.fakeChef(chefFixture()...)
	e.chefConfig("")
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	// UNVERIFIED: guessed shape (401 body)
	f.SetInject(func(int, *http.Request) *fakechef.Response {
		return &fakechef.Response{Status: 401, Body: `{"error":["Invalid signature for user or client 'hh-test'"]}`}
	})
	r := e.runC("sync")
	if r.code != 5 {
		t.Fatalf("exit = %d: %+v", r.code, r)
	}
	contains(t, r.stdout, "chef: failed")
	contains(t, r.stdout, "authentication failed for client hh-test")
	r = e.runC("search", "--long", "web1")
	contains(t, r.stdout, "web1.prod.example.com")
	contains(t, r.stdout, "chef (stale)")
}

func TestChefMalformedResponseFailsScope(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := e.fakeChef(chefFixture()...)
	// UNVERIFIED: guessed shape (a 200 that is not JSON)
	f.SetInject(func(int, *http.Request) *fakechef.Response {
		return &fakechef.Response{Status: 200, Body: "not json"}
	})
	e.chefConfig("")
	r := e.runC("sync")
	if r.code != 5 {
		t.Fatalf("exit = %d: %+v", r.code, r)
	}
	contains(t, r.stdout, "chef: failed")
	if got := e.chefLastError(); got != "cannot parse the Chef search response" {
		t.Errorf("last error = %q", got)
	}
}

func TestChefWithoutCredentialsFailsScope(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.chefConfig("")
	r := e.runC("sync")
	if r.code != 5 {
		t.Fatalf("exit = %d: %+v", r.code, r)
	}
	contains(t, r.stdout, "chef: failed")
	contains(t, e.chefLastError(), "client_name, client_key, chef_server_url")
}

// One case per failure class: the exact LAST-ERROR line in `hh sources`, and
// exactly one request.
// The 400 and 404 bodies are as recorded; UNVERIFIED: guessed shape for every
// other error body below (401, 403, 5xx).
func TestChefFailureClassesGiveTheirErrorLine(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		status int
		body   string
		want   string // %s is the server's host:port
	}{
		{"401 clock", 401, `{"error":["Failed to authenticate as hh-test. Synchronize the clock on your client"]}`,
			"authentication failed: synchronise this host's clock"},
		{"401 other", 401, `{"error":["Invalid signature for user or client 'hh-test'"]}`,
			"authentication failed for client hh-test: Invalid signature for user or client 'hh-test'"},
		{"403", 403, `{"error":["missing read permission"]}`,
			"not authorised for this organization on %s; check chef_server_url"},
		{"404", 404, `{"error":["organization 'x' does not exist."]}`,
			"organization 'x' does not exist; check chef_server_url"},
		{"400", 400, `{"error":["invalid search query: 'a:('"]}`,
			"Chef rejected the query: invalid search query: 'a:('"},
		{"500 json", 500, `{"error":["internal error"]}`,
			"Chef server error (500): internal error"},
		{"503 not json", 503, `<html>down</html>`,
			"Chef server error (503 Service Unavailable)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			f := e.fakeChef(chefFixture()...)
			f.SetInject(func(int, *http.Request) *fakechef.Response {
				return &fakechef.Response{Status: c.status, Body: c.body}
			})
			e.chefConfig("")
			if r := e.runC("sync"); r.code != 5 {
				t.Fatalf("exit = %d: %+v", r.code, r)
			}
			u, _ := url.Parse(f.URL)
			want := c.want
			if strings.Contains(want, "%s") {
				want = fmt.Sprintf(want, u.Host)
			}
			if got := e.chefLastError(); got != want {
				t.Errorf("last error = %q\nwant         %q", got, want)
			}
			if n := len(f.Requests()); n != 1 {
				t.Errorf("requests = %d, want exactly 1", n)
			}
		})
	}
}

// selfSignedCert is a CA certificate that signed no server.
func selfSignedCert(t *testing.T) []byte {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "unrelated test CA"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

// The Source trusts the CA file it names, and no other.
func TestChefWrongCAViaSSLCAFileFailsWithAHint(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := e.fakeChef(chefFixture()...)
	other := e.writeFile("other-ca.pem", string(selfSignedCert(t)))
	e.writeConfig("[[source]]\nname = \"chef\"\ntype = \"chef\"\n" + strings.Replace(f.keys, f.ca, other, 1) + config.ExampleTemplates("chef"))
	if r := e.runC("sync"); r.code != 5 {
		t.Fatalf("exit = %d: %+v", r.code, r)
	}
	got := e.chefLastError()
	if !strings.HasPrefix(got, "TLS verification failed: x509: ") || !strings.HasSuffix(got, "; set ssl_ca_file to trust the server's CA") {
		t.Errorf("last error = %q", got)
	}
}

// UNVERIFIED: guessed shape (generated nodes with only name, fqdn, ipaddress)
func chefNodes(n int) []map[string]any {
	var nodes []map[string]any
	for i := 0; i < n; i++ {
		nodes = append(nodes, map[string]any{"name": fmt.Sprintf("n%04d", i), "fqdn": fmt.Sprintf("n%04d.example.com", i), "ipaddress": fmt.Sprintf("10.0.%d.%d", i/250, i%250+1)})
	}
	return nodes
}

func TestChefPagesAcrossMoreThanAThousandNodes(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := e.fakeChef(chefNodes(2500)...)
	e.chefConfig("")
	r := e.runC("sync")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	contains(t, r.stdout, "chef: ok (1 scopes, 2500 hosts)")
	var starts []string
	for _, q := range f.Requests() {
		vals, _ := url.ParseQuery(q.RawQuery)
		starts = append(starts, vals.Get("start"))
	}
	if strings.Join(starts, ",") != "0,1000,2000" {
		t.Errorf("starts = %v", starts)
	}
	found := false
	all := e.searchJSON("")
	for _, h := range all {
		found = found || h.Name == "n2499.example.com"
	}
	if len(all) != 2500 || !found {
		t.Errorf("%d hosts, last node of the last page found = %v", len(all), found)
	}
}

// The total can change while the pages are read: nodes added after the first
// page are picked up.
func TestChefToleratesATotalThatChangesBetweenPages(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := e.fakeChef(chefNodes(1500)...)
	grown := chefNodes(2100)
	f.SetGate(func(r *http.Request) {
		// The first page was read from the old list before this hook ran;
		// later pages come from the new one.
		if vals, _ := url.ParseQuery(r.URL.RawQuery); vals.Get("start") == "0" {
			f.SetNodes(grown)
		}
	})
	e.chefConfig("")
	r := e.runC("sync")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	contains(t, r.stdout, "chef: ok (1 scopes, 2100 hosts)")
}

// A row that host_name renders empty does not fail the Scope: no Observation
// names its Host, so the Host is dropped (spec #331).
func TestChefRowWithNoNameIsDroppedNotFailed(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	// UNVERIFIED: guessed shape (nodes missing attributes)
	e.fakeChef(
		map[string]any{"name": "a", "fqdn": "a.example.com"},
		map[string]any{"name": "b", "fqdn": "b.example.com"},
		map[string]any{"ipaddress": "10.0.0.9"},
	)
	e.chefConfig("")
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("exit = %d: %+v", r.code, r)
	}
	if hs := e.searchJSON("example.com"); len(hs) != 2 {
		t.Errorf("hosts = %+v, want a and b only", hs)
	}
}

// An attribute the node lacks comes back as an "ERROR - ..." string; it is
// absent, not a failed Scope.
// UNVERIFIED: guessed shape (the sentinel wording)
func TestChefErrorSentinelAttributeIsAbsent(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.fakeChef(map[string]any{"name": "web9", "fqdn": "web9.example.com", "ipaddress": "ERROR - Attribute does not exist", "policy_name": "ERROR - Attribute does not exist", "platform_version": "22.04"})
	e.chefConfig("")
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	hs := e.searchJSON("web9")
	if len(hs) != 1 {
		t.Fatalf("hosts = %+v", hs)
	}
	// The sentinel ipaddress is no Address; the fqdn, a dotted name, still is.
	if len(hs[0].Addresses) != 1 || hs[0].Addresses[0].Kind != "name" || hs[0].attr("policy_name") != "" || hs[0].attr("platform_version") != "22.04" {
		t.Errorf("host = %+v", hs[0])
	}
}

func TestChefSourcePolicyfileNode(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.fakeChef(chefFixture()...)
	e.chefConfig("")
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	hs := e.searchJSON("dbfailover001a")
	if len(hs) != 1 {
		t.Fatalf("hosts = %+v", hs)
	}
	h := hs[0]
	if h.Name != "dbfailover001a.example.test" {
		t.Errorf("host = %+v", h)
	}
	if len(h.Addresses) != 2 || h.Addresses[0].Value != "192.0.2.112" || h.Addresses[1].Value != "dbfailover001a.example.test" {
		t.Errorf("addresses = %+v", h.Addresses)
	}
	if len(h.Labels) != 0 {
		t.Errorf("labels = %q", h.Labels)
	}
	if h.attr("policy_name") != "dbfailover" || h.attr("policy_group") != "stable" || h.attr("unaddressed") != "" {
		t.Errorf("attributes = %+v", h.Sources[0].Attributes)
	}
	if len(e.searchJSON("policy_name=dbfailover")) != 1 {
		t.Error("policy_name Attribute did not match")
	}
	for k := range h.Sources[0].Attributes {
		if strings.HasPrefix(k, "chef.") {
			t.Errorf("Attribute %q keeps the chef. prefix", k)
		}
	}
	r := e.runC("search", "--json", "chef.policy_name=dbfailover")
	if r.code != 3 || !strings.Contains(r.stderr, `unknown filter key "chef.policy_name" (did you mean "policy_name"?)`) {
		t.Errorf("the old chef.policy_name spelling: %+v", r)
	}
}
