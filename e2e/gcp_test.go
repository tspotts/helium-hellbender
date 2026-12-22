package e2e

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// tokenRequest is one request the fake token endpoint received.
type tokenRequest struct {
	method, path, contentType string
	form                      url.Values
}

// Recorded 2026-10-23 with scripts/smoke-live.sh from an authorized_user
// refresh at oauth2.googleapis.com/token (HTTP 200); the token is fake and
// the scope is shortened. hh reads only access_token.
const defaultTokenBody = `{"access_token":"fake-adc-token","expires_in":3599,"scope":"https://www.googleapis.com/auth/cloud-platform openid","token_type":"Bearer"}`

// fakeGCP is an in-process fake of the Compute API: each project serves
// whatever body/status is currently set for it.
type fakeGCP struct {
	mu       sync.Mutex
	status   map[string]int
	body     map[string]string
	srv      *httptest.Server
	requests []string
	// queries is the raw query of each Compute request, in arrival order.
	queries []string
	// v3 lists the Resource Manager requests ("path?query") in arrival order.
	v3 []string
	// tokens lists the token endpoint requests in arrival order; tokenStatus
	// and tokenBody are what it answers.
	tokens      []tokenRequest
	tokenStatus int
	tokenBody   string
	// tokenQueue holds access tokens the token endpoint hands out in order
	// before it falls back to tokenBody. acceptToken, when set, makes every
	// Compute request that does not carry it answer 401.
	tokenQueue  []string
	acceptToken string
	// osconfig answers OS Config's inventories.list, keyed "project/zone"; a
	// key with no entry answers 404. osconfigReqs records each request.
	osconfig     map[string]osconfigReply
	osconfigReqs []osconfigReq
}

type osconfigReply struct {
	status int
	body   string
}

// osconfigReq is one OS Config request as the fake saw it.
type osconfigReq struct {
	path, query, quotaProject string
}

func newFakeGCP(t *testing.T) *fakeGCP {
	f := &fakeGCP{status: map[string]int{}, body: map[string]string{}, tokenStatus: 200, tokenBody: defaultTokenBody}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			raw, _ := io.ReadAll(r.Body)
			form, _ := url.ParseQuery(string(raw))
			f.mu.Lock()
			f.tokens = append(f.tokens, tokenRequest{r.Method, r.URL.Path, r.Header.Get("Content-Type"), form})
			st, body := f.tokenStatus, f.tokenBody
			if len(f.tokenQueue) > 0 {
				body = fmt.Sprintf(`{"access_token":%q,"expires_in":3599,"token_type":"Bearer"}`, f.tokenQueue[0])
				f.tokenQueue = f.tokenQueue[1:]
			}
			f.mu.Unlock()
			w.WriteHeader(st)
			w.Write([]byte(body))
			return
		}
		if strings.HasPrefix(r.URL.Path, "/v3/") {
			f.mu.Lock()
			f.v3 = append(f.v3, r.URL.Path+"?"+r.URL.RawQuery)
			st, body := f.status[r.URL.Path], f.body[r.URL.Path]
			f.mu.Unlock()
			if st == 0 {
				// UNVERIFIED: guessed shape (empty /v3 list)
				st, body = 200, "{}"
			}
			w.WriteHeader(st)
			w.Write([]byte(body))
			return
		}
		if rest, ok := strings.CutPrefix(r.URL.Path, "/v1/projects/"); ok {
			// /v1/projects/<project>/locations/<zone>/instances/-/inventories
			project, rest, _ := strings.Cut(rest, "/locations/")
			zone, _, _ := strings.Cut(rest, "/")
			f.mu.Lock()
			f.osconfigReqs = append(f.osconfigReqs, osconfigReq{r.URL.Path, r.URL.RawQuery, r.Header.Get("X-Goog-User-Project")})
			reply, found := f.osconfig[project+"/"+zone]
			f.mu.Unlock()
			if !found {
				// UNVERIFIED: guessed shape (404 body)
				reply = osconfigReply{404, `{"error":{"code":404,"message":"not found"}}`}
			}
			w.WriteHeader(reply.status)
			w.Write([]byte(reply.body))
			return
		}
		const pre, post = "/compute/v1/projects/", "/aggregated/instances"
		p := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, pre), post)
		f.mu.Lock()
		st, body := f.status[p], f.body[p]
		f.requests = append(f.requests, r.Header.Get("Authorization")+" "+r.URL.Path)
		f.queries = append(f.queries, r.URL.RawQuery)
		accept := f.acceptToken
		f.mu.Unlock()
		if accept != "" && r.Header.Get("Authorization") != "Bearer "+accept {
			// UNVERIFIED: guessed shape (401 body)
			w.WriteHeader(401)
			w.Write([]byte(`{"error":{"code":401,"message":"Invalid Credentials","errors":[{"reason":"authError"}]}}`))
			return
		}
		if st == 0 {
			st = 200
		}
		w.WriteHeader(st)
		w.Write([]byte(body))
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeGCP) set(project string, status int, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status[project], f.body[project] = status, body
}

func gcpInstance(name, zone, ip, env string) string {
	return gcpInstanceIn("p", name, zone, ip, env)
}

// gcpInstanceIn is an instance of the project, which its zone URL names; the
// Example's host_name reads the project from there.
// UNVERIFIED: guessed shape (instance and aggregated list, zone URL shortened)
func gcpInstanceIn(project, name, zone, ip, env string) string {
	return fmt.Sprintf(`{"name":%q,"status":"RUNNING","zone":"https://x/projects/%s/zones/%s","labels":{"env":%q},"networkInterfaces":[{"networkIP":%q}]}`,
		name, project, zone, env, ip)
}

func gcpItems(unreachables string, zones map[string][]string) string {
	var parts []string
	for z, insts := range zones {
		parts = append(parts, fmt.Sprintf(`"zones/%s":{"instances":[%s]}`, z, strings.Join(insts, ",")))
	}
	return fmt.Sprintf(`{"items":{%s},"unreachables":[%s]}`, strings.Join(parts, ","), unreachables)
}

// adcAuthorizedUser is an authorized_user credentials file, the kind
// `gcloud auth application-default login` writes.
const adcAuthorizedUser = `{"type":"authorized_user","client_id":"test-client-id","client_secret":"test-client-secret","refresh_token":"test-refresh-token"}`

// gcpEnv wires the env to the fake API and an authorized_user credentials
// file named by GOOGLE_APPLICATION_CREDENTIALS. A gcloud on PATH fails the
// run if hh ever executes it.
func (e *env) gcpEnv(f *fakeGCP) {
	e.t.Helper()
	e.gcpEnvNoCredentials(f)
	creds := e.writeFile("adc.json", adcAuthorizedUser)
	e.extraEnv = append(e.extraEnv, "GOOGLE_APPLICATION_CREDENTIALS="+creds)
}

// gcpEnvNoCredentials is gcpEnv without any credentials configured.
func (e *env) gcpEnvNoCredentials(f *fakeGCP) {
	e.t.Helper()
	bin := filepath.Join(e.root, "fakebin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		e.t.Fatal(err)
	}
	script := "#!/bin/sh\necho 'hh must not run gcloud' >&2\nexit 99\n"
	if err := os.WriteFile(filepath.Join(bin, "gcloud"), []byte(script), 0o755); err != nil {
		e.t.Fatal(err)
	}
	e.extraEnv = append(e.extraEnv, "HH_GCP_ENDPOINT="+f.srv.URL, "PATH="+bin+":"+os.Getenv("PATH"))
}

func TestGCPSyncSearchPartialAndFailureKeepOldData(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFakeGCP(t)
	e.gcpEnv(f)
	e.writeConfig(`[[source]]
name = "gcp"
type = "gcp"
projects = ["proj-a", "proj-b"]
workers = 2
` + gcpT())
	f.set("proj-a", 200, gcpItems("", map[string][]string{
		"us-c1-a": {gcpInstance("web-1", "us-c1-a", "10.0.0.1", "prod")},
		"eu-w1-b": {gcpInstance("web-2", "eu-w1-b", "10.0.0.2", "prod")},
	}))
	f.set("proj-b", 200, gcpItems("", map[string][]string{
		"us-c1-a": {gcpInstance("db-1", "us-c1-a", "10.1.0.1", "dev")},
	}))

	r := e.runC("sync")
	if r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}
	contains(t, r.stdout, "gcp: ok (2 scopes, 3 hosts)")
	if !strings.Contains(strings.Join(f.requests, "\n"), "Bearer fake-adc-token /compute/v1/projects/proj-a") {
		t.Errorf("requests did not carry the exchanged ADC token: %v", f.requests)
	}
	if len(f.tokens) != 1 {
		t.Fatalf("token requests = %d, want 1 per process: %+v", len(f.tokens), f.tokens)
	}
	tr := f.tokens[0]
	if tr.method != "POST" || tr.path != "/token" || tr.contentType != "application/x-www-form-urlencoded" {
		t.Errorf("token request = %s %s (%s)", tr.method, tr.path, tr.contentType)
	}
	want := url.Values{"grant_type": {"refresh_token"}, "client_id": {"test-client-id"}, "client_secret": {"test-client-secret"}, "refresh_token": {"test-refresh-token"}}
	if fmt.Sprint(tr.form) != fmt.Sprint(want) {
		t.Errorf("token form = %v, want %v", tr.form, want)
	}
	r = e.runC("search", "env:prod")
	contains(t, r.stdout, "web-1")
	contains(t, r.stdout, "web-2")
	notContains(t, r.stdout, "db-1")

	// proj-a: eu-w1-b unreachable, us-c1-a answered with a different host.
	// proj-b: 403 no access.
	f.set("proj-a", 200, gcpItems(`"projects/proj-a/zones/eu-w1-b"`, map[string][]string{
		"us-c1-a": {gcpInstance("web-3", "us-c1-a", "10.0.0.3", "prod")},
	}))
	f.set("proj-b", 403, `{"error":{"code":403,"message":"denied","errors":[{"reason":"forbidden"}]}}`)

	r = e.runC("sync")
	if r.code != 5 {
		t.Fatalf("sync exit = %d, want 5: %+v", r.code, r)
	}
	contains(t, r.stdout, "proj-a: zones unreachable: eu-w1-b")
	contains(t, r.stdout, "proj-b: no access")

	// Difference 4: the partial answer failed the whole Scope, so none of it
	// replaced the old data, which stays and shows as stale.
	r = e.runC("search", "--long")
	notContains(t, r.stdout, "web-3")
	contains(t, r.stdout, "web-1")
	contains(t, r.stdout, "web-2")
	contains(t, r.stdout, "db-1")
	for _, l := range strings.Split(r.stdout, "\n") {
		if strings.HasPrefix(l, "db-1") || strings.HasPrefix(l, "web-") {
			contains(t, l, "(stale)")
		}
	}
}
