package gcp_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/gcp"
)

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

	res := gcp.Fetch(context.Background(), "gcp", gcp.Options{Projects: []string{"proj-a"}, QuotaProject: "billing-proj"}, f.client())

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
