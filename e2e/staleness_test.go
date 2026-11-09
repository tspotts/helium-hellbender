package e2e

import (
	"encoding/json/v2"
	"strings"
	"testing"
)

func TestSkippedBadLinesAreAWarningNotStale(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
	if got := strings.Join(strings.Fields(lines[0]), " "); got != "SOURCE TYPE SCOPE LAST-SYNC DURATION STALE HOSTS LAST-ERROR" {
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
	// LAST-SYNC is two fields (date, time); DURATION is one, e.g. "0ms".
	if len(f) != 9 || f[0] != "inv" || f[1] != "inventory" || !strings.HasSuffix(f[5], "s") || f[6] != "no" || f[7] != "2" || f[8] != "-" {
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
			// LastDurationMS is the last attempt's fetch time.
			LastDurationMS *int64 `json:"last_duration_ms"`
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
			if s.Status != "ok" || s.Stale || s.Hosts != 2 || s.LastSync == nil || s.LastDurationMS == nil {
				t.Errorf("ok scope = %+v", s)
			}
		case missing:
			if s.Status != "failed" || !s.Stale || s.LastSync != nil || s.Error == "" || s.LastDurationMS == nil {
				t.Errorf("failed scope = %+v", s)
			}
		default:
			t.Errorf("unexpected scope %q", s.Scope)
		}
	}
}

func TestSourcesBeforeAnySyncIsReadOnly(t *testing.T) {
	t.Parallel()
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

// A Source removed from the config must not linger in the Cache: the TOML
// file is the single place Sources are defined.
func TestRemovedSourceDisappearsFromSearchAndSources(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a := e.writeFile("a.ini", "alpha1 ansible_host=10.0.0.1\n")
	b := e.writeFile("b.ini", "beta1 ansible_host=10.0.0.2\n")
	both := func(names ...string) string {
		var s strings.Builder
		for _, n := range names {
			p := map[string]string{"a": a, "b": b}[n]
			s.WriteString("[[source]]\nname = \"" + n + "\"\ntype = \"inventory\"\npaths = [\"" + p + "\"]\n" + invT())
		}
		return s.String()
	}
	e.writeConfig(both("a", "b"))
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	contains(t, e.runC("search").stdout, "beta1")

	e.writeConfig(both("a"))
	r := e.runC("search")
	contains(t, r.stdout, "alpha1")
	notContains(t, r.stdout, "beta1")
	notContains(t, e.runC("sources").stdout, "b.ini")

	// It stays gone after a sync, and when the Source comes back it is
	// synced again rather than resurrected from old data.
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	notContains(t, e.runC("search").stdout, "beta1")
	e.writeConfig(both("a", "b"))
	e.runC("sync")
	contains(t, e.runC("search").stdout, "beta1")
}
