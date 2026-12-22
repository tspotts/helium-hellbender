package e2e

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func (e *env) settingsConfig(settings string, paths ...string) {
	e.t.Helper()
	q := make([]string, len(paths))
	for i, p := range paths {
		q[i] = fmt.Sprintf("%q", p)
	}
	e.writeConfig(fmt.Sprintf("[settings]\n%s\n[[source]]\nname = \"inv\"\ntype = \"inventory\"\npaths = [%s]\n%s", settings, strings.Join(q, ", "), invT()))
}

func TestBackgroundSyncSkipsRecentlyFailedScopeButExplicitSyncTries(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a := e.writeFile("a.ini", "alpha\n")
	e.inventoryConfig(a)
	e.runC("sync")
	os.Remove(a)
	e.runC("sync") // fails: Scope is Stale, attempt just recorded
	e.writeFile("a.ini", "alpha-new\n")

	if r := e.runC("sync", "--background"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	r := e.runC("search", "--long")
	contains(t, r.stdout, "alpha ")
	contains(t, r.stdout, "(stale)")
	notContains(t, r.stdout, "alpha-new")

	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	r = e.runC("search", "--long")
	contains(t, r.stdout, "alpha-new")
	notContains(t, r.stdout, "(stale)")
}

func TestBackgroundSyncSyncsOnlyStaleScopesAndLogs(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a := e.writeFile("a.ini", "alpha\n")
	b := e.writeFile("b.ini", "beta\n")
	e.settingsConfig("retry_after = \"0s\"", a, b)
	e.runC("sync")
	os.Remove(b)
	e.runC("sync") // b failed -> Stale
	e.writeFile("a.ini", "alpha-new\n")
	e.writeFile("b.ini", "beta-new\n")

	if r := e.runC("sync", "--background"); r.code != 0 || r.stdout != "" || r.stderr != "" {
		t.Fatalf("background output must go to the log: %+v", r)
	}
	r := e.runC("search", "--long")
	contains(t, r.stdout, "beta-new")
	contains(t, r.stdout, "alpha ") // fresh Scope untouched
	notContains(t, r.stdout, "alpha-new")

	logFile := filepath.Join(e.root, "xdg-state", "hh", "sync.log")
	log, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatal(err)
	}
	contains(t, string(log), "inv: ok")

	// the log is overwritten on each run
	e.runC("sync", "--background")
	log2, _ := os.ReadFile(logFile)
	if strings.Count(string(log2), "inv:") > 1 {
		t.Errorf("log not overwritten: %s", log2)
	}
}

func TestAutoSyncAnswersFromCacheThenSyncsInBackground(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a := e.writeFile("a.ini", "alpha\n")
	e.settingsConfig("auto_sync = true\nstale_after = \"1s\"", a)
	e.runC("sync")
	e.writeFile("a.ini", "alpha-new\n")
	time.Sleep(1500 * time.Millisecond)

	r := e.runC("search", "--long")
	contains(t, r.stdout, "alpha ")
	notContains(t, r.stdout, "alpha-new")

	waitFor(t, "background sync", func() bool {
		return strings.Contains(e.runC("search").stdout, "alpha-new")
	})
}

func TestNoAutoSyncByDefault(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a := e.writeFile("a.ini", "alpha\n")
	e.settingsConfig("stale_after = \"1s\"", a)
	e.runC("sync")
	e.writeFile("a.ini", "alpha-new\n")
	time.Sleep(1500 * time.Millisecond)
	e.runC("search")
	time.Sleep(700 * time.Millisecond)
	notContains(t, e.runC("search").stdout, "alpha-new")
}

func TestAutoSyncPicksUpSourceAddedAfterFirstSync(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a := e.writeFile("a.ini", "alpha\n")
	b := e.writeFile("b.ini", "bravo\n")
	e.settingsConfig("auto_sync = true", a)
	e.runC("sync")

	e.writeConfig(fmt.Sprintf("[settings]\nauto_sync = true\n"+
		"[[source]]\nname = \"inv\"\ntype = \"inventory\"\npaths = [%q]\n%s"+
		"[[source]]\nname = \"inv2\"\ntype = \"inventory\"\npaths = [%q]\n%s", a, invT(), b, invT()))

	notContains(t, e.runC("search").stdout, "bravo")
	waitFor(t, "background sync of the new Source", func() bool {
		return strings.Contains(e.runC("search").stdout, "bravo")
	})
}
