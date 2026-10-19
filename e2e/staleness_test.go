package e2e

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSkippedBadLinesAreAWarningNotStale(t *testing.T) {
	e := newEnv(t)
	e.inventoryConfig(e.writeFile("a.ini", "alpha\n[broken\nbeta\n"))
	r := e.runC("sync")
	if r.code != 0 {
		t.Fatalf("sync exit = %d, want 0: %+v", r.code, r)
	}
	contains(t, r.stdout, "inv: ok")
	contains(t, r.stdout, "warning")
	contains(t, r.stdout, "skipped")

	r = e.runC("search")
	notContains(t, r.stdout, "stale")
	contains(t, r.stdout, "beta")
}

func TestSourcesTableAndJSON(t *testing.T) {
	e := newEnv(t)
	a := e.writeFile("a.ini", "alpha1\nalpha2\n")
	missing := e.root + "/missing.ini"
	e.inventoryConfig(a, missing)
	e.runC("sync")

	r := e.runC("sources")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	lines := strings.Split(strings.TrimSpace(r.stdout), "\n")
	if got := strings.Join(strings.Fields(lines[0]), " "); got != "SOURCE TYPE SCOPE LAST-SYNC STALE HOSTS LAST-ERROR" {
		t.Errorf("header = %q", got)
	}
	var okRow, badRow string
	for _, l := range lines[1:] {
		if strings.Contains(l, a) {
			okRow = l
		}
		if strings.Contains(l, missing) {
			badRow = l
		}
	}
	f := strings.Fields(okRow)
	// LAST-SYNC is two fields (date, time).
	if len(f) != 8 || f[0] != "inv" || f[1] != "inventory" || f[5] != "no" || f[6] != "2" || f[7] != "-" {
		t.Errorf("ok row = %q", okRow)
	}
	contains(t, badRow, "never")
	contains(t, badRow, "yes")
	contains(t, badRow, "no such file")

	r = e.runC("sources", "--json")
	var out []struct {
		Name   string `json:"name"`
		Type   string `json:"type"`
		Stale  bool   `json:"stale"`
		Hosts  int    `json:"hosts"`
		Scopes []struct {
			Scope    string  `json:"scope"`
			Status   string  `json:"status"`
			Stale    bool    `json:"stale"`
			Hosts    int     `json:"hosts"`
			Error    string  `json:"error"`
			LastSync *string `json:"last_sync"`
		} `json:"scopes"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &out); err != nil {
		t.Fatalf("%v\n%s", err, r.stdout)
	}
	if len(out) != 1 || out[0].Name != "inv" || out[0].Type != "inventory" || !out[0].Stale || out[0].Hosts != 2 || len(out[0].Scopes) != 2 {
		t.Fatalf("out = %+v", out)
	}
	for _, s := range out[0].Scopes {
		switch s.Scope {
		case a:
			if s.Status != "ok" || s.Stale || s.Hosts != 2 || s.LastSync == nil {
				t.Errorf("ok scope = %+v", s)
			}
		case missing:
			if s.Status != "failed" || !s.Stale || s.LastSync != nil || s.Error == "" {
				t.Errorf("failed scope = %+v", s)
			}
		default:
			t.Errorf("unexpected scope %q", s.Scope)
		}
	}
}

func TestSourcesBeforeAnySyncIsReadOnly(t *testing.T) {
	e := newEnv(t)
	e.inventoryConfig(e.writeFile("a.ini", "alpha\n"))
	r := e.runC("sources")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	contains(t, r.stdout, "inv")
	contains(t, r.stdout, "never")
	// still no data: sources did not sync
	if r := e.runC("sources", "--json"); !strings.Contains(r.stdout, `"scopes": []`) {
		t.Errorf("json = %s", r.stdout)
	}
}
