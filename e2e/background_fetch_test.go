package e2e

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// syncThenForgetKnife runs a sync and clears the fake knife's argv log, so a
// later existence check shows whether knife ran again.
func (e *env) syncThenForgetKnife(argv string) {
	e.t.Helper()
	e.runC("sync")
	os.Remove(argv)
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
`)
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
	e.writeConfig("[[source]]\nname = \"gcp\"\ntype = \"gcp\"\nprojects = [\"proj-a\", \"proj-b\"]\n")
	e.runC("sync")
	f.resetRequests()

	e.runC("sync")
	got := f.requested()
	contains(t, got, "/projects/proj-a/")
	contains(t, got, "/projects/proj-b/")
}

func TestBackgroundSyncDoesNotRunKnifeForFreshChefScope(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	// UNVERIFIED: guessed shape (empty knife result)
	argv := e.fakeKnife(`{"rows":[]}`, 0)
	e.chefConfig("")
	e.syncThenForgetKnife(argv)

	if r := e.runC("sync", "--background"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if _, err := os.Stat(argv); err == nil {
		t.Error("knife ran for a fresh Chef Scope during a background sync")
	}
}

func TestBackgroundSyncRunsKnifeForStaleChefScope(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.writeConfig("[settings]\nretry_after = \"0s\"\n[[source]]\nname = \"chef\"\ntype = \"chef_search\"\n")
	argv := e.fakeKnife("", 1)
	e.syncThenForgetKnife(argv) // fails -> Stale

	e.runC("sync", "--background")
	b, err := os.ReadFile(argv)
	if err != nil {
		t.Fatalf("knife did not run for a Stale Chef Scope: %v", err)
	}
	contains(t, string(b), "search\nnode\n*:*\n-F\njson\n-f\n")
}

func TestExplicitSyncRunsKnifeForFreshChefScope(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	// UNVERIFIED: guessed shape (empty knife result)
	argv := e.fakeKnife(`{"rows":[]}`, 0)
	e.chefConfig("")
	e.syncThenForgetKnife(argv)

	e.runC("sync")
	if _, err := os.Stat(argv); err != nil {
		t.Errorf("explicit sync must fetch a fresh Chef Scope: %v", err)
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
	cfg := "[[source]]\nname = \"gcp\"\ntype = \"gcp\"\nprojects = [%s]\n"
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
	e.writeConfig("[[source]]\nname = \"gcp\"\ntype = \"gcp\"\nfolders = [\"100\"]\n")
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
