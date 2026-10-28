package e2e

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/chef/fakechef"
)

// syncChef runs a sync and returns how many requests the fake Chef Server has
// seen, so a later count shows whether Chef was asked again.
func (e *env) syncChef(f *chefFake) int {
	e.t.Helper()
	e.runC("sync")
	return len(f.Requests())
}

func (f *fakeGCP) resetRequests() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = nil
	f.v3 = nil
}

func (f *fakeGCP) v3Requested() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.v3, "\n")
}

func (f *fakeGCP) requested() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.requests, "\n")
}

func TestBackgroundSyncFetchesOnlyStaleGCPScopes(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFakeGCP(t)
	e.gcpEnv(f)
	e.writeConfig(`[settings]
retry_after = "0s"
[[source]]
name = "gcp"
type = "gcp"
projects = ["proj-a", "proj-b", "proj-c"]
` + gcpT())
	for _, p := range []string{"proj-a", "proj-b", "proj-c"} {
		f.set(p, 200, gcpItems("", map[string][]string{"z": {gcpInstance("host-"+p, "z", "10.0.0.1", "prod")}}))
	}
	e.runC("sync")
	// UNVERIFIED: guessed shape (403 body, as in gcp_test.go)
	f.set("proj-b", 403, `{"error":{"code":403,"message":"denied","errors":[{"reason":"forbidden"}]}}`)
	e.runC("sync") // proj-b fails -> Stale
	f.set("proj-b", 200, gcpItems("", map[string][]string{"z": {gcpInstance("host-b-new", "z", "10.0.0.2", "prod")}}))
	f.resetRequests()

	if r := e.runC("sync", "--background"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	got := f.requested()
	contains(t, got, "/projects/proj-b/")
	notContains(t, got, "/projects/proj-a/")
	notContains(t, got, "/projects/proj-c/")
	contains(t, e.runC("search").stdout, "host-b-new")
}

func TestExplicitSyncFetchesEveryGCPScope(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFakeGCP(t)
	e.gcpEnv(f)
	e.writeConfig("[[source]]\nname = \"gcp\"\ntype = \"gcp\"\nprojects = [\"proj-a\", \"proj-b\"]\n" + gcpT())
	e.runC("sync")
	f.resetRequests()

	e.runC("sync")
	got := f.requested()
	contains(t, got, "/projects/proj-a/")
	contains(t, got, "/projects/proj-b/")
}

func TestBackgroundSyncDoesNotAskChefForAFreshChefScope(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := e.fakeChef() // no nodes
	e.chefConfig("")
	before := e.syncChef(f)

	if r := e.runC("sync", "--background"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if got := len(f.Requests()); got != before {
		t.Errorf("Chef was asked %d more times for a fresh Chef Scope during a background sync", got-before)
	}
}

func TestBackgroundSyncAsksChefForAStaleChefScope(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := e.fakeChef()
	e.writeConfig("[settings]\nretry_after = \"0s\"\n" + e.chefSource(""))
	f.SetInject(func(int, *http.Request) *fakechef.Response {
		// UNVERIFIED: guessed shape (401 body)
		return &fakechef.Response{Status: 401, Body: `{"error":["Invalid signature"]}`}
	})
	before := e.syncChef(f) // fails -> Stale
	f.SetInject(nil)

	e.runC("sync", "--background")
	if got := len(f.Requests()); got <= before {
		t.Errorf("Chef was not asked for a Stale Chef Scope (%d requests, %d before)", got, before)
	}
}

func TestExplicitSyncAsksChefForAFreshChefScope(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := e.fakeChef()
	e.chefConfig("")
	before := e.syncChef(f)

	e.runC("sync")
	if got := len(f.Requests()); got <= before {
		t.Errorf("explicit sync must fetch a fresh Chef Scope (%d requests, %d before)", got, before)
	}
}

func TestBackgroundSyncFetchesOnlyScopesNotYetInCache(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFakeGCP(t)
	e.gcpEnv(f)
	for _, p := range []string{"proj-a", "proj-b", "proj-d"} {
		f.set(p, 200, gcpItems("", map[string][]string{"z": {gcpInstance("host-"+p, "z", "10.0.0.1", "prod")}}))
	}
	cfg := "[[source]]\nname = \"gcp\"\ntype = \"gcp\"\nprojects = [%s]\n" + gcpT()
	e.writeConfig(fmt.Sprintf(cfg, `"proj-a", "proj-b"`))
	e.runC("sync")
	e.writeConfig(fmt.Sprintf(cfg, `"proj-a", "proj-b", "proj-d"`))
	f.resetRequests()

	if r := e.runC("sync", "--background"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	got := f.requested()
	contains(t, got, "/projects/proj-d/")
	notContains(t, got, "/projects/proj-a/")
	notContains(t, got, "/projects/proj-b/")
}

func TestBackgroundSyncBacksOffAFailedEnumeration(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFakeGCP(t)
	e.gcpEnv(f)
	e.writeConfig("[[source]]\nname = \"gcp\"\ntype = \"gcp\"\nfolders = [\"100\"]\n" + gcpT())
	// UNVERIFIED: guessed shape (403 body, as in gcp_test.go)
	f.set("/v3/projects", 403, `{"error":{"code":403,"message":"denied","errors":[{"reason":"forbidden"}]}}`)

	r := e.runC("sync", "--background")
	if r.code != 5 {
		t.Fatalf("first background sync exit = %d: %+v", r.code, r)
	}
	// The failed enumeration Scope is now Stale but inside its retry_after.
	if r := e.runC("sync", "--background"); r.code != 0 {
		t.Fatalf("second background sync should skip the backed-off Scope: %+v", r)
	}
}
