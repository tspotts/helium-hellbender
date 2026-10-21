package e2e

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// fakeGCP is an in-process fake of the Compute API: each project serves
// whatever body/status is currently set for it.
type fakeGCP struct {
	mu       sync.Mutex
	status   map[string]int
	body     map[string]string
	srv      *httptest.Server
	requests []string
	// v3 lists the Resource Manager requests ("path?query") in arrival order.
	v3 []string
}

func newFakeGCP(t *testing.T) *fakeGCP {
	f := &fakeGCP{status: map[string]int{}, body: map[string]string{}}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/v3/") {
			f.mu.Lock()
			f.v3 = append(f.v3, r.URL.Path+"?"+r.URL.RawQuery)
			st, body := f.status[r.URL.Path], f.body[r.URL.Path]
			f.mu.Unlock()
			if st == 0 {
				st, body = 200, "{}"
			}
			w.WriteHeader(st)
			w.Write([]byte(body))
			return
		}
		const pre, post = "/compute/v1/projects/", "/aggregated/instances"
		p := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, pre), post)
		f.mu.Lock()
		st, body := f.status[p], f.body[p]
		f.requests = append(f.requests, r.Header.Get("Authorization")+" "+r.URL.Path)
		f.mu.Unlock()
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
	return fmt.Sprintf(`{"name":%q,"status":"RUNNING","zone":"https://x/zones/%s","labels":{"env":%q},"networkInterfaces":[{"networkIP":%q}]}`,
		name, zone, env, ip)
}

func gcpItems(unreachables string, zones map[string][]string) string {
	var parts []string
	for z, insts := range zones {
		parts = append(parts, fmt.Sprintf(`"zones/%s":{"instances":[%s]}`, z, strings.Join(insts, ",")))
	}
	return fmt.Sprintf(`{"items":{%s},"unreachables":[%s]}`, strings.Join(parts, ","), unreachables)
}

// gcpEnv wires the env to the fake API and a fake gcloud printing a token.
func (e *env) gcpEnv(f *fakeGCP) {
	e.t.Helper()
	bin := filepath.Join(e.root, "fakebin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		e.t.Fatal(err)
	}
	script := "#!/bin/sh\n[ \"$1 $2 $3\" = \"auth application-default print-access-token\" ] || exit 9\necho fake-adc-token\n"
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
`)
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
		t.Errorf("requests did not carry the gcloud ADC token: %v", f.requests)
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
	contains(t, r.stdout, "gcp: partial")
	contains(t, r.stdout, "proj-a: zones unreachable: eu-w1-b")
	contains(t, r.stdout, "proj-b: no access")

	r = e.runC("search")
	contains(t, r.stdout, "web-3")    // answered zone replaced
	notContains(t, r.stdout, "web-1") // dead host in answered zone is gone
	contains(t, r.stdout, "web-2")    // unreachable zone retained
	contains(t, r.stdout, "db-1")     // failed project keeps old data
	for _, l := range strings.Split(r.stdout, "\n") {
		if strings.HasPrefix(l, "db-1") || strings.HasPrefix(l, "web-2") {
			contains(t, l, "(stale)")
		}
	}
}
