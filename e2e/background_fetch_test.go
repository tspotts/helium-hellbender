package e2e

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func (f *fakeGCP) resetRequests() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = nil
}

func (f *fakeGCP) requested() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.requests, "\n")
}

func TestBackgroundSyncFetchesOnlyStaleGCPScopes(t *testing.T) {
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
	e := newEnv(t)
	// UNVERIFIED: guessed shape (empty knife result)
	argv := e.fakeKnife(`{"rows":[]}`, 0)
	e.chefConfig("")
	e.runC("sync")
	os.Remove(argv)

	if r := e.runC("sync", "--background"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if _, err := os.Stat(argv); err == nil {
		t.Error("knife ran for a fresh Chef Scope during a background sync")
	}
}

func TestBackgroundSyncRunsKnifeForStaleChefScope(t *testing.T) {
	e := newEnv(t)
	e.writeConfig("[settings]\nretry_after = \"0s\"\n[[source]]\nname = \"chef\"\ntype = \"chef\"\n")
	argv := e.fakeKnife("", 1)
	e.runC("sync") // fails -> Stale
	os.Remove(argv)

	e.runC("sync", "--background")
	b, err := os.ReadFile(argv)
	if err != nil {
		t.Fatalf("knife did not run for a Stale Chef Scope: %v", err)
	}
	contains(t, string(b), "search\nnode\n*:*\n-F\njson\n-f\n")
}

func TestExplicitSyncRunsKnifeForFreshChefScope(t *testing.T) {
	e := newEnv(t)
	// UNVERIFIED: guessed shape (empty knife result)
	argv := e.fakeKnife(`{"rows":[]}`, 0)
	e.chefConfig("")
	e.runC("sync")
	os.Remove(argv)

	e.runC("sync")
	if _, err := os.Stat(argv); err != nil {
		t.Errorf("explicit sync must fetch a fresh Chef Scope: %v", err)
	}
}

func TestBackgroundSyncFetchesOnlyScopesNotYetInCache(t *testing.T) {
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
