package e2e

import (
	"encoding/json/v2"
	"fmt"
	"testing"
)

func (e *env) excludeConfig(path, patterns string) {
	e.t.Helper()
	e.writeConfig(fmt.Sprintf("[[source]]\nname = \"inv\"\ntype = \"inventory\"\npaths = [%q]\nexclude_hosts = [%s]\n%s", path, patterns, invT()))
}

func TestExcludeHostsKeepsMatchingHostsOutOfTheCache(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.writeFile("inv/hosts.ini", "[all]\nweb1.corp.example\nTEST-db.corp.example\napi.sandbox.example\nkeep.corp.example\n")
	e.excludeConfig(p, `"^test-", '\.sandbox\.'`)

	r := e.runC("sync")
	if r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}
	contains(t, r.stdout, "inv: ok (1 scopes, 2 hosts, 2 excluded)")

	r = e.runC("search", "example")
	contains(t, r.stdout, "web1.corp.example")
	contains(t, r.stdout, "keep.corp.example")
	notContains(t, r.stdout, "TEST-db")
	notContains(t, r.stdout, "sandbox")
}

func TestSyncOutputOmitsExcludedCountWithoutExclusion(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.inventoryConfig(e.writeFile("inv/hosts.ini", "a.example\n"))
	r := e.runC("sync")
	contains(t, r.stdout, "inv: ok (1 scopes, 1 hosts)")
	notContains(t, r.stdout, "excluded")
}

func TestEditingExcludeHostsMakesSourcesStaleUntilNextSync(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.writeFile("inv/hosts.ini", "a.example\nb.example\n")
	e.excludeConfig(p, `"^a"`)
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}
	stale := func() bool {
		r := e.runC("sources", "--json")
		if r.code != 0 {
			t.Fatalf("sources: %+v", r)
		}
		var srcs []struct {
			Scopes []struct {
				Stale bool `json:"stale"`
			} `json:"scopes"`
		}
		if err := json.Unmarshal([]byte(r.stdout), &srcs); err != nil {
			t.Fatalf("json: %v\n%s", err, r.stdout)
		}
		return srcs[0].Scopes[0].Stale
	}
	if stale() {
		t.Fatal("Scope is Stale right after Sync")
	}

	e.excludeConfig(p, `"^b"`)
	if !stale() {
		t.Fatal("Scope is not Stale after exclude_hosts changed")
	}
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}
	if stale() {
		t.Fatal("Scope is still Stale after re-Sync")
	}
	r := e.runC("search", "example")
	contains(t, r.stdout, "a.example")
	notContains(t, r.stdout, "b.example")
}

func TestInvalidExcludeHostsRegexIsAConfigError(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.excludeConfig(e.writeFile("inv/hosts.ini", "a.example\n"), `"(unclosed"`)
	r := e.runC("sync")
	if r.code == 0 {
		t.Fatalf("sync succeeded: %+v", r)
	}
	contains(t, r.stderr, "exclude_hosts")
}
