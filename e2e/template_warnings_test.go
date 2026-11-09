package e2e

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// invWith is an inventory config over path whose Templates are body.
func invWith(path, body string) string {
	return "[[source]]\nname = \"inv\"\ntype = \"inventory\"\npaths = [\"" + path + "\"]\n" + body
}

const nameAndKeys = "host_name = '{{ .name }}'\nkeys = []\n"

// tileOf is a tile key whose text is lines.
func tileOf(lines string) string { return "tile = '''\n" + lines + "'''\n" }

func scopeStale(t *testing.T, e *env) bool {
	t.Helper()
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

func TestEditingATemplateMakesTheScopeStaleUntilTheNextSync(t *testing.T) {
	t.Parallel()
	row := tileOf("l={{ .vars.v }}\n")
	edits := map[string]string{
		"host_name":   "host_name = '{{ .name }}-x'\nkeys = []\n" + row,
		"keys":        "host_name = '{{ .name }}'\nkeys = ['{{ .vars.v }}']\n" + row,
		"row value":   nameAndKeys + tileOf("l={{ .vars.other }}\n"),
		"row label":   nameAndKeys + tileOf("m={{ .vars.v }}\n"),
		"row group":   nameAndKeys + tileOf("[g]\nl={{ .vars.v }}\n"),
		"added row":   nameAndKeys + tileOf("l={{ .vars.v }}\nn=x\n"),
		"removed row": nameAndKeys + tileOf(""),
		"line order":  nameAndKeys + tileOf("n=x\nl={{ .vars.v }}\n"),
	}
	for name, edited := range edits {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			p := e.writeFile("hosts.ini", "a.example v=1\n")
			e.writeConfig(invWith(p, nameAndKeys+row))
			if r := e.runC("sync"); r.code != 0 {
				t.Fatalf("sync: %+v", r)
			}
			if scopeStale(t, e) {
				t.Fatal("Stale right after Sync")
			}
			e.writeConfig(invWith(p, edited))
			if !scopeStale(t, e) {
				t.Fatal("not Stale after the Template edit")
			}
			// The old Observations stay until a Sync replaces them.
			if r := e.runC("search", "a.example"); !strings.Contains(r.stdout, "a.example") {
				t.Errorf("old Observation gone: %+v", r)
			}
			if r := e.runC("sync"); r.code != 0 {
				t.Fatalf("sync: %+v", r)
			}
			if scopeStale(t, e) {
				t.Fatal("still Stale after re-Sync")
			}
		})
	}
}

func TestATileThatRendersNoRowForEveryHostWarnsOnEverySyncWithoutAffectingStatus(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.writeFile("hosts.ini", "a.example v=1\nb.example v=2\n")
	e.writeConfig(invWith(p, nameAndKeys+tileOf("typo={{ .vars.nosuch }}\n")))
	for i := 0; i < 2; i++ {
		r := e.runC("sync")
		if r.code != 0 {
			t.Fatalf("sync %d exit = %d: %+v", i, r.code, r)
		}
		contains(t, r.stdout, "inv: ok")
		contains(t, r.stdout, "warning")
		if n := strings.Count(r.stdout, "tile matched nothing"); n != 1 {
			t.Errorf("sync %d: %d warnings for the tile, want 1:\n%s", i, n, r.stdout)
		}
	}
}

// A line that is empty for every Host is not a warning while another line
// renders something: the Scope may simply not have that fact.
func TestAnEmptyLabelAmongFilledOnesDoesNotWarn(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.writeFile("hosts.ini", "a.example v=1\nb.example v=2\n")
	e.writeConfig(invWith(p, nameAndKeys+tileOf("fine={{ .vars.v }}\nabsent={{ .vars.nosuch }}\nhalf={{ if eq .name \"a.example\" }}x{{ end }}\n")))
	r := e.runC("sync")
	if r.code != 0 {
		t.Fatalf("sync exit = %d: %+v", r.code, r)
	}
	notContains(t, r.stdout, "warning")
	notContains(t, r.stdout, "absent")
}

// An empty tile is a choice: nothing to warn about.
func TestAnEmptyTileDoesNotWarn(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.writeFile("hosts.ini", "a.example v=1\n")
	e.writeConfig(invWith(p, nameAndKeys+"tile = ''\n"))
	r := e.runC("sync")
	notContains(t, r.stdout, "warning")
	notContains(t, r.stderr, "warning")
}

func TestAnEmptyKeyWarns(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.writeFile("hosts.ini", "a.example v=1\n")
	e.writeConfig(invWith(p, "host_name = '{{ .name }}'\nkeys = ['{{ .vars.nosuch }}']\ntile = ''\n"))
	r := e.runC("sync")
	contains(t, r.stdout, "keys[0]")
}

func TestHostsNoObservationNamesAreDroppedAndReportedAsOneLine(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.writeFile("hosts.ini", "a.example\nb.example\nc.example\n")
	e.writeConfig(invWith(p, "host_name = '{{ .vars.nosuch }}'\nkeys = []\ntile = ''\n"))
	for i := 0; i < 2; i++ {
		r := e.runC("sync")
		if r.code != 0 {
			t.Fatalf("exit = %d: %+v", r.code, r)
		}
		if n := strings.Count(r.stdout, "dropped"); n != 1 {
			t.Errorf("sync %d: %d dropped lines, want 1:\n%s", i, n, r.stdout)
		}
		contains(t, r.stdout, "3 hosts dropped")
	}
}

func TestALiteralLabelShadowingABuiltInKeyWarnsAtLoad(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.writeFile("hosts.ini", "a.example v=1\n")
	e.writeConfig(invWith(p, nameAndKeys+
		tileOf("Source=x\n{{ \"addr\" }}=x\nfine=x\n")))
	r := e.runC("sync")
	if r.code != 0 {
		t.Fatalf("a shadowing label is a warning, not an error: %+v", r)
	}
	contains(t, r.stderr, "warning")
	contains(t, r.stderr, "Source")
	notContains(t, r.stderr, "fine")
	// A computed label cannot be judged at load.
	notContains(t, r.stderr, "addr")
}

// The dropped-Host line names the Source and Scope the unnamed Hosts came from
// (ADR 0008), and counts only the Sources just synced.
func TestDroppedLineNamesTheSourceAndScopeAndCountsOnlyTheSyncedSource(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.writeFile("hosts.ini", "a.example\nb.example\n")
	q := e.writeFile("other.ini", "c.example\n")
	e.writeConfig(invWith(p, "host_name = '{{ .vars.nosuch }}'\nkeys = []\ntile = ''\n") +
		"[[source]]\nname = \"other\"\ntype = \"inventory\"\npaths = [\"" + q + "\"]\nhost_name = '{{ .vars.nosuch }}'\nkeys = []\ntile = ''\n")
	r := e.runC("sync")
	contains(t, r.stdout, "3 hosts dropped")
	contains(t, r.stdout, "Source inv, Scope "+p+" (2)")
	contains(t, r.stdout, "Source other, Scope "+q+" (1)")

	r = e.runC("sync", "other")
	contains(t, r.stdout, "1 host dropped")
	contains(t, r.stdout, "Source other")
	notContains(t, r.stdout, "Source inv")
}

// Story 36: the empty-Template warning and the dropped line go to the log in a
// background sync.
func TestBackgroundSyncLogsTemplateWarningsAndTheDroppedLine(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.writeFile("hosts.ini", "a.example v=1\nb.example v=2\n")
	e.writeConfig(invWith(p, "host_name = '{{ if eq .name \"a.example\" }}{{ .name }}{{ end }}'\nkeys = []\n"+
		tileOf("typo={{ .vars.nosuch }}\n")))
	if r := e.runC("sync", "--background"); r.code != 0 || r.stdout != "" || r.stderr != "" {
		t.Fatalf("background output must go to the log: %+v", r)
	}
	log, err := os.ReadFile(filepath.Join(e.root, "xdg-state", "hh", "sync.log"))
	if err != nil {
		t.Fatal(err)
	}
	contains(t, string(log), "tile matched nothing")
	contains(t, string(log), "1 host dropped")
}
