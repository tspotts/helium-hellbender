package e2e

import "testing"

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
