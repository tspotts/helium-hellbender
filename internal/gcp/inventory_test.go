package gcp_test

import (
	"encoding/json/v2"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/gcp"
	"github.com/tspotts/helium-hellbender/internal/model"
)

// Software inventory (#413, ADR 0016): the GCP Source also asks OS Config for
// each zone's inventory when inventory_packages is set.

func inventoriesPath(project, zone string) string {
	return "/v1/projects/" + project + "/locations/" + zone + "/instances/-/inventories"
}

// UNVERIFIED: guessed shape of an instance carrying the id the inventory joins on
func instanceWithID(name, id, zone, ip string) map[string]any {
	in := instance(name, zone, ip)
	in["id"] = id
	return in
}

// One OS Config inventory (view FULL), as inventories.list returns it, built
// to the shape of the recording in testdata/osconfig_inventories_full.json. The
// name carries the project number and the numeric Compute instance id.
func inventory(id, zone, updated string, pkgs map[string]string) map[string]any {
	items := map[string]any{}
	for name, ver := range pkgs {
		items["pkg-"+name] = map[string]any{
			"id": "pkg-" + name, "originType": "INVENTORY_REPORT", "type": "INSTALLED_PACKAGE",
			"installedPackage": map[string]any{"aptPackage": map[string]any{
				"packageName": name, "architecture": "amd64", "version": ver,
			}},
		}
	}
	return map[string]any{
		"name":       "projects/559529123267/locations/" + zone + "/instances/" + id + "/inventory",
		"updateTime": updated,
		"osInfo": map[string]any{
			"longName": "Ubuntu 26.04.1 LTS", "shortName": "ubuntu", "version": "26.04",
			"kernelRelease": "7.0.0-1014-gcp", "osconfigAgentVersion": "20251028.00-0ubuntu2",
		},
		"items": items,
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func rowsOf(o model.Observation) map[string]string {
	rows := map[string]string{}
	for _, r := range o.Rows {
		rows[r.Group+"/"+r.Label] = r.Values.String()
	}
	return rows
}

func osconfigRequests(f *fakeAPI) []*http.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []*http.Request
	for _, r := range f.requests {
		if strings.HasPrefix(r.URL.Path, "/v1/projects/") {
			out = append(out, r)
		}
	}
	return out
}

func TestWithoutInventoryPackagesNoOSConfigRequestIsMade(t *testing.T) {
	f := newFake(t)
	f.json(instancesPath("proj-a"), 200, map[string]any{
		"items": zoneItems("us-central1-a", instanceWithID("web-1", "111", "us-central1-a", "10.0.0.5")),
	})

	res := fetch(t, gcp.Options{Projects: []string{"proj-a"}}, f.client())

	if res.Scopes[0].Status != model.StatusOK {
		t.Fatalf("scope = %+v", res.Scopes[0])
	}
	if got := osconfigRequests(f); len(got) != 0 {
		t.Errorf("OS Config was called with the key unset: %d requests", len(got))
	}
}

// The request we build: one list per zone that holds instances, view FULL, the
// quota project in the header, and id and zone added to the Request fields.
func TestInventoryIsListedOncePerZoneWithInstances(t *testing.T) {
	f := newFake(t)
	f.json(instancesPath("proj-a"), 200, map[string]any{
		"items": map[string]any{
			"zones/us-central1-a":  map[string]any{"instances": []any{instanceWithID("web-1", "111", "us-central1-a", "10.0.0.5")}},
			"zones/us-east1-b":     map[string]any{"instances": []any{instanceWithID("web-2", "222", "us-east1-b", "10.0.0.6")}},
			"zones/europe-west1-b": map[string]any{"warning": map[string]any{"code": "NO_RESULTS_ON_PAGE"}},
		},
	})
	f.json(inventoriesPath("proj-a", "us-central1-a"), 200, map[string]any{"inventories": []any{}})
	f.json(inventoriesPath("proj-a", "us-east1-b"), 200, map[string]any{"inventories": []any{}})

	fetch(t, gcp.Options{
		Projects:          []string{"proj-a"},
		QuotaProject:      "quota-proj",
		Fields:            []string{"name", "networkInterfaces(networkIP)"},
		InventoryPackages: []string{"mysql*"},
	}, f.client())

	var paths []string
	for _, r := range osconfigRequests(f) {
		paths = append(paths, r.URL.Path)
		q := r.URL.Query()
		if q.Get("view") != "FULL" || q.Get("pageSize") == "" {
			t.Errorf("%s query = %v, want view=FULL and a pageSize", r.URL.Path, q)
		}
		if got := r.Header.Get("x-goog-user-project"); got != "quota-proj" {
			t.Errorf("%s x-goog-user-project = %q, want quota-proj", r.URL.Path, got)
		}
	}
	want := []string{inventoriesPath("proj-a", "us-central1-a"), inventoriesPath("proj-a", "us-east1-b")}
	if !reflect.DeepEqual(paths, want) {
		t.Errorf("OS Config paths = %v, want %v (serial, one per zone with instances)", paths, want)
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range f.requests {
		if r.URL.Path != instancesPath("proj-a") {
			continue
		}
		fields, _ := url.QueryUnescape(r.URL.Query().Get("fields"))
		for _, need := range []string{"id", "zone"} {
			if !strings.Contains(fields, need) {
				t.Errorf("fields = %q, want %q added so the inventory can join", fields, need)
			}
		}
	}
}

func TestSoftwareRowsShowOSAndOnlyTheMatchingPackages(t *testing.T) {
	f := newFake(t)
	f.json(instancesPath("proj-a"), 200, map[string]any{
		"items": zoneItems("us-central1-a",
			instanceWithID("db-1", "111", "us-central1-a", "10.0.0.5"),
			instanceWithID("bare-1", "222", "us-central1-a", "10.0.0.6")),
	})
	f.json(inventoriesPath("proj-a", "us-central1-a"), 200, map[string]any{
		"inventories": []any{inventory("111", "us-central1-a", "2026-12-17T18:02:59.673187Z",
			map[string]string{"mysql-server": "8.0.36-0ubuntu1", "mysql-client": "8.0.36-0ubuntu1", "curl": "8.5.0"})},
	})

	res := fetch(t, gcp.Options{
		Projects:          []string{"proj-a"},
		InventoryPackages: []string{"mysql*"},
	}, f.client())

	sc := res.Scopes[0]
	if sc.Status != model.StatusOK || len(sc.Observations) != 2 {
		t.Fatalf("scope = %+v", sc)
	}
	byName := map[string]model.Observation{}
	for _, o := range sc.Observations {
		byName[strings.SplitN(o.Name, ".", 2)[0]] = o
	}

	db := rowsOf(byName["db-1"])
	for label, want := range map[string]string{
		"Software/os":                "Ubuntu 26.04.1 LTS",
		"Software/inventory_updated": "2026-12-17T18:02:59Z",
		"Software/mysql-server":      "8.0.36-0ubuntu1",
		"Software/mysql-client":      "8.0.36-0ubuntu1",
	} {
		if db[label] != want {
			t.Errorf("db-1 %s = %q, want %q (rows %v)", label, db[label], want, db)
		}
	}
	if _, ok := db["Software/curl"]; ok {
		t.Errorf("curl matches no glob and must not be kept: %v", db)
	}

	// An instance whose agent has not reported has no Software rows: not an error.
	for label := range rowsOf(byName["bare-1"]) {
		if strings.HasPrefix(label, "Software/") {
			t.Errorf("bare-1 has no inventory but shows %s", label)
		}
	}
}

// testdata/osconfig_inventories_full.json is a recording of inventories.list
// (view FULL) from a real project, cut to a few items, with the project number,
// instance id, hostname and page token replaced. Its items are installed apt
// packages plus one AVAILABLE_PACKAGE, which is not installed and must not show.
func TestRecordedInventoryYieldsTheInstalledPackagesThatMatch(t *testing.T) {
	raw, err := os.ReadFile("testdata/osconfig_inventories_full.json")
	if err != nil {
		t.Fatal(err)
	}
	var page map[string]any
	if err := json.Unmarshal(raw, &page); err != nil {
		t.Fatal(err)
	}
	delete(page, "nextPageToken") // the recording is one page of several; serve it as the last

	f := newFake(t)
	f.json(instancesPath("proj-a"), 200, map[string]any{
		"items": zoneItems("us-central1-a", instanceWithID("db-1", "1111111111111111111", "us-central1-a", "10.0.0.5")),
	})
	f.json(inventoriesPath("proj-a", "us-central1-a"), 200, page)

	res := fetch(t, gcp.Options{
		Projects:          []string{"proj-a"},
		InventoryPackages: []string{"percona-*", "mysql-common", "libtiff6"},
	}, f.client())

	sc := res.Scopes[0]
	if sc.Status != model.StatusOK || len(sc.Observations) != 1 {
		t.Fatalf("scope = %+v", sc)
	}
	rows := rowsOf(sc.Observations[0])
	for label, want := range map[string]string{
		"Software/os":                "Ubuntu 26.04.1 LTS",
		"Software/inventory_updated": "2026-12-17T18:23:00Z",
	} {
		if rows[label] != want {
			t.Errorf("%s = %q, want %q", label, rows[label], want)
		}
	}
	for _, name := range []string{"percona-server-server", "mysql-common"} {
		if rows["Software/"+name] == "" {
			t.Errorf("%s is installed and matches a glob, but has no row: %v", name, rows)
		}
	}
	for _, name := range []string{"curl", "openssl-provider-legacy", "libtiff6"} {
		if v, ok := rows["Software/"+name]; ok {
			t.Errorf("%s = %q: not matched, or only available and not installed", name, v)
		}
	}
}

// A Sample holds every package; `hh config check` applies the globs to it.
func TestKeepInventoryAppliesTheGlobsToASampledInstance(t *testing.T) {
	sampled := map[string]any{
		"name": "db-1", "labels": map[string]any{"env": "prod"},
		"inventory": map[string]any{
			"updated":  "2026-12-17T18:00:00Z",
			"packages": map[string]any{"mysql-server": "8.0.36", "curl": "8.5.0"},
		},
	}
	projected := gcp.Project(sampled, []string{"name"}) // inventory is no API field: Project drops it

	got := gcp.KeepInventory(projected, sampled, []string{"mysql*"}).(map[string]any)

	inv, _ := got["inventory"].(map[string]any)
	pkgs, _ := inv["packages"].(map[string]any)
	if !reflect.DeepEqual(pkgs, map[string]any{"mysql-server": "8.0.36"}) || inv["updated"] != "2026-12-17T18:00:00Z" {
		t.Errorf("inventory = %v", inv)
	}
	if _, ok := got["labels"]; ok {
		t.Errorf("the Request fields still apply: %v", got)
	}
	if again := gcp.KeepInventory(projected, sampled, nil); !reflect.DeepEqual(again, projected) {
		t.Errorf("with no globs the instance must be returned as it is: %v", again)
	}
}

func TestInventoryPagesAreFollowed(t *testing.T) {
	f := newFake(t)
	f.json(instancesPath("proj-a"), 200, map[string]any{
		"items": zoneItems("us-central1-a",
			instanceWithID("db-1", "111", "us-central1-a", "10.0.0.5"),
			instanceWithID("db-2", "222", "us-central1-a", "10.0.0.6")),
	})
	f.handle(inventoriesPath("proj-a", "us-central1-a"), func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("pageToken") == "" {
			w.Write([]byte(mustJSON(t, map[string]any{
				"inventories":   []any{inventory("111", "us-central1-a", "2026-12-17T18:00:00Z", map[string]string{"mysql-server": "8.0.36"})},
				"nextPageToken": "page2",
			})))
			return
		}
		w.Write([]byte(mustJSON(t, map[string]any{
			"inventories": []any{inventory("222", "us-central1-a", "2026-12-17T18:00:00Z", map[string]string{"mysql-server": "8.0.40"})},
		})))
	})

	res := fetch(t, gcp.Options{Projects: []string{"proj-a"}, InventoryPackages: []string{"mysql*"}}, f.client())

	got := map[string]string{}
	for _, o := range res.Scopes[0].Observations {
		got[strings.SplitN(o.Name, ".", 2)[0]] = rowsOf(o)["Software/mysql-server"]
	}
	want := map[string]string{"db-1": "8.0.36", "db-2": "8.0.40"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("mysql-server by host = %v, want %v", got, want)
	}
}

// ADR 0016: a project that denies or lacks OS Config still syncs its
// instances, with a warning naming it.
func TestOSConfigDeniedOrDisabledWarnsAndKeepsTheInstances(t *testing.T) {
	for _, status := range []int{403, 404} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			f := newFake(t)
			f.json(instancesPath("proj-a"), 200, map[string]any{
				"items": zoneItems("us-central1-a", instanceWithID("db-1", "111", "us-central1-a", "10.0.0.5")),
			})
			f.json(inventoriesPath("proj-a", "us-central1-a"), status,
				map[string]any{"error": map[string]any{"code": status, "message": "OS Config API has not been used"}})

			res := fetch(t, gcp.Options{Projects: []string{"proj-a"}, InventoryPackages: []string{"mysql*"}}, f.client())

			sc := res.Scopes[0]
			if sc.Status != model.StatusOK || len(sc.Observations) != 1 {
				t.Fatalf("scope = %+v, want ok with the instance kept", sc)
			}
			for label := range rowsOf(sc.Observations[0]) {
				if strings.HasPrefix(label, "Software/") {
					t.Errorf("no inventory was read but %s is shown", label)
				}
			}
			warned := false
			for _, w := range sc.Warnings {
				warned = warned || strings.Contains(w, "proj-a")
			}
			if !warned {
				t.Errorf("warnings = %q, want one naming proj-a", sc.Warnings)
			}
		})
	}
}

// ADR 0009 still holds for every other failure: the whole Scope fails and the
// Cache keeps what it had.
func TestOSConfigServerErrorFailsTheWholeScope(t *testing.T) {
	f := newFake(t)
	f.json(instancesPath("proj-a"), 200, map[string]any{
		"items": zoneItems("us-central1-a", instanceWithID("db-1", "111", "us-central1-a", "10.0.0.5")),
	})
	f.json(inventoriesPath("proj-a", "us-central1-a"), 500, map[string]any{"error": map[string]any{"code": 500, "message": "backend error"}})

	res := fetch(t, gcp.Options{Projects: []string{"proj-a"}, InventoryPackages: []string{"mysql*"}}, f.client())

	sc := res.Scopes[0]
	if sc.Status != model.StatusFailed || len(sc.Observations) != 0 {
		t.Errorf("scope = %+v, want failed with no Observations", sc)
	}
}

// A package installed twice (multi-arch apt, several kernels) is stored with
// the same version on every Sync, not whichever the map range met last.
func TestADuplicatedPackageKeepsTheGreatestVersionEveryTime(t *testing.T) {
	for range 20 {
		f := newFake(t)
		f.json(instancesPath("proj-a"), 200, map[string]any{
			"items": zoneItems("us-central1-a", instanceWithID("db-1", "111", "us-central1-a", "10.0.0.5")),
		})
		inv := inventory("111", "us-central1-a", "2026-12-17T18:00:00Z", map[string]string{"kernel": "5.14.0-1"})
		inv["items"].(map[string]any)["pkg-kernel-2"] = map[string]any{
			"id": "pkg-kernel-2", "originType": "INVENTORY_REPORT", "type": "INSTALLED_PACKAGE",
			"installedPackage": map[string]any{"aptPackage": map[string]any{
				"packageName": "kernel", "architecture": "amd64", "version": "5.14.0-2",
			}},
		}
		f.json(inventoriesPath("proj-a", "us-central1-a"), 200, map[string]any{"inventories": []any{inv}})

		res := fetch(t, gcp.Options{Projects: []string{"proj-a"}, InventoryPackages: []string{"kernel*"}}, f.client())

		if got := rowsOf(res.Scopes[0].Observations[0])["Software/kernel"]; got != "5.14.0-2" {
			t.Fatalf("kernel = %q, want 5.14.0-2", got)
		}
	}
}

// One zone that OS Config denies costs only that zone its Software rows.
func TestOSConfigDeniedInOneZoneKeepsTheOtherZonesInventory(t *testing.T) {
	f := newFake(t)
	f.json(instancesPath("proj-a"), 200, map[string]any{
		"items": map[string]any{
			"zones/us-central1-a": map[string]any{"instances": []any{instanceWithID("db-1", "111", "us-central1-a", "10.0.0.5")}},
			"zones/us-central1-b": map[string]any{"instances": []any{instanceWithID("db-2", "222", "us-central1-b", "10.0.0.6")}},
		},
	})
	f.json(inventoriesPath("proj-a", "us-central1-a"), 200, map[string]any{
		"inventories": []any{inventory("111", "us-central1-a", "2026-12-17T18:00:00Z", map[string]string{"mysql-server": "8.0.36"})},
	})
	// UNVERIFIED: a guessed OS Config 404 body, in the standard Google envelope.
	f.json(inventoriesPath("proj-a", "us-central1-b"), 404,
		map[string]any{"error": map[string]any{"code": 404, "message": "not found"}})

	res := fetch(t, gcp.Options{Projects: []string{"proj-a"}, InventoryPackages: []string{"mysql*"}}, f.client())

	sc := res.Scopes[0]
	got := map[string]string{}
	for _, o := range sc.Observations {
		got[strings.SplitN(o.Name, ".", 2)[0]] = rowsOf(o)["Software/mysql-server"]
	}
	if want := map[string]string{"db-1": "8.0.36", "db-2": ""}; !reflect.DeepEqual(got, want) {
		t.Errorf("mysql-server by host = %v, want %v", got, want)
	}
	if len(sc.Warnings) != 1 || !strings.Contains(sc.Warnings[0], "zone us-central1-b") {
		t.Errorf("warnings = %q, want one naming zone us-central1-b", sc.Warnings)
	}
}

// The denial text names OS Config, never Compute.
func TestOSConfigDisabledWarningNamesOSConfig(t *testing.T) {
	f := newFake(t)
	f.json(instancesPath("proj-a"), 200, map[string]any{
		"items": zoneItems("us-central1-a", instanceWithID("db-1", "111", "us-central1-a", "10.0.0.5")),
	})
	// UNVERIFIED: a guessed OS Config disabled-API body, in the standard envelope.
	f.json(inventoriesPath("proj-a", "us-central1-a"), 403, map[string]any{"error": map[string]any{
		"code": 403, "message": "OS Config API has not been used",
		"errors": []any{map[string]any{"reason": "accessNotConfigured"}},
	}})

	res := fetch(t, gcp.Options{Projects: []string{"proj-a"}, InventoryPackages: []string{"mysql*"}}, f.client())

	w := strings.Join(res.Scopes[0].Warnings, "\n")
	if !strings.Contains(w, "OS Config API is disabled") || strings.Contains(w, "Compute") {
		t.Errorf("warnings = %q", w)
	}
}

// A Sample keeps every package, including a name `*` would not match.
func TestAllPackagesKeepsANameWithASlash(t *testing.T) {
	sampled := map[string]any{"inventory": map[string]any{"packages": map[string]any{"Foo / Bar": "1.0"}}}
	got := gcp.KeepInventory(map[string]any{}, sampled, []string{gcp.AllPackages}).(map[string]any)
	pkgs := got["inventory"].(map[string]any)["packages"].(map[string]any)
	if pkgs["Foo / Bar"] != "1.0" {
		t.Errorf("packages = %v", pkgs)
	}
}
