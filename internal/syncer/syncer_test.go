package syncer

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tspotts/helium-hellbender/internal/cache"
	"github.com/tspotts/helium-hellbender/internal/config"
	"github.com/tspotts/helium-hellbender/internal/model"
)

// fakeAdapter returns canned Scope results and records the request it got.
type fakeAdapter struct {
	results []model.ScopeResult
	got     request
}

func (f *fakeAdapter) fetch(src config.Source, req request) fetched {
	f.got = req
	return fetched{results: f.results}
}

// withAdapter registers a fake adapter under the Source type "fake".
func withAdapter(t *testing.T, a adapter) {
	t.Helper()
	adapters["fake"] = a
	t.Cleanup(func() { delete(adapters, "fake") })
}

func openCache(t *testing.T) *cache.Cache {
	t.Helper()
	c, err := cache.Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func TestSyncAppliesFakeAdapterToCache(t *testing.T) {
	withAdapter(t, &fakeAdapter{results: []model.ScopeResult{{
		Scope: "s1", Status: model.StatusOK,
		Observations: []model.Observation{{Source: "fk", Scope: "s1", Name: "web1"}},
	}}})
	cfg := &config.Config{Sources: []config.Source{{Name: "fk", Type: "fake"}}}
	c := openCache(t)

	reps, err := Sync(cfg, c, nil, time.Unix(1_700_000_000, 0))
	if err != nil {
		t.Fatal(err)
	}
	if len(reps) != 1 || reps[0].Scopes != 1 || reps[0].Hosts != 1 || !reps[0].OK() {
		t.Fatalf("reports = %+v", reps)
	}
	obs, err := c.Observations()
	if err != nil {
		t.Fatal(err)
	}
	if len(obs) != 1 || obs[0].Name != "web1" {
		t.Fatalf("cached observations = %+v", obs)
	}
	if obs[0].SourceType != "fake" {
		t.Errorf("SourceType = %q, want Sync to stamp %q", obs[0].SourceType, "fake")
	}
}

func TestSyncUnknownSourceTypeIsAnError(t *testing.T) {
	cfg := &config.Config{Sources: []config.Source{{Name: "x", Type: "nosuch"}}}
	_, err := Sync(cfg, openCache(t), nil, time.Unix(1_700_000_000, 0))
	if err == nil || !strings.Contains(err.Error(), `"nosuch"`) {
		t.Fatalf("err = %v, want an error naming the unknown type", err)
	}
}
