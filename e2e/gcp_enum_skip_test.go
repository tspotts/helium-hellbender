package e2e

import (
	"testing"
	"time"
)

const gcpDenied = `{"error":{"code":403,"message":"denied","errors":[{"reason":"forbidden"}]}}` // UNVERIFIED: guessed shape (as in gcp_test.go)

func projectsBody(ids ...string) string {
	s := ""
	for i, id := range ids {
		if i > 0 {
			s += ","
		}
		s += `{"projectId":"` + id + `","state":"ACTIVE"}`
	}
	return `{"projects":[` + s + `]}`
}

func (f *fakeGCP) okProject(p, host string) {
	f.set(p, 200, gcpItems("", map[string][]string{"z": {gcpInstance(host, "z", "10.0.0.1", "prod")}}))
}

// partialProject answers with a zone the API could not reach, so the Scope is
// partial (Stale) but not failed.
func (f *fakeGCP) partialProject(p, host string) {
	f.set(p, 200, gcpItems(`"zones/z2"`, map[string][]string{"z": {gcpInstance(host, "z", "10.0.0.1", "prod")}}))
}

func folderConfig(settings, extra string) string {
	return "[settings]\nretry_after = \"0s\"\n" + settings + "\n[[source]]\nname = \"gcp\"\ntype = \"gcp\"\nfolders = [\"100\"]\n" + extra + gcpT()
}

func TestBackgroundSyncSkipsEnumerationWhileLastEnumerationIsFresh(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFakeGCP(t)
	e.gcpEnv(f)
	e.writeConfig(folderConfig("", ""))
	f.set("/v3/projects", 200, projectsBody("proj-a", "proj-b"))
	f.okProject("proj-a", "host-a")
	f.partialProject("proj-b", "host-b")
	e.runC("sync")
	f.okProject("proj-b", "host-b-new")
	f.resetRequests()

	if r := e.runC("sync", "--background"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if got := f.v3Requested(); got != "" {
		t.Errorf("background sync enumerated:\n%s", got)
	}
	got := f.requested()
	contains(t, got, "/projects/proj-b/")
	notContains(t, got, "/projects/proj-a/")
	contains(t, e.runC("search").stdout, "host-b-new")
}

func TestBackgroundSyncEnumeratesOnceLastEnumerationIsOlderThanSourceStaleAfter(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFakeGCP(t)
	e.gcpEnv(f)
	// The per-Source override, not the global threshold, governs.
	e.writeConfig(folderConfig("stale_after = \"1h\"", "stale_after = \"1s\"\n"))
	f.set("/v3/projects", 200, projectsBody("proj-a"))
	f.okProject("proj-a", "host-a")
	f.okProject("proj-new", "host-new")
	e.runC("sync")
	f.set("/v3/projects", 200, projectsBody("proj-a", "proj-new"))
	time.Sleep(1200 * time.Millisecond)
	f.resetRequests()

	if r := e.runC("sync", "--background"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	v3 := f.v3Requested()
	contains(t, v3, "/v3/projects?pageSize=500&parent=folders%2F100")
	contains(t, v3, "/v3/folders?pageSize=500&parent=folders%2F100")
	contains(t, e.runC("search").stdout, "host-new")
}

func TestExplicitSyncEnumeratesEveryTimeAndRefreshesTheTimestamp(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFakeGCP(t)
	e.gcpEnv(f)
	e.writeConfig(folderConfig("stale_after = \"2s\"", ""))
	f.set("/v3/projects", 200, projectsBody("proj-a"))
	f.partialProject("proj-a", "host-a")
	e.runC("sync")
	time.Sleep(1200 * time.Millisecond)
	f.resetRequests()
	e.runC("sync")
	contains(t, f.v3Requested(), "/v3/projects?")
	time.Sleep(1200 * time.Millisecond)
	f.resetRequests()

	// 2.4s after the first sync but 1.2s after the explicit one: still fresh.
	e.runC("sync", "--background") // exits 5: the project is partial again
	if got := f.v3Requested(); got != "" {
		t.Errorf("explicit sync did not refresh the timestamp; background enumerated:\n%s", got)
	}
	contains(t, f.requested(), "/projects/proj-a/")
}

func TestFailedProjectScopeForcesEnumerationAndDeletedProjectIsPruned(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFakeGCP(t)
	e.gcpEnv(f)
	e.writeConfig(folderConfig("", ""))
	f.set("/v3/projects", 200, projectsBody("proj-a", "proj-b"))
	f.okProject("proj-a", "host-a")
	f.okProject("proj-b", "host-b")
	e.runC("sync")
	f.set("proj-b", 403, gcpDenied)
	e.runC("sync") // proj-b failed, its old Observations are kept
	f.set("/v3/projects", 200, projectsBody("proj-a"))
	f.resetRequests()

	if r := e.runC("sync", "--background"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	contains(t, f.v3Requested(), "/v3/projects?")
	out := e.runC("search").stdout
	contains(t, out, "host-a")
	notContains(t, out, "host-b")
}

func TestPartialEnumerationFailureLeavesTheTimestampUnchanged(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFakeGCP(t)
	e.gcpEnv(f)
	e.writeConfig(folderConfig("stale_after = \"2s\"", ""))
	f.set("/v3/projects", 200, projectsBody("proj-a"))
	f.okProject("proj-a", "host-a")
	e.runC("sync")
	time.Sleep(1200 * time.Millisecond)
	f.set("/v3/projects", 403, gcpDenied)
	if r := e.runC("sync"); r.code != 5 {
		t.Fatalf("exit = %d: %+v", r.code, r)
	}
	time.Sleep(1000 * time.Millisecond)
	f.set("/v3/projects", 200, projectsBody("proj-a"))
	f.resetRequests()

	// 2.2s after the only successful enumeration, 1s after the failed one.
	e.runC("sync", "--background")
	contains(t, f.v3Requested(), "/v3/projects?")
}

func TestSkippedEnumerationKeepsCachedProjectsAndMergesEditedProjects(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFakeGCP(t)
	e.gcpEnv(f)
	e.writeConfig(folderConfig("", ""))
	f.set("/v3/projects", 200, projectsBody("found-1", "found-2"))
	f.partialProject("found-1", "host-1")
	f.partialProject("found-2", "host-2")
	f.okProject("explicit", "host-explicit")
	e.runC("sync")
	f.set("/v3/projects", 403, gcpDenied)
	e.runC("sync") // folders/100 is now a failed Scope; the timestamp stays
	// Editing projects alone does not change the discovery config.
	e.writeConfig(folderConfig("", "projects = [\"explicit\"]\n"))
	f.resetRequests()

	e.runC("sync", "--background") // exits 5: the found projects are partial again
	if got := f.v3Requested(); got != "" {
		t.Errorf("background sync enumerated:\n%s", got)
	}
	got := f.requested()
	contains(t, got, "/projects/found-1/")
	contains(t, got, "/projects/found-2/")
	contains(t, got, "/projects/explicit/")
	notContains(t, got, "folders")
	out := e.runC("search").stdout
	contains(t, out, "host-1")
	contains(t, out, "host-2")
	contains(t, out, "host-explicit")
}

func TestEditingDiscoveryConfigForcesBackgroundEnumeration(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, extra string
		want        []string
	}{
		{"added folder", "", []string{"/v3/projects?pageSize=500&parent=folders%2F300"}},
		{"added organization", "include = [\"proj-*\"]\norganizations = [\"900\"]\n", []string{"/v3/projects?pageSize=500&parent=organizations%2F900"}},
		{"widened include", "include = [\"proj-*\", \"other-*\"]\n", []string{"/v3/projects?pageSize=500&parent=folders%2F100"}},
		{"added exclude", "include = [\"proj-*\"]\nexclude = [\"proj-a\"]\n", []string{"/v3/projects?pageSize=500&parent=folders%2F100"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			f := newFakeGCP(t)
			e.gcpEnv(f)
			first := "include = [\"proj-*\"]\n" + gcpT()
			e.writeConfig(folderConfig("", first))
			f.set("/v3/projects", 200, projectsBody("proj-a"))
			f.okProject("proj-a", "host-a")
			e.runC("sync")
			cfg := folderConfig("", tt.extra)
			if tt.name == "added folder" {
				cfg = "[settings]\nretry_after = \"0s\"\n\n[[source]]\nname = \"gcp\"\ntype = \"gcp\"\nfolders = [\"100\", \"300\"]\ninclude = [\"proj-*\"]\n"
			}
			e.writeConfig(cfg)
			f.resetRequests()

			if r := e.runC("sync", "--background"); r.code != 0 {
				t.Fatalf("%+v", r)
			}
			for _, w := range tt.want {
				contains(t, f.v3Requested(), w)
			}
		})
	}
}
