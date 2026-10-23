package cache

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"math/rand"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/tspotts/helium-hellbender/internal/merge"
	"github.com/tspotts/helium-hellbender/internal/model"
)

func open(t *testing.T) (*Cache, string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "cache.db")
	c, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c, p
}

func ob(src, typ, scope, name, env string, addrs ...model.Address) model.Observation {
	o := model.Observation{Source: src, SourceType: typ, Scope: scope, Name: name, Addresses: addrs}
	if env != "" {
		o.Attributes = map[string]model.Values{"environment": {env}}
	}
	return o
}

var now = time.Unix(1_700_000_000, 0)

func hostNames(t *testing.T, c *Cache) []string {
	t.Helper()
	hs, err := c.Hosts()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, h := range hs {
		out = append(out, h.Name)
	}
	return out
}

func eq(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func ip(v string) model.Address { return model.Address{Kind: model.KindInternal, Value: v} }

func TestHostsAreRebuiltAcrossScopesInEachApply(t *testing.T) {
	c, _ := open(t)
	if err := c.ApplyScope("inv", model.ScopeResult{Scope: "/a.ini", Status: model.StatusOK, Observations: []model.Observation{ob("inv", "inventory", "/a.ini", "web1.example.com", "", ip("10.0.0.1"))}}, now); err != nil {
		t.Fatal(err)
	}
	if got := hostNames(t, c); !eq(got, []string{"web1.example.com"}) {
		t.Fatalf("after first scope: %v", got)
	}

	// A second Scope observing the same machine merges into the existing Host.
	if err := c.ApplyScope("chef", model.ScopeResult{Scope: "srv", Status: model.StatusOK, Observations: []model.Observation{ob("chef", "chef", "srv", "web1", "prod", ip("10.0.0.1"))}}, now); err != nil {
		t.Fatal(err)
	}
	hs, _ := c.Hosts()
	if len(hs) != 1 || len(hs[0].Sources) != 2 || hs[0].Sources[1].Attributes["environment"].String() != "prod" {
		t.Fatalf("after second scope: %+v", hs)
	}

	// The machine vanishing from one Scope leaves the other's Host.
	if err := c.ApplyScope("inv", model.ScopeResult{Scope: "/a.ini", Status: model.StatusOK}, now); err != nil {
		t.Fatal(err)
	}
	hs, _ = c.Hosts()
	if len(hs) != 1 || hs[0].Name != "web1" || len(hs[0].Sources) != 1 {
		t.Fatalf("after vanish: %+v", hs)
	}
}

func TestFailedScopeKeepsItsHosts(t *testing.T) {
	c, _ := open(t)
	c.ApplyScope("inv", model.ScopeResult{Scope: "/a.ini", Status: model.StatusOK, Observations: []model.Observation{ob("inv", "inventory", "/a.ini", "a", "", ip("10.0.0.1"))}}, now)
	c.ApplyScope("inv", model.ScopeResult{Scope: "/a.ini", Status: model.StatusFailed, Err: "boom"}, now)
	if got := hostNames(t, c); !eq(got, []string{"a"}) {
		t.Fatalf("hosts = %v", got)
	}
}

func TestPruneScopesRebuildsHosts(t *testing.T) {
	c, _ := open(t)
	c.ApplyScope("inv", model.ScopeResult{Scope: "/a.ini", Status: model.StatusOK, Observations: []model.Observation{ob("inv", "inventory", "/a.ini", "a", "", ip("10.0.0.1"))}}, now)
	c.ApplyScope("inv", model.ScopeResult{Scope: "/b.ini", Status: model.StatusOK, Observations: []model.Observation{ob("inv", "inventory", "/b.ini", "b", "", ip("10.0.0.2"))}}, now)
	if err := c.PruneScopes("inv", []string{"/b.ini"}); err != nil {
		t.Fatal(err)
	}
	if got := hostNames(t, c); !eq(got, []string{"b"}) {
		t.Fatalf("hosts = %v", got)
	}
}

func TestCacheFromAnOlderLayoutOpensEmptyWithEveryScopeDue(t *testing.T) {
	c, p := open(t)
	c.ApplyScope("inv", model.ScopeResult{Scope: "/a.ini", Status: model.StatusOK, Observations: []model.Observation{ob("inv", "inventory", "/a.ini", "a", "live", ip("10.0.0.1"))}}, now)
	if hs, _ := c.Hosts(); len(hs) != 1 {
		t.Fatalf("hosts = %+v", hs)
	}
	// Recreate a Cache written before the layout key existed, under Source priority.
	for _, q := range []string{`DELETE FROM meta WHERE key IN ('layout', 'hosts_layout')`,
		`INSERT INTO meta (key, value) VALUES ('priority', 'v4|inventory,chef,gcp')`} {
		if _, err := c.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	c.Close()

	c2, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	if hs, err := c2.Hosts(); err != nil || len(hs) != 0 {
		t.Fatalf("hosts = %+v, %v", hs, err)
	}
	if obs, _ := c2.Observations(); len(obs) != 0 {
		t.Fatalf("observations = %+v", obs)
	}
	// No Scope is recorded, so every Scope is Due on the next Sync.
	if scopes, err := c2.Scopes(); err != nil || len(scopes) != 0 {
		t.Fatalf("scopes = %+v, %v", scopes, err)
	}
}

func TestCacheOfTheCurrentLayoutKeepsItsDataOnReopen(t *testing.T) {
	c, p := open(t)
	c.ApplyScope("inv", model.ScopeResult{Scope: "/a.ini", Status: model.StatusOK, Observations: []model.Observation{ob("inv", "inventory", "/a.ini", "a", "", ip("10.0.0.1"))}}, now)
	c.Close()

	c2, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	if got := hostNames(t, c2); !eq(got, []string{"a"}) {
		t.Fatalf("hosts = %v", got)
	}
	if scopes, _ := c2.Scopes(); len(scopes) != 1 {
		t.Fatalf("scopes = %+v", scopes)
	}
}

func sameAsFullMerge(t *testing.T, c *Cache, step string) {
	t.Helper()
	obs, err := c.Observations()
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.Hosts()
	if err != nil {
		t.Fatal(err)
	}
	want := merge.Hosts(obs)
	if len(got) == 0 && len(want) == 0 {
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s: incremental Hosts differ from a full merge\n got %+v\nwant %+v", step, got, want)
	}
}

type scopeRef struct{ source, typ, scope string }

var scopeRefs = []scopeRef{
	{"gcp", "gcp", "p0"}, {"gcp", "gcp", "p1"}, {"gcp", "gcp", "p2"},
	{"chef", "chef", "server"}, {"inv", "inventory", "/a.ini"}, {"inv", "inventory", "/b.ini"},
}

func randomScope(r *rand.Rand, ref scopeRef) []model.Observation {
	var out []model.Observation
	for i := r.Intn(5); i > 0; i-- {
		o := ob(ref.source, ref.typ, ref.scope, fmt.Sprintf("h%d", r.Intn(5)), fmt.Sprintf("env%d", r.Intn(2)))
		o.Attributes = map[string]model.Values{"zone": {fmt.Sprintf("z%d", r.Intn(3))}}
		if ref.typ == "gcp" {
			o.Project = ref.scope
		}
		for k := r.Intn(3); k > 0; k-- {
			kind := model.KindInternal
			if r.Intn(3) == 0 {
				kind = model.KindExternal
			}
			o.Addresses = append(o.Addresses, model.Address{Kind: kind, Value: fmt.Sprintf("10.0.0.%d", 1+r.Intn(6))})
		}
		out = append(out, o)
	}
	return out
}

func TestIncrementalHostsEqualFullMergeForRandomScopeUpdates(t *testing.T) {
	for seed := int64(0); seed < 40; seed++ {
		r := rand.New(rand.NewSource(seed))
		c, _ := open(t)
		for step := 0; step < 30; step++ {
			ref := scopeRefs[r.Intn(len(scopeRefs))]
			var err error
			switch r.Intn(8) {
			case 0:
				err = c.ApplyScope(ref.source, model.ScopeResult{Scope: ref.scope, Status: model.StatusFailed, Err: "boom"}, now)
			case 1:
				err = c.ApplyScope(ref.source, model.ScopeResult{Scope: ref.scope, Status: model.StatusPartial,
					Observations: randomScope(r, ref), UnreachableZones: []string{"z1"}}, now)
			case 2:
				err = c.PruneScopes("gcp", []string{"p0", "p1"})
			case 3:
				err = c.PruneSources([]string{"gcp", "inv"})
			default:
				err = c.ApplyScope(ref.source, model.ScopeResult{Scope: ref.scope, Status: model.StatusOK, Observations: randomScope(r, ref)}, now)
			}
			if err != nil {
				t.Fatal(err)
			}
			sameAsFullMerge(t, c, fmt.Sprintf("seed %d step %d", seed, step))
		}
	}
}

// rowsWritten runs f and returns how many rows it inserted, updated or
// deleted. The Cache holds one connection, so total_changes() sees only f.
func rowsWritten(t *testing.T, c *Cache, f func()) int {
	t.Helper()
	total := func() int {
		var n int
		if err := c.db.QueryRow(`SELECT total_changes()`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := total()
	f()
	return total() - before
}

func TestApplyScopeWritesOnlyRowsLinkedToTheChange(t *testing.T) {
	c, _ := open(t)
	const scopes, perScope = 50, 3
	for i := 0; i < scopes; i++ {
		s := fmt.Sprintf("p%d", i)
		var obs []model.Observation
		for h := 0; h < perScope; h++ {
			o := ob("gcp", "gcp", s, fmt.Sprintf("host%d-%d", i, h), "", ip(fmt.Sprintf("10.%d.0.%d", i, h)))
			o.Project = s
			obs = append(obs, o)
		}
		if err := c.ApplyScope("gcp", model.ScopeResult{Scope: s, Status: model.StatusOK, Observations: obs}, now); err != nil {
			t.Fatal(err)
		}
	}
	changed := ob("gcp", "gcp", "p7", "host7-0", "prod", ip("10.7.0.0"))
	changed.Project = "p7"
	written := rowsWritten(t, c, func() {
		if err := c.ApplyScope("gcp", model.ScopeResult{Scope: "p7", Status: model.StatusOK, Observations: []model.Observation{changed}}, now); err != nil {
			t.Fatal(err)
		}
	})
	// A full rebuild rewrites the observation links, Hosts and memberships of
	// every Scope: at least 3 rows for each of the scopes*perScope Observations.
	if limit := scopes * perScope; written >= limit {
		t.Fatalf("a one-Scope update among %d Scopes wrote %d rows; a full rebuild would write over %d", scopes, written, 3*limit)
	}
	sameAsFullMerge(t, c, "after scoped update")
}

func TestApplyScopeMergesTheHostsItsObservationsLinkTo(t *testing.T) {
	c, _ := open(t)
	other := ob("inv", "inventory", "/a.ini", "web1", "", ip("10.0.0.1"))
	unrelated := ob("inv", "inventory", "/a.ini", "db1", "", ip("10.0.0.9"))
	if err := c.ApplyScope("inv", model.ScopeResult{Scope: "/a.ini", Status: model.StatusOK, Observations: []model.Observation{other, unrelated}}, now); err != nil {
		t.Fatal(err)
	}
	mine := ob("chef", "chef", "server", "web1", "", ip("10.0.0.1"))
	if err := c.ApplyScope("chef", model.ScopeResult{Scope: "server", Status: model.StatusOK, Observations: []model.Observation{mine}}, now); err != nil {
		t.Fatal(err)
	}
	if got := hostNames(t, c); !eq(got, []string{"db1", "web1"}) {
		t.Fatalf("hosts = %v", got)
	}
	sameAsFullMerge(t, c, "after linked apply")
}

func TestHostsStoredUnderAnOlderLayoutAreRebuiltOnTheNextApply(t *testing.T) {
	c, _ := open(t)
	if err := c.ApplyScope("inv", model.ScopeResult{Scope: "/a.ini", Status: model.StatusOK, Observations: []model.Observation{ob("inv", "inventory", "/a.ini", "web1", "", ip("10.0.0.1"))}}, now); err != nil {
		t.Fatal(err)
	}
	// Recreate a cache written before links were stored.
	for _, q := range []string{`DELETE FROM obs_links`, `DELETE FROM host_members`, `UPDATE meta SET value='v2' WHERE key='hosts_layout'`} {
		if _, err := c.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.ApplyScope("chef", model.ScopeResult{Scope: "server", Status: model.StatusOK, Observations: []model.Observation{ob("chef", "chef", "server", "web1", "", ip("10.0.0.1"))}}, now); err != nil {
		t.Fatal(err)
	}
	sameAsFullMerge(t, c, "after layout upgrade")
	if got := hostNames(t, c); !eq(got, []string{"web1"}) {
		t.Fatalf("hosts = %v", got)
	}
}

func TestSourceStateIsPerSourceAndMissingMeansEmpty(t *testing.T) {
	c, _ := open(t)
	if got, err := c.SourceState("gcp"); err != nil || got != "" {
		t.Fatalf("missing = %q, %v", got, err)
	}
	if err := c.SetSourceState("gcp", "s1"); err != nil {
		t.Fatal(err)
	}
	if err := c.SetSourceState("gcp", "s2"); err != nil {
		t.Fatal(err)
	}
	if got, _ := c.SourceState("gcp"); got != "s2" {
		t.Errorf("gcp = %q, want the latest state", got)
	}
	if got, _ := c.SourceState("other"); got != "" {
		t.Errorf("other = %q", got)
	}
}

func TestPruneSourcesDropsSourceState(t *testing.T) {
	c, _ := open(t)
	if err := c.ApplyScope("gone", model.ScopeResult{Scope: "p0", Status: model.StatusOK}, now); err != nil {
		t.Fatal(err)
	}
	if err := c.SetSourceState("gone", "s1"); err != nil {
		t.Fatal(err)
	}
	if err := c.PruneSources([]string{"gcp"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := c.SourceState("gone"); got != "" {
		t.Errorf("state survived: %q", got)
	}
}

func TestPartialScopeKeepsObservationsOfUnreachableZones(t *testing.T) {
	c, _ := open(t)
	inZone := func(name, zone string) model.Observation {
		o := ob("gcp", "gcp", "p1", name, "", ip("10.0.0.1"))
		o.Attributes = map[string]model.Values{"zone": {zone}}
		return o
	}
	first := model.ScopeResult{Scope: "p1", Status: model.StatusOK,
		Observations: []model.Observation{inZone("up", "z-up"), inZone("down", "z-down")}}
	if err := c.ApplyScope("gcp", first, now); err != nil {
		t.Fatal(err)
	}
	partial := model.ScopeResult{Scope: "p1", Status: model.StatusPartial, Err: "zones unreachable: z-down",
		Observations: []model.Observation{inZone("up2", "z-up")}, UnreachableZones: []string{"z-down"}}
	if err := c.ApplyScope("gcp", partial, now); err != nil {
		t.Fatal(err)
	}
	if got := hostNames(t, c); !eq(got, []string{"down", "up2"}) {
		t.Errorf("hosts = %v, want the unreachable zone's host kept and the reachable zone replaced", got)
	}
}

// A failed Host rebuild must roll back the Observation write with it, so the
// Observations and the Hosts built from them never disagree.
func TestFailedHostRebuildLeavesObservationsAndScopesUnchanged(t *testing.T) {
	c, _ := open(t)
	first := model.ScopeResult{Scope: "/a.ini", Status: model.StatusOK,
		Observations: []model.Observation{ob("inv", "inventory", "/a.ini", "web1", "", ip("10.0.0.1"))}}
	if err := c.ApplyScope("inv", first, now); err != nil {
		t.Fatal(err)
	}
	before, err := c.Observations()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.db.Exec(`CREATE TRIGGER fail_host BEFORE INSERT ON hosts
		BEGIN SELECT RAISE(ABORT, 'injected rebuild failure'); END`); err != nil {
		t.Fatal(err)
	}
	second := model.ScopeResult{Scope: "/a.ini", Status: model.StatusOK,
		Observations: []model.Observation{ob("inv", "inventory", "/a.ini", "web2", "", ip("10.0.0.2"))}}
	if err := c.ApplyScope("inv", second, now.Add(time.Hour)); err == nil {
		t.Fatal("ApplyScope succeeded despite the failed rebuild")
	}
	after, err := c.Observations()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) {
		t.Errorf("Observations changed by a failed apply:\n before %+v\n after  %+v", before, after)
	}
	scopes, _ := c.Scopes()
	if len(scopes) != 1 || !scopes[0].LastSuccess.Equal(now) {
		t.Errorf("Scope status changed by a failed apply: %+v", scopes)
	}
}

func scopeDuration(t *testing.T, c *Cache, scope string) *time.Duration {
	t.Helper()
	ss, err := c.Scopes()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range ss {
		if s.Scope == scope {
			return s.SyncDuration
		}
	}
	t.Fatalf("no Scope %q", scope)
	return nil
}

func TestSyncDurationIsRecordedForEveryOutcome(t *testing.T) {
	c, _ := open(t)
	for _, st := range []string{model.StatusOK, model.StatusPartial} {
		if err := c.ApplyScope("inv", model.ScopeResult{Scope: "/a.ini", Status: st, Duration: 1500 * time.Millisecond}, now); err != nil {
			t.Fatal(err)
		}
		if d := scopeDuration(t, c, "/a.ini"); d == nil || *d != 1500*time.Millisecond {
			t.Errorf("%s: duration = %v, want 1.5s", st, d)
		}
	}
	// A failed attempt replaces the duration of the last success.
	if err := c.ApplyScope("inv", model.ScopeResult{Scope: "/a.ini", Status: model.StatusFailed, Err: "boom", Duration: 30 * time.Second}, now); err != nil {
		t.Fatal(err)
	}
	if d := scopeDuration(t, c, "/a.ini"); d == nil || *d != 30*time.Second {
		t.Errorf("failed: duration = %v, want 30s", d)
	}
	// A Scope whose first attempt failed has one too.
	if err := c.ApplyScope("inv", model.ScopeResult{Scope: "/b.ini", Status: model.StatusFailed, Err: "boom", Duration: 2 * time.Second}, now); err != nil {
		t.Fatal(err)
	}
	if d := scopeDuration(t, c, "/b.ini"); d == nil || *d != 2*time.Second {
		t.Errorf("first failure: duration = %v, want 2s", d)
	}
}

func TestSyncDurationOfCacheFromBeforeTheColumnIsUnknown(t *testing.T) {
	p := filepath.Join(t.TempDir(), "cache.db")
	old, err := sql.Open("sqlite", "file:"+p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec(`CREATE TABLE scopes (
  source TEXT NOT NULL, scope TEXT NOT NULL,
  status TEXT NOT NULL, last_attempt INTEGER NOT NULL, last_success INTEGER NOT NULL DEFAULT 0,
  error TEXT NOT NULL DEFAULT '', host_count INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (source, scope));
CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT NOT NULL);
INSERT INTO meta (key, value) VALUES ('layout', '` + layout + `');
INSERT INTO scopes (source, scope, status, last_attempt, last_success) VALUES ('inv', '/a.ini', 'ok', 1, 1);`); err != nil {
		t.Fatal(err)
	}
	old.Close()

	c, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if d := scopeDuration(t, c, "/a.ini"); d != nil {
		t.Errorf("duration = %v, want unknown", *d)
	}
	// Reopening an already migrated cache must not fail.
	c.Close()
	c2, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	c2.Close()
}

// certsB is a database Host as GCP's internal DNS and Relbase's host column
// both name it.
const certsB = "devdbcerts001b.us-central1-c.c.etsy-mysql-dev.internal"

// fillGCPScopes applies n GCP Scopes of three unrelated hosts each and returns
// the row count a later apply must stay under: a full rebuild rewrites the
// links, Host and membership of every stored Observation, at least 3 rows
// each, so writing n*3 rows or more means the Hosts were rebuilt.
func fillGCPScopes(t *testing.T, c *Cache, n int) (limit int) {
	t.Helper()
	const perScope = 3
	for i := 0; i < n; i++ {
		s := fmt.Sprintf("p%d", i)
		var obs []model.Observation
		for h := 0; h < perScope; h++ {
			o := ob("gcp", "gcp", s, fmt.Sprintf("host%d-%d", i, h), "", ip(fmt.Sprintf("10.%d.0.%d", i, h)))
			o.Project = s
			obs = append(obs, o)
		}
		if err := c.ApplyScope("gcp", model.ScopeResult{Scope: s, Status: model.StatusOK, Observations: obs}, now); err != nil {
			t.Fatal(err)
		}
	}
	return n * perScope
}

// applyCertsB stores src's Observation of certsB: GCP's with an internal IP,
// Relbase's with the FQDN as its only Address.
func applyCertsB(t *testing.T, c *Cache, src string) {
	t.Helper()
	var o model.Observation
	switch src {
	case "gcp":
		o = ob("gcp", "gcp", "etsy-mysql-dev", certsB, "", ip("10.248.0.5"))
		o.Project = "etsy-mysql-dev"
	case "relbase":
		o = ob("relbase", "relbase", "relbase", certsB, "", model.Address{Kind: model.KindName, Value: certsB})
	}
	if err := c.ApplyScope(src, model.ScopeResult{Scope: o.Scope, Status: model.StatusOK, Observations: []model.Observation{o}}, now); err != nil {
		t.Fatal(err)
	}
}

// hostNamed returns the one Host named name.
func hostNamed(t *testing.T, c *Cache, name string) model.Host {
	t.Helper()
	hs, err := c.Hosts()
	if err != nil {
		t.Fatal(err)
	}
	var found []model.Host
	for _, h := range hs {
		if h.Name == name {
			found = append(found, h)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%d Hosts named %s in %v", len(found), name, hostNames(t, c))
	}
	return found[0]
}

// A Relbase Observation carries no IP: it links to the GCP Observation of the
// same Host through their shared FQDN, and applying its Scope merges the two
// without rebuilding every Host.
func TestApplyingARelbaseScopeMergesWithTheCachedGCPObservationByFQDN(t *testing.T) {
	c, _ := open(t)
	limit := fillGCPScopes(t, c, 50)
	applyCertsB(t, c, "gcp")

	written := rowsWritten(t, c, func() { applyCertsB(t, c, "relbase") })
	if written >= limit {
		t.Errorf("applying one Relbase Scope wrote %d rows; a full rebuild would write over %d", written, 3*limit)
	}
	if h := hostNamed(t, c, certsB); len(h.Sources) != 2 || h.Sources[0].SourceType != "gcp" || h.Sources[1].SourceType != "relbase" {
		t.Errorf("sources = %+v, want gcp then relbase", h.Sources)
	}
	sameAsFullMerge(t, c, "after the relbase apply")
}

// A Cache materialized before names were link keys holds IP links only, so
// its GCP Observation of certsB cannot be reached through the name. The next
// apply notices the older layout and rebuilds every Host once; after that,
// applies are incremental again.
func TestCacheMaterializedBeforeNameLinksIsRebuiltOnce(t *testing.T) {
	c, _ := open(t)
	limit := fillGCPScopes(t, c, 50)
	applyCertsB(t, c, "gcp")
	// Recreate the previous layout, v5: IP links only, under its stamp. (Its
	// table was obs_ips; the current one stands in, since only its rows
	// matter here.)
	if _, err := c.db.Exec(`DELETE FROM obs_links WHERE link=?`, certsB); err != nil {
		t.Fatal(err)
	}
	if _, err := c.db.Exec(`UPDATE meta SET value='v5' WHERE key='hosts_layout'`); err != nil {
		t.Fatal(err)
	}

	applyCertsB(t, c, "relbase")
	if h := hostNamed(t, c, certsB); len(h.Sources) != 2 {
		t.Errorf("sources = %+v, want gcp and relbase", h.Sources)
	}
	sameAsFullMerge(t, c, "after the layout upgrade")

	// Rebuilt once: the next apply writes only the rows it is linked to.
	written := rowsWritten(t, c, func() { applyCertsB(t, c, "relbase") })
	if written >= limit {
		t.Errorf("the apply after the upgrade wrote %d rows; a full rebuild would write over %d", written, 3*limit)
	}
}

func TestHostsStoredBeforeSourcesKeptAddressesAndLabelsAreRebuiltOnRead(t *testing.T) {
	c, _ := open(t)
	o := ob("gcp", "gcp", "proj", "web1", "", ip("10.0.0.1"))
	o.Labels = []string{"team=web"}
	if err := c.ApplyScope("gcp", model.ScopeResult{Scope: "proj", Status: model.StatusOK, Observations: []model.Observation{o}}, now); err != nil {
		t.Fatal(err)
	}
	// Recreate a cache written when Provenance carried no addresses or labels.
	var d string
	if err := c.db.QueryRow(`SELECT data FROM hosts`).Scan(&d); err != nil {
		t.Fatal(err)
	}
	var h model.Host
	if err := json.Unmarshal([]byte(d), &h); err != nil {
		t.Fatal(err)
	}
	h.Sources[0].Addresses, h.Sources[0].Labels = nil, nil
	old, _ := json.Marshal(h)
	for _, q := range []struct{ sql, arg string }{
		{`UPDATE hosts SET data=?`, string(old)},
		{`UPDATE meta SET value=? WHERE key='hosts_layout'`, "v3"},
	} {
		if _, err := c.db.Exec(q.sql, q.arg); err != nil {
			t.Fatal(err)
		}
	}
	hs, err := c.Hosts()
	if err != nil || len(hs) != 1 {
		t.Fatalf("hosts %v, %v", hs, err)
	}
	if got := hs[0].Sources[0].Labels; !eq(got, []string{"team=web"}) {
		t.Errorf("per-Source labels = %v", got)
	}
}

func TestMultiValuedAttributesSurviveTheCache(t *testing.T) {
	c, _ := open(t)
	o := ob("relbase", "relbase", "relbase", "db1", "", ip("10.0.0.1"))
	o.Attributes = map[string]model.Values{"db": {"orders", "users"}, "side": {"A"}}
	if err := c.ApplyScope("relbase", model.ScopeResult{Scope: "relbase", Status: model.StatusOK, Observations: []model.Observation{o}}, now); err != nil {
		t.Fatal(err)
	}
	hs, err := c.Hosts()
	if err != nil || len(hs) != 1 {
		t.Fatalf("hosts %v, %v", hs, err)
	}
	if got := hs[0].Sources[0].Attributes; !reflect.DeepEqual(got, o.Attributes) {
		t.Errorf("Host attributes = %v, want %v", got, o.Attributes)
	}
	obs, err := c.Observations()
	if err != nil || len(obs) != 1 || !reflect.DeepEqual(obs[0].Attributes, o.Attributes) {
		t.Errorf("observations = %+v, %v", obs, err)
	}
}

// A Cache from before only GCP had Labels holds Relbase, inventory and Chef
// Observations with Labels; it is emptied so the next Sync refetches them.
func TestCacheThatKeptLabelsForEverySourceOpensEmpty(t *testing.T) {
	c, p := open(t)
	o := ob("inv", "inventory", "/a.ini", "a", "", ip("10.0.0.1"))
	o.Labels = []string{"group=web"}
	c.ApplyScope("inv", model.ScopeResult{Scope: "/a.ini", Status: model.StatusOK, Observations: []model.Observation{o}}, now)
	if _, err := c.db.Exec(`UPDATE meta SET value='v2' WHERE key='layout'`); err != nil {
		t.Fatal(err)
	}
	c.Close()

	c2, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	if obs, _ := c2.Observations(); len(obs) != 0 {
		t.Fatalf("observations = %+v", obs)
	}
	if scopes, err := c2.Scopes(); err != nil || len(scopes) != 0 {
		t.Fatalf("scopes = %+v, %v", scopes, err)
	}
}
