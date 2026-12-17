package syncer

import (
	"database/sql"
	"errors"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/tspotts/helium-hellbender/internal/cache"
	"github.com/tspotts/helium-hellbender/internal/chef"
	"github.com/tspotts/helium-hellbender/internal/config"
	"github.com/tspotts/helium-hellbender/internal/engine"
	"github.com/tspotts/helium-hellbender/internal/model"
	_ "modernc.org/sqlite"
)

// fakeAdapter returns canned Scope results and records the request it got.
type fakeAdapter struct {
	plainView
	results       []model.ScopeResult
	exists        []string
	authoritative bool
	state         string
	got           request
}

// sample is never used by these tests: Sync does not sample.
func (f *fakeAdapter) sample(config.Source, SampleRequest, *engine.Engine) (SampleResult, error) {
	return SampleResult{}, nil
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

func obsNamed(names ...string) []model.Observation {
	var out []model.Observation
	for _, n := range names {
		out = append(out, model.Observation{Source: "fk", Scope: "s1", Name: n})
	}
	return out
}

func TestSyncDropsObservationsMatchingExcludeHosts(t *testing.T) {
	withAdapter(t, &fakeAdapter{results: []model.ScopeResult{{
		Scope: "s1", Status: model.StatusOK,
		Observations: obsNamed("web1.corp.example", "TEST-db.corp.example", "api.Sandbox.example", "keep.corp.example"),
	}}})
	cfg := &config.Config{Sources: []config.Source{{
		Name: "fk", Type: "fake", ExcludeHosts: []string{"^test-", `\.sandbox\.`},
	}}}
	c := openCache(t)

	reps, err := Sync(cfg, c, nil, time.Unix(1_700_000_000, 0))
	if err != nil {
		t.Fatal(err)
	}
	if reps[0].Hosts != 2 || reps[0].Excluded != 2 {
		t.Errorf("Hosts, Excluded = %d, %d; want 2, 2", reps[0].Hosts, reps[0].Excluded)
	}
	obs, err := c.Observations()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, o := range obs {
		got = append(got, o.Name)
	}
	sort.Strings(got)
	if strings.Join(got, ",") != "keep.corp.example,web1.corp.example" {
		t.Errorf("cached names = %v", got)
	}
}

func TestSyncWithoutExcludeHostsKeepsEveryObservation(t *testing.T) {
	withAdapter(t, &fakeAdapter{results: []model.ScopeResult{{
		Scope: "s1", Status: model.StatusOK, Observations: obsNamed("a", "b"),
	}}})
	cfg := &config.Config{Sources: []config.Source{{Name: "fk", Type: "fake"}}}
	reps, err := Sync(cfg, openCache(t), nil, time.Unix(1_700_000_000, 0))
	if err != nil {
		t.Fatal(err)
	}
	if reps[0].Hosts != 2 || reps[0].Excluded != 0 {
		t.Errorf("Hosts, Excluded = %d, %d; want 2, 0", reps[0].Hosts, reps[0].Excluded)
	}
}

func TestReportLineShowsExcludedCountOnlyWhenNonZero(t *testing.T) {
	r := Report{Source: "fk", Scopes: 1, Hosts: 2}
	if got, want := r.Line(), "fk: ok (1 scopes, 2 hosts)"; got != want {
		t.Errorf("Line = %q, want %q", got, want)
	}
	r.Excluded = 3
	if got, want := r.Line(), "fk: ok (1 scopes, 2 hosts, 3 excluded)"; got != want {
		t.Errorf("Line = %q, want %q", got, want)
	}
}

func TestChangingExcludeHostsMakesTheSourcesScopesDue(t *testing.T) {
	fa := &fakeAdapter{results: []model.ScopeResult{{
		Scope: "s1", Status: model.StatusOK, Observations: obsNamed("a", "b"),
	}}}
	withAdapter(t, fa)
	cfg := &config.Config{
		Settings: config.Settings{StaleAfter: config.Duration{Duration: 12 * time.Hour, Set: true}},
		Sources:  []config.Source{{Name: "fk", Type: "fake", ExcludeHosts: []string{"^a$"}}},
	}
	c := openCache(t)
	t0 := time.Unix(1_700_000_000, 0)
	if _, err := Sync(cfg, c, nil, t0); err != nil {
		t.Fatal(err)
	}
	key := model.ScopeKey{Source: "fk", Scope: "s1"}

	if _, err := SyncDue(cfg, c, t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if fa.got.due(key.Scope) {
		t.Fatal("Scope is Due although neither time nor config changed")
	}

	cfg.Sources[0].ExcludeHosts = []string{"^b$"}
	if _, err := SyncDue(cfg, c, t0.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if !fa.got.due(key.Scope) {
		t.Fatal("Scope is not Due after exclude_hosts changed")
	}
	// The Sync that applied the new list records it: nothing is Due again.
	if _, err := SyncDue(cfg, c, t0.Add(3*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if fa.got.due(key.Scope) {
		t.Fatal("Scope is still Due after the new exclude_hosts was applied")
	}
}

func TestChangingChefQueryMakesTheSourcesScopesDue(t *testing.T) {
	fa := &fakeAdapter{results: []model.ScopeResult{{Scope: "s1", Status: model.StatusOK, Observations: obsNamed("a")}}}
	withAdapter(t, fa)
	cfg := &config.Config{
		Settings: config.Settings{StaleAfter: config.Duration{Duration: 12 * time.Hour, Set: true}},
		Sources:  []config.Source{{Name: "fk", Type: "fake", Query: "name:*.acme-mysql-*"}},
	}
	c := openCache(t)
	t0 := time.Unix(1_700_000_000, 0)
	if _, err := Sync(cfg, c, nil, t0); err != nil {
		t.Fatal(err)
	}
	if _, err := SyncDue(cfg, c, t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if fa.got.due("s1") {
		t.Fatal("Scope is Due although neither time nor config changed")
	}

	cfg.Sources[0].Query = "name:*.acme-redis-*"
	if _, err := SyncDue(cfg, c, t0.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if !fa.got.due("s1") {
		t.Fatal("Scope is not Due after query changed")
	}
	if _, err := SyncDue(cfg, c, t0.Add(3*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if fa.got.due("s1") {
		t.Fatal("Scope is still Due after the new query was applied")
	}
}

func TestReorderingExcludeHostsDoesNotMakeScopesDue(t *testing.T) {
	fa := &fakeAdapter{results: []model.ScopeResult{{Scope: "s1", Status: model.StatusOK, Observations: obsNamed("a")}}}
	withAdapter(t, fa)
	cfg := &config.Config{
		Settings: config.Settings{StaleAfter: config.Duration{Duration: 12 * time.Hour, Set: true}},
		Sources:  []config.Source{{Name: "fk", Type: "fake", ExcludeHosts: []string{"x", "y"}}},
	}
	c := openCache(t)
	t0 := time.Unix(1_700_000_000, 0)
	if _, err := Sync(cfg, c, nil, t0); err != nil {
		t.Fatal(err)
	}
	cfg.Sources[0].ExcludeHosts = []string{"y", "x"}
	if _, err := SyncDue(cfg, c, t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if fa.got.due("s1") {
		t.Fatal("reordering exclude_hosts made the Scope Due")
	}
}

func TestChangedExcludeHostsMakesCachedScopesStale(t *testing.T) {
	withAdapter(t, &fakeAdapter{results: []model.ScopeResult{{Scope: "s1", Status: model.StatusOK, Observations: obsNamed("a")}}})
	cfg := &config.Config{
		Settings: config.Settings{StaleAfter: config.Duration{Duration: 12 * time.Hour, Set: true}},
		Sources:  []config.Source{{Name: "fk", Type: "fake"}},
	}
	c := openCache(t)
	t0 := time.Unix(1_700_000_000, 0)
	if _, err := Sync(cfg, c, nil, t0); err != nil {
		t.Fatal(err)
	}
	fresh := func() *Freshness {
		f, err := LoadFreshness(cfg, c, t0.Add(time.Minute))
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	key := model.ScopeKey{Source: "fk", Scope: "s1"}
	if fresh().ScopeStale(key) {
		t.Fatal("Scope is Stale before the config changed")
	}
	cfg.Sources[0].ExcludeHosts = []string{"a"}
	f := fresh()
	if !f.ScopeStale(key) || !f.BackgroundWork() {
		t.Fatal("changed exclude_hosts should make the Scope Stale and give a background Sync work")
	}
}

// Only chef_server_url, of the chef credential keys, changes what a Sync
// fetches: the other keys decide who asks and how, not what comes back.
func TestFetchFingerprintChangesWithChefServerURLOnly(t *testing.T) {
	base := config.Source{Name: "c", Type: "chef", Query: "role:web"}
	moved := base
	moved.ChefServerURL = "https://other.example/organizations/o"
	if fetchFingerprint(moved) == fetchFingerprint(base) {
		t.Error("changing chef_server_url left the fingerprint alone")
	}
	same := base
	same.ClientName, same.ClientKey, same.Profile, same.SSLCAFile = "n", "k.pem", "prod", "ca.pem"
	if fetchFingerprint(same) != fetchFingerprint(base) {
		t.Error("client_name, client_key, profile or ssl_ca_file changed the fingerprint")
	}
	onlyURL := config.Source{Name: "c", Type: "chef", ChefServerURL: "https://x/organizations/o"}
	if fetchFingerprint(onlyURL) == "" {
		t.Error("a chef_server_url alone must be fingerprinted")
	}
}

// Request fields change what a gcp Sync asks for, so editing them makes the
// Scope Stale; so does adding them.
func TestFetchFingerprintChangesWithGCPFields(t *testing.T) {
	base := config.Source{Name: "g", Type: "gcp", Fields: []any{"name", "zone"}}
	more := base
	more.Fields = []any{"name", "zone", "labels"}
	none := base
	none.Fields = nil
	if fetchFingerprint(more) == fetchFingerprint(base) {
		t.Error("adding a field left the fingerprint alone")
	}
	if fetchFingerprint(none) == fetchFingerprint(base) {
		t.Error("removing fields left the fingerprint alone")
	}
	if fetchFingerprint(config.Source{Name: "g", Type: "gcp", Fields: []any{"name", "zone"}}) != fetchFingerprint(base) {
		t.Error("the same fields gave a different fingerprint")
	}
	if fetchFingerprint(config.Source{Name: "g", Type: "gcp", Fields: []any{"name"}}) == "" {
		t.Error("fields alone must be fingerprinted")
	}
}

// inventory_packages changes what a gcp Sync keeps, so editing it makes the
// Scope Stale (ADR 0016). The list is a set: reordering it does not.
func TestFetchFingerprintChangesWithInventoryPackages(t *testing.T) {
	base := config.Source{Name: "g", Type: "gcp", InventoryPackages: []string{"mysql*", "openssl"}}
	reordered := base
	reordered.InventoryPackages = []string{"openssl", "mysql*"}
	more := base
	more.InventoryPackages = []string{"mysql*", "openssl", "curl"}
	none := base
	none.InventoryPackages = nil
	if fetchFingerprint(base) == "" {
		t.Error("inventory_packages alone must be fingerprinted")
	}
	if fetchFingerprint(reordered) != fetchFingerprint(base) {
		t.Error("reordering the globs changed the fingerprint")
	}
	if fetchFingerprint(more) == fetchFingerprint(base) {
		t.Error("adding a glob left the fingerprint alone")
	}
	if fetchFingerprint(none) == fetchFingerprint(base) {
		t.Error("turning the Software inventory off left the fingerprint alone")
	}
}

// A Chef Scope that is not Due must not touch the key or CA files at all: it
// is left alone, with no error and no Result.
func TestChefScopeNotDueDoesNotResolveCredentials(t *testing.T) {
	called := false
	orig := resolveChefCredentials
	resolveChefCredentials = func(chef.CredentialsInput, chef.Env) (chef.Credentials, error) {
		called = true
		return chef.Credentials{}, errors.New("unreadable key")
	}
	t.Cleanup(func() { resolveChefCredentials = orig })

	src := config.Source{Name: "c", Type: "chef", ClientName: "me", ClientKey: "/nonexistent/key.pem", ChefServerURL: "https://chef.example.test/organizations/o"}
	req := request{due: func(string) bool { return false }}
	f := chefAdapter{}.fetch(src, req)

	if called {
		t.Error("a not-Due Chef Scope resolved credentials")
	}
	if len(f.Results) != 0 {
		t.Errorf("a not-Due Chef Scope produced Results: %+v", f.Results)
	}
	if len(f.Exists) != 1 || f.Exists[0] != "c" {
		t.Errorf("Exists = %v, want [c]", f.Exists)
	}
}
