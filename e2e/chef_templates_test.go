package e2e

import (
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/config"
)

// chefWith is the Source "chef" on the env's first fake, with its Templates
// being the Example's with the replacements applied (old, new pairs).
func (e *env) chefWith(replace ...string) string {
	e.t.Helper()
	tmpl := strings.NewReplacer(replace...).Replace(config.ExampleTemplates("chef"))
	return chefSourceHead("chef", e.chefFakes[0], "") + tmpl
}

// Editing the `fields` table makes the Scope Stale until the next Sync, as a
// Template edit does; the old Observations stay.
func TestEditingChefFieldsMakesTheScopeStaleUntilTheNextSync(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.fakeChef(chefFixture()...)
	e.writeConfig(e.chefWith())
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}
	if scopeStale(t, e) {
		t.Fatal("Stale right after Sync")
	}
	// The same path written as an array is the same request: not a change.
	e.writeConfig(e.chefWith(`tags = "tags"`, `tags = ["tags"]`))
	if scopeStale(t, e) {
		t.Error("a path written as an array is the same request, yet the Scope is Stale")
	}
	e.writeConfig(e.chefWith(`tags = "tags"`, `tags = "normal.tags"`))
	if !scopeStale(t, e) {
		t.Fatal("not Stale after the fields edit")
	}
	if r := e.runC("search", "web1"); !strings.Contains(r.stdout, "web1") {
		t.Errorf("old Observation gone: %+v", r)
	}
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}
	if scopeStale(t, e) {
		t.Error("still Stale after re-Sync")
	}
}

// A Template that is empty for every node warns once per Sync; an optional row
// does not. The Scope stays ok.
func TestChefTemplateEmptyForEveryNodeWarnsOnSync(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.fakeChef(chefFixture()...)
	e.writeConfig(e.chefWith("{{ .platform_version }}", "{{ .no_such_result }}"))
	r := e.runC("sync")
	if r.code != 0 {
		t.Fatalf("exit = %d: %+v", r.code, r)
	}
	contains(t, r.stdout, "chef: ok")
	if n := strings.Count(r.stdout, "platform_version"); n != 1 {
		t.Errorf("%d warnings for one Template, want 1:\n%s", n, r.stdout)
	}
	// role and tag rows are optional in the Example and empty for most nodes.
	notContains(t, r.stdout, "role")
}
