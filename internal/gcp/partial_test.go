package gcp_test

import (
	"context"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/gcp"
	"github.com/tspotts/helium-hellbender/internal/model"
)

func TestUnreachablesMakeProjectPartialAndNameTheZones(t *testing.T) {
	f := newFake(t)
	f.json(instancesPath("proj-a"), 200, map[string]any{
		"items": zoneItems("us-central1-a", instance("up", "us-central1-a", "10.0.0.1")),
		"unreachables": []string{
			"projects/proj-a/zones/europe-west4-a",
			"https://www.googleapis.com/compute/v1/projects/proj-a/zones/asia-east1-b",
		},
		"warning": map[string]any{"code": "UNREACHABLE"},
	})

	res := gcp.Fetch(context.Background(), "gcp", gcp.Options{Projects: []string{"proj-a"}}, f.client())

	sc := res.Scopes[0]
	if sc.Status != model.StatusPartial {
		t.Fatalf("status = %q, want partial: %+v", sc.Status, sc)
	}
	if len(sc.Observations) != 1 {
		t.Errorf("observations = %+v", sc.Observations)
	}
	want := []string{"asia-east1-b", "europe-west4-a"}
	if len(sc.UnreachableZones) != 2 || sc.UnreachableZones[0] != want[0] || sc.UnreachableZones[1] != want[1] {
		t.Errorf("unreachable zones = %v, want %v", sc.UnreachableZones, want)
	}
	if sc.Err == "" || !strings.Contains(sc.Err, "europe-west4-a") {
		t.Errorf("err = %q should name the unreachable zones", sc.Err)
	}
}
