package gcp_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/engine"
	"github.com/tspotts/helium-hellbender/internal/gcp"
)

// Request fields (spec #331): when the Source lists fields, each page asks for
// those parts of every instance, wrapped in the paging the fetch needs. With
// none listed the request has no fields parameter and whole instances return.
func TestRequestFieldsAreWrappedInThePagingFields(t *testing.T) {
	for _, tc := range []struct {
		name   string
		fields []string
		want   string
	}{
		{"none", nil, ""},
		{"listed", []string{"id", "name", "networkInterfaces(networkIP,accessConfigs/natIP)"},
			"nextPageToken,unreachables,items/*/instances(id,name,networkInterfaces(networkIP,accessConfigs/natIP))"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake(t)
			var got string
			var present bool
			f.handle(instancesPath("proj-a"), func(w http.ResponseWriter, r *http.Request) {
				got = r.URL.Query().Get("fields")
				_, present = r.URL.Query()["fields"]
				json.NewEncoder(w).Encode(map[string]any{"items": zoneItems("z1", instance("one", "z1", "10.0.0.1"))})
			})
			res := fetch(t, gcp.Options{Projects: []string{"proj-a"}, Fields: tc.fields}, f.client())
			if res.Scopes[0].Status != "ok" {
				t.Fatalf("scope = %+v", res.Scopes[0])
			}
			if got != tc.want || present != (tc.want != "") {
				t.Errorf("fields = %q (sent: %v), want %q", got, present, tc.want)
			}
		})
	}
}

// A Template that is empty for every instance of a project is a warning on its
// Scope (spec #331, #338); the Scope still syncs ok.
func TestTemplateEmptyForEveryInstanceWarnsOnTheScope(t *testing.T) {
	f := newFake(t)
	f.json(instancesPath("proj-a"), 200, map[string]any{"items": zoneItems("z1", instance("one", "z1", "10.0.0.1"))})
	label := "typo"
	e, err := engine.New(engine.Spec{
		HostName: "{{ .name }}",
		Rows:     []engine.RowSpec{{Label: &label, Value: "{{ .machneType }}"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	sc := fetch(t, gcp.Options{Projects: []string{"proj-a"}, Engine: e}, f.client()).Scopes[0]
	if sc.Status != "ok" || len(sc.Warnings) != 1 || !strings.Contains(sc.Warnings[0], "typo") {
		t.Errorf("scope = %s warnings %q", sc.Status, sc.Warnings)
	}
}

// A Template that cannot be rendered for an instance fails the Scope, naming
// the instance.
func TestRenderErrorFailsTheScope(t *testing.T) {
	f := newFake(t)
	f.json(instancesPath("proj-a"), 200, map[string]any{"items": zoneItems("z1", instance("one", "z1", "10.0.0.1"))})
	e, err := engine.New(engine.Spec{HostName: "{{ .name.x.y }}"})
	if err != nil {
		t.Fatal(err)
	}
	sc := fetch(t, gcp.Options{Projects: []string{"proj-a"}, Engine: e}, f.client()).Scopes[0]
	if sc.Status != "failed" || !strings.Contains(sc.Err, "one") {
		t.Errorf("scope = %s %q", sc.Status, sc.Err)
	}
}

func TestRequestShapeAndPagination(t *testing.T) {
	f := newFake(t)
	var queries []map[string]string
	f.handle(instancesPath("proj-a"), func(w http.ResponseWriter, r *http.Request) {
		q := map[string]string{}
		for k := range r.URL.Query() {
			q[k] = r.URL.Query().Get(k)
		}
		q["_auth"] = r.Header.Get("Authorization")
		q["_quota"] = r.Header.Get("X-Goog-User-Project")
		queries = append(queries, q)
		if r.URL.Query().Get("pageToken") == "" {
			json.NewEncoder(w).Encode(map[string]any{"items": zoneItems("z1", instance("one", "z1", "10.0.0.1")), "nextPageToken": "tok2"})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"items": zoneItems("z2", instance("two", "z2", "10.0.0.2"))})
	})

	res := fetch(t, gcp.Options{Projects: []string{"proj-a"}, QuotaProject: "billing-proj"}, f.client())

	if got := len(res.Scopes[0].Observations); got != 2 {
		t.Fatalf("observations = %d, scope = %+v", got, res.Scopes[0])
	}
	if len(queries) != 2 || queries[1]["pageToken"] != "tok2" {
		t.Fatalf("queries = %+v", queries)
	}
	q := queries[0]
	if q["maxResults"] != "500" || q["returnPartialSuccess"] != "true" || q["filter"] != `status="RUNNING"` ||
		q["_auth"] != "Bearer test-token" || q["_quota"] != "billing-proj" {
		t.Errorf("query = %+v", q)
	}
}
