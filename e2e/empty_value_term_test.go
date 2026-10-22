package e2e

import (
	"strings"
	"testing"
)

// A Term with a field but no value yet constrains nothing.
func TestSearchIgnoresATermWithNoValue(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.inventoryConfig(e.writeFile("a.ini", "alpha\nbeta\n"))
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	r := e.runC("search", "env:")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	contains(t, r.stdout, "alpha")
	contains(t, r.stdout, "beta")

	r = e.runC("search", "env:", "alpha")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	contains(t, r.stdout, "alpha")
	if strings.Contains(r.stdout, "beta") {
		t.Errorf("env: alpha listed beta: %s", r.stdout)
	}
}
