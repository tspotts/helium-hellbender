package syncer

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tspotts/helium-hellbender/internal/cache"
	"github.com/tspotts/helium-hellbender/internal/config"
	"github.com/tspotts/helium-hellbender/internal/model"
	_ "modernc.org/sqlite"
)

// fakeAdapter returns canned Scope results and records the request it got.
type fakeAdapter struct {
	results       []model.ScopeResult
	exists        []string
	authoritative bool
	state         string
	got           request
}

func (f *fakeAdapter) fetch(src config.Source, req request) fetched {
	f.got = req
	return fetched{Fetched: model.Fetched{Results: f.results, Exists: f.exists, Authoritative: f.authoritative}, state: f.state}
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

func seedScope(t *testing.T, c *cache.Cache, source, scope, host string, now time.Time) {
	t.Helper()
	obs := []model.Observation{{Source: source, SourceType: "fake", Scope: scope, Name: host}}
	if err := c.ApplyScope(source, model.ScopeResult{Scope: scope, Status: model.StatusOK, Observations: obs}, now); err != nil {
		t.Fatal(err)
	}
}

func cachedScopes(t *testing.T, c *cache.Cache) []string {
	t.Helper()
	ss, err := c.Scopes()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, s := range ss {
		out = append(out, s.Scope)
	}
	return out
}

func TestSyncKeepsScopesThatExistButWereNotFetched(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	c := openCache(t)
	seedScope(t, c, "fk", "s2", "kept", now)
	withAdapter(t, &fakeAdapter{
		results: []model.ScopeResult{{Scope: "s1", Status: model.StatusOK}},
		exists:  []string{"s1", "s2"}, authoritative: true,
	})
	cfg := &config.Config{Sources: []config.Source{{Name: "fk", Type: "fake"}}}
	reps, err := Sync(cfg, c, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	if reps[0].Scopes != 1 {
		t.Errorf("report counts %d Scopes, want only the 1 fetched", reps[0].Scopes)
	}
	if got := cachedScopes(t, c); len(got) != 2 {
		t.Errorf("cached Scopes = %v, want s1 and s2", got)
	}
}

func TestSyncPrunesScopesThatNoLongerExistWhenAuthoritative(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	c := openCache(t)
	seedScope(t, c, "fk", "gone", "old", now)
	withAdapter(t, &fakeAdapter{
		results: []model.ScopeResult{{Scope: "s1", Status: model.StatusOK}},
		exists:  []string{"s1"}, authoritative: true,
	})
	cfg := &config.Config{Sources: []config.Source{{Name: "fk", Type: "fake"}}}
	if _, err := Sync(cfg, c, nil, now); err != nil {
		t.Fatal(err)
	}
	if got := cachedScopes(t, c); len(got) != 1 || got[0] != "s1" {
		t.Errorf("cached Scopes = %v, want only s1", got)
	}
}

func TestSyncPrunesNothingWhenScopeSetIsNotAuthoritative(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	c := openCache(t)
	seedScope(t, c, "fk", "other", "kept", now)
	withAdapter(t, &fakeAdapter{
		results: []model.ScopeResult{{Scope: "s1", Status: model.StatusOK}},
		exists:  []string{"s1"},
	})
	cfg := &config.Config{Sources: []config.Source{{Name: "fk", Type: "fake"}}}
	if _, err := Sync(cfg, c, nil, now); err != nil {
		t.Fatal(err)
	}
	if got := cachedScopes(t, c); len(got) != 2 {
		t.Errorf("cached Scopes = %v, want other and s1", got)
	}
}

func TestSyncDueOmitsSourceThatFetchedNothing(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	c := openCache(t)
	seedScope(t, c, "fk", "s1", "web1", now)
	withAdapter(t, &fakeAdapter{exists: []string{"s1"}, authoritative: true})
	cfg := &config.Config{Sources: []config.Source{{Name: "fk", Type: "fake"}}}
	reps, err := SyncDue(cfg, c, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(reps) != 0 {
		t.Errorf("reports = %+v, want none for a Source that fetched nothing", reps)
	}
	if reps, err = Sync(cfg, c, nil, now); err != nil || len(reps) != 1 {
		t.Errorf("foreground Sync reports = %+v, %v; want the Source's Report", reps, err)
	}
}

func TestSyncRecordsAdapterStateAfterApplyAndHandsItBack(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	c := openCache(t)
	fake := &fakeAdapter{
		results: []model.ScopeResult{{Scope: "s1", Status: model.StatusOK}},
		exists:  []string{"s1"}, state: "v1",
	}
	withAdapter(t, fake)
	cfg := &config.Config{Sources: []config.Source{{Name: "fk", Type: "fake"}}}

	if _, err := Sync(cfg, c, nil, now); err != nil {
		t.Fatal(err)
	}
	if got, _ := c.SourceState("fk"); got != "v1" {
		t.Fatalf("recorded state = %q, want v1", got)
	}
	if _, err := Sync(cfg, c, nil, now); err != nil {
		t.Fatal(err)
	}
	if fake.got.state != "v1" {
		t.Errorf("adapter was handed state %q, want the recorded v1", fake.got.state)
	}
}

func TestSyncDoesNotRecordStateWhenApplyFails(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	path := filepath.Join(t.TempDir(), "cache.db")
	c, err := cache.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	if err := c.SetSourceState("fk", "old"); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	// Make the write of the Scope fail for real.
	if _, err := db.Exec(`CREATE TRIGGER fail_scope BEFORE INSERT ON scopes
		BEGIN SELECT RAISE(ABORT, 'injected apply failure'); END`); err != nil {
		t.Fatal(err)
	}
	withAdapter(t, &fakeAdapter{
		results: []model.ScopeResult{{Scope: "s1", Status: model.StatusOK}},
		exists:  []string{"s1"}, state: "new",
	})
	cfg := &config.Config{Sources: []config.Source{{Name: "fk", Type: "fake"}}}

	if _, err := Sync(cfg, c, nil, now); err == nil {
		t.Fatal("Sync succeeded despite the failed apply")
	}
	if got, _ := c.SourceState("fk"); got != "old" {
		t.Errorf("state = %q after a failed apply, want it unchanged (old)", got)
	}
}
