package gcp_test

import (
	"encoding/json/v2"
	"net/http"
	"net/url"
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

// UNVERIFIED: guessed shape of one OS Config inventory (view FULL), as
// inventories.list returns it. The name carries the project number and the
// numeric Compute instance id.
func inventory(id, zone, updated string, pkgs map[string]string) map[string]any {
	items := map[string]any{}
	for name, ver := range pkgs {
		items["pkg-"+name] = map[string]any{
			"id": "pkg-" + name, "originType": "INSTALLED_PACKAGE",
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
