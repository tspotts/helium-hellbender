package chef_test

import (
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tspotts/helium-hellbender/internal/chef"
	"github.com/tspotts/helium-hellbender/internal/chef/fakechef"
	"github.com/tspotts/helium-hellbender/internal/config"
	"github.com/tspotts/helium-hellbender/internal/engine"
	"github.com/tspotts/helium-hellbender/internal/model"
)

// The search response and the 400 and 404 error bodies follow the recordings in
// e2e/testdata/chef/recorded (replayed in recorded_test.go). UNVERIFIED: guessed
// shape, still: the 401, 403, 429 and 5xx bodies and the clock message, which
// no recording covers.

type fetchEnv struct {
	t     testing.TB
	srv   *fakechef.Server
	creds chef.Credentials
	host  string
}

// newFetchEnv starts a fake server and resolves explicit credentials that
// trust it through ssl_ca_file, as a user's config would.
func newFetchEnv(t *testing.T) fetchEnv {
	t.Helper()
	srv := fakechef.New(t, fakechef.Config{Org: "acme", ClientName: "bob", PublicKey: testPub(t)})
	h := newHome(t)
	ca := h.write(t, "ca.pem", string(srv.CertPEM()))
	key, err := filepath.Abs(filepath.Join(keyDir, "test_client.pem"))
	if err != nil {
		t.Fatal(err)
	}
	c := mustResolve(t, chef.CredentialsInput{
		ClientName: "bob", ClientKey: key, ServerURL: srv.URL + "/organizations/acme", SSLCAFile: ca,
	}, h.env())
	u, _ := url.Parse(srv.URL)
	return fetchEnv{t: t, srv: srv, creds: c, host: u.Host}
}

func nodes(n int) []map[string]any {
	out := make([]map[string]any, n)
	for i := range out {
		out[i] = map[string]any{
			"name": fmt.Sprintf("node%04d", i), "fqdn": fmt.Sprintf("node%04d.example.com", i),
			"ipaddress": fmt.Sprintf("10.0.%d.%d", i/250, i%250+1), "platform_version": "22.04",
			"policy_name": "web", "policy_group": "prod",
		}
	}
	return out
}

// exampleChef is what the Example config's Chef entry gives Fetch: the
// `fields` map and the compiled Templates.
func exampleChef(t testing.TB) (map[string][]string, *engine.Engine) {
	t.Helper()
	src, ok := config.ExampleSource("chef")
	if !ok || src.Fields == nil {
		t.Fatal("the Example config has no chef entry with fields")
	}
	eng, err := engine.New(src.TemplateSpec())
	if err != nil {
		t.Fatal(err)
	}
	return src.ChefFields(), eng
}

// fetchOne fetches with the Example config's Templates unless opts brings its own.
func fetchOne(e fetchEnv, opts chef.Options) model.ScopeResult {
	opts.Creds = e.creds
	if opts.Engine == nil {
		opts.Fields, opts.Engine = exampleChef(e.t)
	}
	f := chef.Fetch("corp-chef", opts)
	if len(f.Results) != 1 {
		panic(fmt.Sprintf("want one Scope result, got %d", len(f.Results)))
	}
	return f.Results[0]
}

func mustOK(t *testing.T, r model.ScopeResult) {
	t.Helper()
	if r.Status != model.StatusOK {
		t.Fatalf("Scope failed: %s", r.Err)
	}
}

func TestNativeFirstRequestInFull(t *testing.T) {
	e := newFetchEnv(t)
	e.srv.SetNodes(nodes(2))
	r := fetchOne(e, chef.Options{})
	mustOK(t, r)

	reqs := e.srv.Requests()
	if len(reqs) != 1 {
		t.Fatalf("want 1 request, got %d", len(reqs))
	}
	q := reqs[0]
	if q.Method != "POST" || q.Path != "/organizations/acme/search/node" {
		t.Errorf("request line = %s %s", q.Method, q.Path)
	}
	// The query goes out the way knife sends it (`*` and `:` literal): the Chef
	// SaaS front end answers an openresty 404 to the percent-encoded form.
	if q.RawQuery != "q=*:*&start=0&rows=1000" {
		t.Errorf("query = %q", q.RawQuery)
	}
	// The body is the Example config's `fields`, result names in sorted order.
	const body = `{"fqdn":["fqdn"],"ipaddress":["ipaddress"],"name":["name"],"platform_version":["platform_version"],"policy_group":["policy_group"],"policy_name":["policy_name"],"roles":["roles"],"tags":["tags"]}`
	if string(q.Body) != body {
		t.Errorf("body = %s", q.Body)
	}
	for k, want := range map[string]string{
		"Accept": "application/json", "Content-Type": "application/json", "X-Ops-Sign": "algorithm=sha256;version=1.3;",
		"X-Ops-Userid": "bob", "X-Ops-Server-API-Version": "1",
	} {
		if got := q.Header.Get(k); got != want {
			t.Errorf("header %s = %q, want %q", k, got, want)
		}
	}
	if q.Header.Get("X-Ops-Authorization-1") == "" {
		t.Error("no X-Ops-Authorization-1")
	}
	if q.Status != 200 {
		t.Errorf("server rejected the signed request: status %d", q.Status)
	}

	if len(r.Observations) != 2 {
		t.Fatalf("observations = %d", len(r.Observations))
	}
	o := r.Observations[0]
	if o.Source != "corp-chef" || o.Scope != "corp-chef" || o.Name != "node0000.example.com" ||
		len(o.Addresses) != 2 || o.Addresses[0].Value != "10.0.0.1" || o.Addresses[0].Kind != model.KindInternal ||
		o.Addresses[1].Value != "node0000.example.com" || o.Addresses[1].Kind != model.KindName ||
		rowValue(o, "platform_version") != "22.04" || rowValue(o, "policy_name") != "web" || rowValue(o, "policy_group") != "prod" {
		t.Errorf("observation = %+v", o)
	}
}

// rowValue is the values of the Observation's row with the label, joined by ", ".
func rowValue(o model.Observation, label string) string {
	for _, r := range o.Rows {
		if r.Label == label {
			return strings.Join(r.Values, ", ")
		}
	}
	return ""
}

func TestSearchQueryKeepsStarAndColonLiteral(t *testing.T) {
	for _, c := range []struct{ q, want string }{
		{"*:*", "q=*:*&start=0&rows=1000"},
		{"role:web", "q=role:web&start=0&rows=1000"},
		{"NOT fqdn:*", "q=NOT%20fqdn:*&start=0&rows=1000"},
		{`name:"a b"`, "q=name:%22a%20b%22&start=0&rows=1000"},
		{"a+b%c", "q=a%2Bb%25c&start=0&rows=1000"},
		{"fqdn:[a TO b]", "q=fqdn:%5Ba%20TO%20b%5D&start=0&rows=1000"},
	} {
		if got := chef.SearchQuery(c.q, 0, 1000); got != c.want {
			t.Errorf("SearchQuery(%q) = %q, want %q", c.q, got, c.want)
		}
	}
	if got := chef.SearchQuery("*:*", 2000, 1000); got != "q=*:*&start=2000&rows=1000" {
		t.Errorf("start 2000: %q", got)
	}
}

func TestNativeQueryFuzzing(t *testing.T) {
	const fuzzed = "tags:*%[1]s* OR roles:*%[1]s* OR fqdn:*%[1]s* OR addresses:*%[1]s* OR policy_name:*%[1]s* OR policy_group:*%[1]s*"
	for _, c := range []struct{ name, query, want string }{
		{"empty is everything", "", "*:*"},
		{"whitespace only is everything", " \n ", "*:*"},
		{"no colon is fuzzed", "web", fmt.Sprintf(fuzzed, "web")},
		{"fuzzed after trimming", "\n  web01 \n", fmt.Sprintf(fuzzed, "web01")},
		{"colon is sent unchanged", "role:web", "role:web"},
		{"trimmed unfuzzed", "  policy_group:prod AND name:a*\n", "policy_group:prod AND name:a*"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newFetchEnv(t)
			mustOK(t, fetchOne(e, chef.Options{Query: c.query}))
			reqs := e.srv.Requests()
			if len(reqs) != 1 {
				t.Fatalf("requests = %d", len(reqs))
			}
			vals, err := url.ParseQuery(reqs[0].RawQuery)
			if err != nil || vals.Get("q") != c.want {
				t.Errorf("q = %q (err %v), want %q", vals.Get("q"), err, c.want)
			}
		})
	}
}

func starts(t *testing.T, e fetchEnv) []string {
	t.Helper()
	var out []string
	for _, r := range e.srv.Requests() {
		vals, _ := url.ParseQuery(r.RawQuery)
		out = append(out, vals.Get("start"))
	}
	return out
}

func TestNativePagesSeriallyByThousand(t *testing.T) {
	e := newFetchEnv(t)
	e.srv.SetNodes(nodes(2500))
	r := fetchOne(e, chef.Options{})
	mustOK(t, r)
	if got := strings.Join(starts(t, e), ","); got != "0,1000,2000" {
		t.Errorf("starts = %s", got)
	}
	if len(r.Observations) != 2500 {
		t.Errorf("observations = %d", len(r.Observations))
	}
}

func TestNativeExactMultipleOfPageSizeStops(t *testing.T) {
	e := newFetchEnv(t)
	e.srv.SetNodes(nodes(2000))
	mustOK(t, fetchOne(e, chef.Options{}))
	if got := strings.Join(starts(t, e), ","); got != "0,1000" {
		t.Errorf("starts = %s", got)
	}
}

// page builds a partial-search page. UNVERIFIED: guessed shape.
func page(total, start int, ns []map[string]any) *fakechef.Response {
	rows := []map[string]any{}
	for _, n := range ns {
		rows = append(rows, map[string]any{"url": "https://x/nodes/" + fmt.Sprint(n["name"]), "data": n})
	}
	b, _ := json.Marshal(map[string]any{"total": total, "start": start, "rows": rows})
	return &fakechef.Response{Status: 200, Body: string(b)}
}

func TestNativeTotalGrowsBetweenPages(t *testing.T) {
	e := newFetchEnv(t)
	all := nodes(2500)
	e.srv.SetInject(func(n int, r *http.Request) *fakechef.Response {
		switch n {
		case 1:
			return page(1500, 0, all[:1000]) // looks like two pages...
		case 2:
			return page(2500, 1000, all[1000:2000]) // ...then grew
		case 3:
			return page(2500, 2000, all[2000:])
		}
		return nil
	})
	r := fetchOne(e, chef.Options{})
	mustOK(t, r)
	if len(r.Observations) != 2500 || len(e.srv.Requests()) != 3 {
		t.Errorf("observations %d, requests %d", len(r.Observations), len(e.srv.Requests()))
	}
}

func TestNativeTotalShrinksAndDuplicatesAreDeduped(t *testing.T) {
	e := newFetchEnv(t)
	all := nodes(2000)
	e.srv.SetInject(func(n int, r *http.Request) *fakechef.Response {
		switch n {
		case 1:
			return page(2000, 0, all[:1000])
		case 2: // a node moved across the page boundary: node0000 repeats; total shrank
			return page(1200, 1000, append(append([]map[string]any{}, all[0]), all[1000:1200]...))
		}
		return nil
	})
	r := fetchOne(e, chef.Options{})
	mustOK(t, r)
	if len(r.Observations) != 1200 || len(e.srv.Requests()) != 2 {
		t.Errorf("observations %d, requests %d", len(r.Observations), len(e.srv.Requests()))
	}
}

func TestNativeDefaultTimeoutIsFiveMinutes(t *testing.T) {
	if chef.DefaultTimeout != 5*time.Minute {
		t.Errorf("DefaultTimeout = %s", chef.DefaultTimeout)
	}
}

func TestNativeDeadlineCoversTheWholeScope(t *testing.T) {
	e := newFetchEnv(t)
	e.srv.SetNodes(nodes(3000))
	e.srv.SetDelay(150 * time.Millisecond) // each page is within the deadline; three are not
	r := fetchOne(e, chef.Options{Timeout: 400 * time.Millisecond})
	if r.Status != model.StatusFailed || r.Err != "timed out after 400ms" {
		t.Errorf("status %v err %q", r.Status, r.Err)
	}
	if len(r.Observations) != 0 {
		t.Error("a failed Scope must carry no Observations")
	}
}

func TestNativeDueFalseContactsNothing(t *testing.T) {
	e := newFetchEnv(t)
	f := chef.Fetch("corp-chef", chef.Options{Creds: e.creds, Due: func(string) bool { return false }})
	if len(f.Results) != 0 || len(f.Exists) != 1 || len(e.srv.Requests()) != 0 {
		t.Errorf("results %d, requests %d", len(f.Results), len(e.srv.Requests()))
	}
}

// Error-line table: one test per class, each asserting the exact line and that
// exactly one request was made.

func failsWith(t *testing.T, e fetchEnv, want string, requests int) {
	t.Helper()
	r := fetchOne(e, chef.Options{})
	if r.Status != model.StatusFailed {
		t.Fatalf("Scope status %v, want failed", r.Status)
	}
	if r.Err != want {
		t.Errorf("error line\n got: %q\nwant: %q", r.Err, want)
	}
	if got := len(e.srv.Requests()); got != requests {
		t.Errorf("requests = %d, want %d", got, requests)
	}
	if len(r.Observations) != 0 {
		t.Error("a failed Scope must carry no Observations")
	}
	if strings.Contains(r.Err, "PRIVATE KEY") || strings.Contains(r.Err, "test_client") {
		t.Error("error line leaks key material or path")
	}
}

func inject(e fetchEnv, status int, body string) {
	e.srv.SetInject(func(int, *http.Request) *fakechef.Response { return &fakechef.Response{Status: status, Body: body} })
}

func TestNativeError401Clock(t *testing.T) {
	e := newFetchEnv(t)
	// UNVERIFIED: guessed shape (the clock message wording; matched on "clock").
	inject(e, 401, `{"error":["Failed to authenticate as bob. Synchronize the clock on your host."]}`)
	failsWith(t, e, "authentication failed: synchronise this host's clock", 1)
}

func TestNativeError401Other(t *testing.T) {
	e := newFetchEnv(t)
	inject(e, 401, `{"error":["Failed to authenticate as bob. Ensure that your node_name and client key are correct."]}`)
	failsWith(t, e, "authentication failed for client bob: Failed to authenticate as bob. Ensure that your node_name and client key are correct.", 1)
}

func TestNativeError401FromTheRealVerifierIsNotAClockError(t *testing.T) {
	e := newFetchEnv(t)
	e.creds.ClientName = "mallory" // the verifier rejects the userid
	r := fetchOne(e, chef.Options{})
	want := "authentication failed for client mallory: Failed to authenticate as bob. Ensure that your node_name and client key are correct."
	if r.Err != want {
		t.Errorf("got %q", r.Err)
	}
}

func TestNativeError403(t *testing.T) {
	e := newFetchEnv(t)
	inject(e, 403, `{"error":["missing read permission"]}`)
	failsWith(t, e, "not authorised for this organization on "+e.host+"; check chef_server_url", 1)
}

func TestNativeError404(t *testing.T) {
	e := newFetchEnv(t)
	inject(e, 404, `{"error":["organization 'nope' does not exist."]}`)
	failsWith(t, e, "organization 'nope' does not exist; check chef_server_url", 1)
}

func TestNativeError400(t *testing.T) {
	e := newFetchEnv(t)
	inject(e, 400, `{"error":["invalid search query: 'a:'"]}`)
	failsWith(t, e, "Chef rejected the query: invalid search query: 'a:'", 1)
}

func TestNativeError5xxWithMessage(t *testing.T) {
	e := newFetchEnv(t)
	inject(e, 503, `{"error":["search backend unavailable"]}`)
	failsWith(t, e, "Chef server error (503): search backend unavailable", 1)
}

func TestNativeError5xxNonJSONGivesStatusLine(t *testing.T) {
	e := newFetchEnv(t)
	inject(e, 502, `<html>Bad Gateway</html>`)
	failsWith(t, e, "Chef server error (502 Bad Gateway)", 1)
}

func TestNativeErrorTLS(t *testing.T) {
	e := newFetchEnv(t)
	e.creds.CAPool = nil // system roots only: the fake's certificate is not trusted
	r := fetchOne(e, chef.Options{})
	if r.Status != model.StatusFailed ||
		!strings.HasPrefix(r.Err, "TLS verification failed: x509: ") ||
		!strings.HasSuffix(r.Err, "; set ssl_ca_file to trust the server's CA") {
		t.Errorf("error line %q", r.Err)
	}
	if len(e.srv.Requests()) != 0 {
		t.Error("no request should reach the server")
	}
}

func TestNativeRedirectIsNotFollowed(t *testing.T) {
	e := newFetchEnv(t)
	inject(e, 302, ``)
	failsWith(t, e, "Chef server answered HTTP 302 Found", 1)
}

// A row that the host_name Template leaves empty is not an error: the
// Observation has no name and, with no other Observation to name the Host, is
// dropped when Hosts are merged (spec #331).
func TestNativeNamelessRowIsAnObservationWithNoName(t *testing.T) {
	e := newFetchEnv(t)
	ns := nodes(2)
	ns[1] = map[string]any{"ipaddress": "10.9.9.9"}
	e.srv.SetNodes(ns)
	r := fetchOne(e, chef.Options{})
	mustOK(t, r)
	if len(r.Observations) != 2 || r.Observations[1].Name != "" || !slices.Equal(r.Observations[1].Keys, []string{"10.9.9.9"}) {
		t.Errorf("observations = %+v", r.Observations)
	}
}

// The "ERROR - ..." string and a non-string value are not names or addresses.
// Only null and the exact "ERROR - Attribute does not exist" are missing, so a
// number still renders (as its digits).
func TestNativeSentinelIsMissing(t *testing.T) {
	e := newFetchEnv(t)
	const sentinel = "ERROR - Attribute does not exist"
	e.srv.SetNodes([]map[string]any{
		{"name": "n1", "fqdn": sentinel, "ipaddress": sentinel, "platform_version": sentinel, "policy_name": nil, "policy_group": 5},
		{"name": "n2", "fqdn": "n2.example.com", "ipaddress": sentinel},
	})
	r := fetchOne(e, chef.Options{})
	mustOK(t, r)
	if len(r.Observations) != 2 {
		t.Fatalf("observations = %d", len(r.Observations))
	}
	a := r.Observations[0]
	if a.Name != "n1" || len(a.Addresses) != 0 || len(a.Keys) != 0 || len(a.Rows) != 1 || rowValue(a, "policy_group") != "5" {
		t.Errorf("n1 = %+v", a)
	}
	// An fqdn names the node and, being a dotted name, is an Address:
	// difference 1, the Host is addressed although no ipaddress is.
	b := r.Observations[1]
	if b.Name != "n2.example.com" || len(b.Addresses) != 1 || b.Addresses[0].Kind != model.KindName || len(b.Rows) != 0 {
		t.Errorf("n2 = %+v", b)
	}
}

func TestNativeRowWithOnlyFQDNIsKept(t *testing.T) {
	e := newFetchEnv(t)
	e.srv.SetNodes([]map[string]any{{"fqdn": "a.example.com"}})
	r := fetchOne(e, chef.Options{})
	mustOK(t, r)
	if len(r.Observations) != 1 || r.Observations[0].Name != "a.example.com" {
		t.Errorf("observations = %+v", r.Observations)
	}
}

// Recorded 2026-10-23 on Chef SaaS (9386 nodes; the first page of 715): tags is
// [] (710 rows) or null (5) and roles is null on every row, so none of them gives
// a row. UNVERIFIED: guessed shape for a non-empty list of strings.
func TestNativeTagsAndRolesBecomeTagAndRoleRows(t *testing.T) {
	e := newFetchEnv(t)
	e.srv.SetNodes([]map[string]any{
		{"name": "n1", "fqdn": "n1.example.com", "tags": []string{"canary", "edge"}, "roles": []string{"base", "web"}},
		{"name": "n3", "fqdn": "n3.example.com", "tags": []string{}, "roles": nil},
		{"name": "n4", "fqdn": "n4.example.com", "tags": nil, "roles": nil},
	})
	r := fetchOne(e, chef.Options{})
	mustOK(t, r)
	if len(r.Observations) != 3 {
		t.Fatalf("observations = %d", len(r.Observations))
	}
	want := []model.Row{{Label: "role", Values: model.Values{"base", "web"}}, {Label: "tag", Values: model.Values{"canary", "edge"}}}
	if rows := r.Observations[0].Rows; !reflect.DeepEqual(rows, want) {
		t.Errorf("n1 rows = %+v, want %+v", rows, want)
	}
	for _, o := range r.Observations[1:] {
		if len(o.Rows) != 0 {
			t.Errorf("%s rows = %+v, want none", o.Name, o.Rows)
		}
	}
}
