package gcp_test

import (
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/gcp"
	"github.com/tspotts/helium-hellbender/internal/model"
)

// Difference 4 (spec #331): a partial answer fails the whole Scope. Nothing of
// the half-fetched Scope is kept, and the error names the unreachable zones.
func TestUnreachablesFailTheWholeProjectAndNameTheZones(t *testing.T) {
	f := newFake(t)
	f.json(instancesPath("proj-a"), 200, map[string]any{
		"items": zoneItems("us-central1-a", instance("up", "us-central1-a", "10.0.0.1")),
		"unreachables": []string{
			"projects/proj-a/zones/europe-west4-a",
			"https://www.googleapis.com/compute/v1/projects/proj-a/zones/asia-east1-b",
		},
		"warning": map[string]any{"code": "UNREACHABLE"},
	})

	res := fetch(t, gcp.Options{Projects: []string{"proj-a"}}, f.client())

	sc := res.Scopes[0]
	if sc.Status != model.StatusFailed {
		t.Fatalf("status = %q, want failed: %+v", sc.Status, sc)
	}
	if len(sc.Observations) != 0 {
		t.Errorf("a failed Scope keeps no Observations: %+v", sc.Observations)
	}
	if !strings.Contains(sc.Err, "asia-east1-b") || !strings.Contains(sc.Err, "europe-west4-a") {
		t.Errorf("err = %q should name the unreachable zones", sc.Err)
	}
}
