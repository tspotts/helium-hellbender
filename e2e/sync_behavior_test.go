package e2e

import (
	"encoding/json/v2"
	"os"
	"strings"
	"testing"
)

func TestFailedFileKeepsOldDataAndIsStaleWhileGoodFileUpdates(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a := e.writeFile("a.ini", "alpha1\nalpha2\n")
	b := e.writeFile("b.ini", "beta1\n")
	e.inventoryConfig(a, b)
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("%+v", r)
	}

	os.Remove(a)
	e.writeFile("b.ini", "beta2\n")
	r := e.runC("sync")
	if r.code != 5 {
		t.Fatalf("sync exit = %d, want 5: %+v", r.code, r)
	}
	contains(t, r.stdout, "inv: partial")
	contains(t, r.stdout, a)

	r = e.runC("search", "--long")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	// old data kept and marked stale
	for _, l := range strings.Split(r.stdout, "\n") {
		if strings.HasPrefix(l, "alpha1") {
			contains(t, l, "inv (stale)")
		}
	}
	contains(t, r.stdout, "alpha1")
	contains(t, r.stdout, "alpha2")
	// successful scope replaced; vanished host dropped
	contains(t, r.stdout, "beta2")
	notContains(t, r.stdout, "beta1")

	// fixing the file clears Stale and drops the vanished Host
	e.writeFile("a.ini", "alpha1\n")
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	r = e.runC("search")
	notContains(t, r.stdout, "alpha2")
	notContains(t, r.stdout, "stale")
}

func TestSyncAllFilesFailedExits5(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.inventoryConfig(e.root + "/missing.ini")
	r := e.runC("sync")
	if r.code != 5 {
		t.Fatalf("exit = %d: %+v", r.code, r)
	}
	contains(t, r.stdout, "inv: failed")
}

func TestSyncNamedSourceOnly(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a := e.writeFile("a.ini", "alpha\n")
	b := e.writeFile("b.ini", "beta\n")
	e.writeConfig("[[source]]\nname = \"one\"\ntype = \"inventory\"\npaths = [\"" + a + "\"]\n" + invT() +
		"[[source]]\nname = \"two\"\ntype = \"inventory\"\npaths = [\"" + b + "\"]\n" + invT())
	r := e.runC("sync", "two")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	notContains(t, r.stdout, "one:")
	contains(t, r.stdout, "two: ok")

	if r := e.runC("sync", "nope"); r.code != 2 {
		t.Errorf("unknown source exit = %d", r.code)
	}
}

func TestFirstRunSearchBlocksOnSync(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.inventoryConfig(e.writeFile("a.ini", "alpha\n"))
	r := e.runC("search", "alpha")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	contains(t, r.stdout, "alpha")
	contains(t, r.stderr, "inv: ok")
}

func TestFirstRunWithNothingSyncedExits1(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.inventoryConfig(e.root + "/missing.ini")
	r := e.runC("search", "x")
	if r.code != 1 {
		t.Fatalf("exit = %d: %+v", r.code, r)
	}
}

func TestSearchNoMatchExits3(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.inventoryConfig(e.writeFile("a.ini", "alpha\n"))
	e.runC("sync")
	r := e.runC("search", "zzzz")
	if r.code != 3 {
		t.Fatalf("exit = %d", r.code)
	}
	contains(t, r.stderr, "no match")
	if r.stdout != "" {
		t.Errorf("stdout = %q", r.stdout)
	}
	r = e.runC("search", "--json", "zzzz")
	if r.code != 3 || strings.TrimSpace(r.stdout) != "[]" {
		t.Errorf("json no match: %+v", r)
	}
}

func TestInvalidConfigExits1(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.writeConfig("[settings]\nbogus = 1\n")
	r := e.runC("sync")
	if r.code != 1 {
		t.Fatalf("exit = %d", r.code)
	}
	contains(t, r.stderr, "bogus")
}

func TestBareHhWithoutTTYListsAllHostsAndExits4(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.inventoryConfig(e.writeFile("a.ini", "alpha\nbeta\n"))
	r := e.runC()
	if r.code != 4 {
		t.Fatalf("bare hh exit = %d, %+v", r.code, r)
	}
	contains(t, r.stdout, "alpha")
	contains(t, r.stdout, "beta")
}

func TestSearchLongTableColumns(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.writeConfig("[[source]]\nname = \"inv\"\ntype = \"inventory\"\npaths = [\"" +
		e.writeFile("a.ini", "web1 ansible_host=10.0.0.1 env=prod\n") + "\"]\n" + invT())
	e.runC("sync")
	r := e.runC("search", "--long", "web1")
	lines := strings.Split(strings.TrimSpace(r.stdout), "\n")
	if len(lines) != 2 {
		t.Fatalf("lines = %q", lines)
	}
	if got := strings.Fields(lines[0]); strings.Join(got, " ") != "NAME ADDRESS SOURCES" {
		t.Errorf("header = %q", lines[0])
	}
	if got := strings.Join(strings.Fields(lines[1]), " "); got != "web1 10.0.0.1 inv" {
		t.Errorf("row = %q", got)
	}
}

// The default is the Names list: the FQDN alone, so the output pipes.
func TestSearchPrintsNamesOnly(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.writeConfig("[[source]]\nname = \"inv\"\ntype = \"inventory\"\npaths = [\"" +
		e.writeFile("a.ini", "web1 ansible_host=10.0.0.1 env=prod\nweb2 ansible_host=10.0.0.2\n") + "\"]\n" + invT())
	e.runC("sync")
	r := e.runC("search", "web")
	if r.stdout != "web1\nweb2\n" {
		t.Errorf("stdout = %q, want %q", r.stdout, "web1\nweb2\n")
	}
}

func TestSearchFiltersMatchKeyValue(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.writeConfig("[[source]]\nname = \"inv\"\ntype = \"inventory\"\npaths = [\"" +
		e.writeFile("a.ini", "web1 env=prod\napp2 env=staging\n[db]\ndb1 env=prod\n") + "\"]\n" + invT())
	e.runC("sync")

	r := e.runC("search", "env:prod")
	contains(t, r.stdout, "web1")
	contains(t, r.stdout, "db1")
	notContains(t, r.stdout, "app2")

	r = e.runC("search", "web", "env:prod")
	contains(t, r.stdout, "web1")
	notContains(t, r.stdout, "db1")

	r = e.runC("search", "group:db")
	contains(t, r.stdout, "db1")
	notContains(t, r.stdout, "web1")
}

func TestSearchJSONShapeAndNoWarningLine(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a := e.writeFile("a.ini", "web1 ansible_host=10.0.0.1\n")
	e.inventoryConfig(a)
	e.runC("sync")
	os.Remove(a)
	e.runC("sync") // now stale

	r := e.runC("search", "--json", "web1")
	var hosts []struct {
		Name      string `json:"name"`
		Addresses []struct {
			Kind  string `json:"kind"`
			Value string `json:"value"`
		} `json:"addresses"`
		Sources []struct {
			Source string `json:"source"`
			Scope  string `json:"scope"`
			Name   string `json:"name"`
			Stale  bool   `json:"stale"`
		} `json:"sources"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &hosts); err != nil {
		t.Fatalf("stdout is not pure JSON: %v\n%s", err, r.stdout)
	}
	h := hosts[0]
	if h.Name != "web1" || h.Addresses[0].Value != "10.0.0.1" || h.Addresses[0].Kind != "internal" { // ADR 0007: the kind comes from the value, not the variable
		t.Errorf("host = %+v", h)
	}
	if h.Sources[0].Source != "inv" || h.Sources[0].Scope != a || !h.Sources[0].Stale {
		t.Errorf("provenance = %+v", h.Sources[0])
	}
}

func TestVanishedFileScopeIsDroppedWhenGlobStopsMatching(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a := e.writeFile("inv/a.ini", "alpha\n")
	e.writeFile("inv/b.ini", "beta\n")
	e.inventoryConfig(e.root + "/inv/*.ini")
	e.runC("sync")
	os.Remove(a)
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	r := e.runC("search")
	notContains(t, r.stdout, "alpha")
	contains(t, r.stdout, "beta")
}
