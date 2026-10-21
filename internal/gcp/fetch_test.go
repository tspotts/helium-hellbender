package gcp_test

import (
	"context"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/gcp"
	"github.com/tspotts/helium-hellbender/internal/model"
)

func TestRunningInstanceBecomesObservation(t *testing.T) {
	f := newFake(t)
	f.json(instancesPath("proj-a"), 200, map[string]any{
		"items": map[string]any{
			"zones/us-central1-a": map[string]any{"instances": []any{map[string]any{
				"name": "web-1", "id": "123", "status": "RUNNING",
				"zone":        "https://www.googleapis.com/compute/v1/projects/proj-a/zones/us-central1-a",
				"machineType": "https://www.googleapis.com/compute/v1/projects/proj-a/zones/us-central1-a/machineTypes/e2-small",
				"labels":      map[string]string{"env": "prod", "team": "web", "os": "debian"},
				"networkInterfaces": []any{map[string]any{
					"networkIP":     "10.0.0.5",
					"accessConfigs": []any{map[string]any{"natIP": "34.1.2.3"}},
				}},
			}}},
			"zones/europe-west1-b": map[string]any{"warning": map[string]any{"code": "NO_RESULTS_ON_PAGE"}},
		},
	})

	res := gcp.Fetch(context.Background(), "gcp", gcp.Options{
		Projects: []string{"proj-a"}, EnvironmentLabels: []string{"env", "environment"}, OSLabel: "os",
	}, f.client())

	if len(res.Scopes) != 1 {
		t.Fatalf("scopes = %+v", res.Scopes)
	}
	sc := res.Scopes[0]
	if sc.Scope != "proj-a" || sc.Status != model.StatusOK {
		t.Fatalf("scope = %+v", sc)
	}
	if len(sc.Observations) != 1 {
		t.Fatalf("obs = %+v", sc.Observations)
	}
	o := sc.Observations[0]
	if o.Source != "gcp" || o.Scope != "proj-a" || o.Name != "web-1.us-central1-a.c.proj-a.internal" || o.Environment != "prod" || o.OS != "debian" {
		t.Errorf("obs = %+v", o)
	}
	if len(o.Addresses) != 2 ||
		o.Addresses[0] != (model.Address{Kind: model.KindInternal, Value: "10.0.0.5"}) ||
		o.Addresses[1] != (model.Address{Kind: model.KindExternal, Value: "34.1.2.3"}) {
		t.Errorf("addresses = %+v", o.Addresses)
	}
	if o.Project != "proj-a" {
		t.Errorf("Project = %q, want proj-a", o.Project)
	}
	if o.Attributes["project"] != "proj-a" || o.Attributes["zone"] != "us-central1-a" ||
		o.Attributes["status"] != "RUNNING" || o.Attributes["machine_type"] != "e2-small" ||
		o.Attributes["domain"] != "c.proj-a.internal" {
		t.Errorf("attrs = %+v", o.Attributes)
	}
	if len(o.Labels) != 3 || o.Labels[0] != "env=prod" {
		t.Errorf("labels = %+v", o.Labels)
	}
}

func TestInstanceWithoutZoneKeepsShortName(t *testing.T) {
	f := newFake(t)
	f.json(instancesPath("proj-a"), 200, map[string]any{
		"items": map[string]any{"zones/z": map[string]any{"instances": []any{map[string]any{
			"name": "web-1", "status": "RUNNING",
		}}}},
	})
	res := gcp.Fetch(context.Background(), "gcp", gcp.Options{Projects: []string{"proj-a"}}, f.client())
	if got := res.Scopes[0].Observations[0].Name; got != "web-1" {
		t.Errorf("name = %q", got)
	}
}
