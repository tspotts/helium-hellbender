package e2e

import "testing"

func TestGCPFailedEnumerationDoesNotPruneEnumeratedProjects(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFakeGCP(t)
	e.gcpEnv(f)
	e.writeConfig(`[[source]]
name = "gcp"
type = "gcp"
folders = ["100"]
exclude = ["*-scratch"]
` + gcpT())
	// UNVERIFIED: guessed shape (the /v3/projects bodies)
	f.set("/v3/projects", 200, `{"projects":[{"projectId":"found-1","state":"ACTIVE"},{"projectId":"x-scratch","state":"ACTIVE"}]}`)
	// UNVERIFIED: guessed shape (the instance list)
	f.set("found-1", 200, gcpItems("", map[string][]string{"z1": {gcpInstance("kept-host", "z1", "10.0.0.1", "prod")}}))

	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	contains(t, e.runC("search").stdout, "kept-host")

	f.set("/v3/projects", 403, `{"error":{"code":403,"message":"denied","errors":[{"reason":"forbidden"}]}}`)
	r := e.runC("sync")
	if r.code != 5 {
		t.Fatalf("exit = %d: %+v", r.code, r)
	}
	contains(t, r.stdout, "folders/100: enumerating projects")
	contains(t, e.runC("search").stdout, "kept-host")
}

func TestGCPConfigNeedsProjectsFoldersOrOrganizations(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.writeConfig("[[source]]\nname = \"gcp\"\ntype = \"gcp\"\n")
	r := e.runC("sync")
	if r.code != 1 {
		t.Fatalf("exit = %d: %+v", r.code, r)
	}
	contains(t, r.stderr, "projects, folders or organizations")
}
