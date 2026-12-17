package e2e

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
)

// An OS Config inventory (view FULL), built to the shape of the recording in
// internal/gcp/testdata/osconfig_inventories_full.json.
func osconfigInventories(id, zone string, pkgs map[string]string) string {
	var items []string
	for name, ver := range pkgs {
		items = append(items, fmt.Sprintf(`"pkg-%s":{"id":"pkg-%s","originType":"INVENTORY_REPORT","type":"INSTALLED_PACKAGE","installedPackage":{"aptPackage":{"packageName":%q,"architecture":"amd64","version":%q}}}`, name, name, name, ver))
	}
	return fmt.Sprintf(`{"inventories":[{"name":"projects/559529123267/locations/%s/instances/%s/inventory","updateTime":"2026-12-17T18:02:59.673187Z","osInfo":{"longName":"Ubuntu 26.04.1 LTS","version":"26.04"},"items":{%s}}]}`,
		zone, id, strings.Join(items, ","))
}

// inventoryEnv is two instances in one zone, a gcp Source that keeps the mysql
// packages, and an OS Config fake that has an inventory for the first only.
func inventoryEnv(t *testing.T) (*env, *fakeGCP) {
	t.Helper()
	e, f := gcpCredEnv(t)
	e.extraEnv = append(e.extraEnv, "GOOGLE_APPLICATION_CREDENTIALS="+e.writeFile("adc.json", adcAuthorizedUser))
	e.writeConfig(`[[source]]
name = "gcp"
type = "gcp"
projects = ["proj-a"]
quota_project = "billing-proj"
inventory_packages = ["mysql*"]
` + gcpT())
	f.set("proj-a", 200, gcpItems("", map[string][]string{
		"us-c1-a": {
			strings.Replace(gcpInstanceIn("proj-a", "db-1", "us-c1-a", "10.0.0.1", "prod"), `{"name"`, `{"id":"111","name"`, 1),
			strings.Replace(gcpInstanceIn("proj-a", "db-2", "us-c1-a", "10.0.0.2", "prod"), `{"name"`, `{"id":"222","name"`, 1),
		},
	}))
	f.osconfig = map[string]osconfigReply{
		"proj-a/us-c1-a": {200, osconfigInventories("111", "us-c1-a", map[string]string{"mysql-server": "8.0.36-0ubuntu1", "curl": "8.5.0"})},
	}
	return e, f
}

// The request the built binary sends, and what a Search then finds.
func TestGCPSyncReadsTheSoftwareInventoryAndSearchFindsAVersion(t *testing.T) {
	t.Parallel()
	e, f := inventoryEnv(t)

	r := e.runC("sync")
	if r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}
	contains(t, r.stdout, "gcp: ok (1 scopes, 2 hosts)")

	if len(f.osconfigReqs) != 1 {
		t.Fatalf("OS Config requests = %+v, want one (one zone with instances)", f.osconfigReqs)
	}
	req := f.osconfigReqs[0]
	if req.path != "/v1/projects/proj-a/locations/us-c1-a/instances/-/inventories" {
		t.Errorf("path = %q", req.path)
	}
	q, _ := url.ParseQuery(req.query)
	if q.Get("view") != "FULL" || q.Get("pageSize") == "" {
		t.Errorf("query = %q, want view=FULL and a pageSize", req.query)
	}
	if req.quotaProject != "billing-proj" {
		t.Errorf("X-Goog-User-Project = %q, want billing-proj", req.quotaProject)
	}

	found := e.runC("search", "mysql-server:8.0.36")
	if found.code != 0 {
		t.Fatalf("search: %+v", found)
	}
	contains(t, found.stdout, "db-1")
	if strings.Contains(found.stdout, "db-2") {
		t.Errorf("db-2 has no inventory and must not match: %s", found.stdout)
	}
	if kept := e.runC("search", "curl:8.5.0"); strings.Contains(kept.stdout, "db-1") {
		t.Errorf("curl matches no glob and must not be kept: %s", kept.stdout)
	}
}

// ADR 0016: OS Config denied for the project is a warning, not a failed Scope.
func TestGCPSyncWarnsWhenOSConfigIsDeniedAndKeepsTheHosts(t *testing.T) {
	t.Parallel()
	e, f := inventoryEnv(t)
	// UNVERIFIED: a guessed OS Config error body, in the shape of Google's
	// standard error envelope; no recording of a disabled OS Config API exists.
	f.osconfig = map[string]osconfigReply{
		"proj-a/us-c1-a": {403, `{"error":{"code":403,"message":"OS Config API has not been used in project","errors":[{"reason":"accessNotConfigured"}]}}`},
	}

	r := e.runC("sync")
	if r.code != 0 {
		t.Fatalf("sync exit = %d, want 0: %+v", r.code, r)
	}
	contains(t, r.stdout, "gcp: ok (1 scopes, 2 hosts)")
	contains(t, r.stdout+r.stderr, "no Software inventory for project proj-a, zone us-c1-a")
	contains(t, r.stdout+r.stderr, "OS Config API is disabled")
	if strings.Contains(r.stdout+r.stderr, "Compute Engine API") {
		t.Errorf("the warning must not blame Compute: %s%s", r.stdout, r.stderr)
	}
}

// Anything but a denial fails the Scope and the Cache keeps what it had.
func TestGCPSyncFailsTheScopeWhenOSConfigErrors(t *testing.T) {
	t.Parallel()
	e, f := inventoryEnv(t)
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("first sync: %+v", r)
	}
	f.mu.Lock()
	// UNVERIFIED: a guessed 500 body, in the standard Google error envelope.
	f.osconfig = map[string]osconfigReply{"proj-a/us-c1-a": {500, `{"error":{"code":500,"message":"backend error"}}`}}
	f.mu.Unlock()

	r := e.runC("sync")
	if r.code != 5 {
		t.Fatalf("sync exit = %d, want 5: %+v", r.code, r)
	}
	contains(t, r.stdout, "OS Config inventories in us-c1-a")
	if kept := e.runC("search", "db-1"); !strings.Contains(kept.stdout, "db-1") {
		t.Errorf("the failed Scope must keep its cached Hosts: %s", kept.stdout)
	}
}
